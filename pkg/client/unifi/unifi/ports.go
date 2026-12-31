package unifi

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	forwardAll      = "all"
	forwardDisabled = "disabled"
	disabledProfile = "Disabled"

	fieldPortOverrides = "port_overrides"
)

// isMissing reports whether a request failed because the endpoint or object
// does not exist, which is the cue to try the other API generation.
func isMissing(err error) bool {
	return transport.IsNotFound(err) || transport.IsStatus(err, http.StatusMethodNotAllowed)
}

// SetPort implements unifi.Client. Port configuration only exists in the
// internal API, as a list of per-port overrides on the device object. The
// controller replaces that list as a whole, so the update reads the current
// overrides, changes the entry of the one port and writes all of them back.
func (client *Client) SetPort(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error {
	// The overrides read here are written back as a whole, so they must be
	// the controller's current ones and not a remembered response.
	client.transport.Invalidate()

	wire, err := client.legacyDeviceOf(ctx, site, device)
	if err != nil {
		return err
	}

	if validateErr := validatePortPatch(device, wire, portIdx, patch); validateErr != nil {
		return validateErr
	}

	overrides, decodeErr := decodeOverrides(wire)
	if decodeErr != nil {
		return decodeErr
	}

	overrides, entry := upsertOverride(overrides, portIdx)

	if applyErr := client.applyPortPatch(ctx, site, entry, patch); applyErr != nil {
		return applyErr
	}

	path := legacyPath(site) + "/rest/device/" + url.PathEscape(wire.ID)
	if _, putErr := client.legacy(ctx, http.MethodPut, path, document{fieldPortOverrides: overrides}); putErr != nil {
		return humane.Wrap(putErr, fmt.Sprintf("Port %d of device %q cannot be updated.", portIdx, device.Name),
			"Check that the API key belongs to an administrator with write access.",
			"Run `unifi ports get <device>` to check the device is online and the port exists.")
	}

	return nil
}

// legacyDeviceOf finds a device's object in the internal API by MAC address.
func (client *Client) legacyDeviceOf(ctx context.Context, site api.Site, device api.Device) (legacyDevice, humane.Error) {
	all, err := client.legacyDevices(ctx, site)
	if err != nil {
		return legacyDevice{}, humane.Wrap(err, fmt.Sprintf("The port configuration of device %q cannot be read.", device.Name),
			"Port configuration needs the controller's internal API, which a cloud connector may not expose; connect to the controller directly.",
			"Check that the API key belongs to an administrator of the site.")
	}

	wire, found := all[normalizeMAC(device.MAC)]
	if !found {
		return legacyDevice{}, humane.New(fmt.Sprintf("The controller has no device with MAC address %q.", device.MAC),
			"Run `unifi devices get` to see the devices of the site.")
	}

	return wire, nil
}

// validatePortPatch checks the port exists and can do what the patch asks.
func validatePortPatch(device api.Device, wire legacyDevice, portIdx int, patch api.PortPatch) humane.Error {
	index := slices.IndexFunc(wire.PortTable, func(port legacyPort) bool { return port.Idx.int() == portIdx })
	if index < 0 {
		return humane.New(fmt.Sprintf("Device %q has no port %d.", device.Name, portIdx),
			fmt.Sprintf("Use a port number between 1 and %d; `unifi ports get <device>` shows them.", len(wire.PortTable)))
	}

	if patch.PoEMode == nil {
		return nil
	}

	mode := *patch.PoEMode
	if !slices.Contains([]api.PoEMode{api.PoEAuto, api.PoEOff, api.PoEPassthrough, api.PoE24V}, mode) {
		return humane.New(fmt.Sprintf("%q is not a PoE mode.", mode),
			"Use one of auto, off, passthrough or passv24.")
	}

	if !wire.PortTable[index].PortPoE && mode != api.PoEOff {
		return humane.New(fmt.Sprintf("Port %d of device %q cannot supply PoE.", portIdx, device.Name),
			"Pick a PoE port; `unifi ports get <device>` shows which ports supply power.")
	}

	return nil
}

// decodeOverrides returns the device's current port overrides as editable
// objects, with every field the controller stores preserved.
func decodeOverrides(wire legacyDevice) ([]document, humane.Error) {
	overrides := make([]document, 0, len(wire.PortOverrides)+1)

	for _, raw := range wire.PortOverrides {
		override, err := decodeObject(raw)
		if err != nil {
			return nil, err
		}

		overrides = append(overrides, override)
	}

	return overrides, nil
}

// upsertOverride returns the overrides and the entry of a port, adding one
// when the port has none and keeping the list ordered by port number.
func upsertOverride(overrides []document, portIdx int) ([]document, document) {
	for _, override := range overrides {
		if fieldInt(override["port_idx"]) == portIdx {
			return overrides, override
		}
	}

	entry := document{"port_idx": int64(portIdx)}
	overrides = append(overrides, entry)

	slices.SortStableFunc(overrides, func(left, right document) int {
		return cmp.Compare(fieldInt(left["port_idx"]), fieldInt(right["port_idx"]))
	})

	return overrides, entry
}

// applyPortPatch writes the patch into a port override.
func (client *Client) applyPortPatch(ctx context.Context, site api.Site, entry document, patch api.PortPatch) humane.Error {
	if patch.Name != nil {
		entry["name"] = *patch.Name
	}

	if patch.PoEMode != nil {
		entry["poe_mode"] = string(*patch.PoEMode)
	}

	if patch.Profile != nil {
		id, err := client.resolveName(ctx, site, "rest/portconf", "port profile", *patch.Profile)
		if err != nil {
			return err
		}

		entry["portconf_id"] = id
	}

	if patch.NativeNetwork != nil {
		id, err := client.resolveName(ctx, site, "rest/networkconf", "network", *patch.NativeNetwork)
		if err != nil {
			return err
		}

		entry["native_networkconf_id"] = id
	}

	if patch.Enabled != nil {
		return client.applyEnabled(ctx, site, entry, *patch.Enabled)
	}

	return nil
}

// applyEnabled enables or disables a port. A port is disabled through its
// forwarding mode; enabling also drops a "Disabled" port profile.
func (client *Client) applyEnabled(ctx context.Context, site api.Site, entry document, enabled bool) humane.Error {
	if !enabled {
		entry["forward"] = forwardDisabled

		return nil
	}

	if fieldText(entry["forward"]) == forwardDisabled {
		entry["forward"] = forwardAll
	}

	profileID := fieldText(entry["portconf_id"])
	if profileID == "" {
		return nil
	}

	profiles, err := client.namesByID(ctx, site, "rest/portconf")
	if err != nil {
		return humane.Wrap(err, "The port profiles cannot be read.",
			"Check that the API key belongs to an administrator of the site.")
	}

	if profiles[profileID] == disabledProfile {
		delete(entry, "portconf_id")
	}

	return nil
}

// resolveName finds the identifier of a named object of an internal
// collection.
func (client *Client) resolveName(ctx context.Context, site api.Site, path, noun, name string) (string, humane.Error) {
	names, err := client.namesByID(ctx, site, path)
	if err != nil {
		return "", humane.Wrap(err, fmt.Sprintf("The %ss cannot be read.", noun),
			"Check that the API key belongs to an administrator of the site.")
	}

	valid := make([]string, 0, len(names))

	for id, candidate := range names {
		if candidate == name {
			return id, nil
		}

		if candidate != "" {
			valid = append(valid, strconv.Quote(candidate))
		}
	}

	slices.Sort(valid)

	return "", humane.New(fmt.Sprintf("There is no %s named %q.", noun, name),
		fmt.Sprintf("Use one of: %s.", strings.Join(valid, ", ")))
}

// CyclePort implements unifi.Client.
func (client *Client) CyclePort(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error {
	err := client.cycleOfficial(optional(ctx), site, device, portIdx)
	if err != nil && isMissing(err) {
		client.degraded(ctx, err, "the official port action", "the internal API")

		body := command("power-cycle", device.MAC)
		body["port_idx"] = portIdx
		err = client.deviceCommand(ctx, site, "devmgr", body)
	}

	if err != nil {
		return humane.Wrap(err, fmt.Sprintf("Port %d of device %q cannot be power-cycled.", portIdx, device.Name),
			"Run `unifi ports get <device>` to check that the port exists and supplies PoE.",
			"Check that the API key belongs to an administrator with write access.")
	}

	return nil
}

func (client *Client) cycleOfficial(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error {
	path := fmt.Sprintf("%s/devices/%s/interfaces/ports/%d/actions", sitePath(site), url.PathEscape(device.ID), portIdx)

	return client.transport.Do(ctx, http.MethodPost, path, nil, document{"action": "POWER_CYCLE"}, nil)
}
