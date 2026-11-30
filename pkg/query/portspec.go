package query

import (
	"fmt"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// FindPorts resolves a port specification to one or more ports of a device.
// A specification is a comma-separated list whose items are port names
// ("NAS"), port numbers ("5") or inclusive number ranges ("5-8"), as in
// "5,6,7", "1-4,NAS" or "Printer". Names win over ranges, so a port that was
// named "1-2" is still reachable. The ports come back in the order they were
// named, each one once.
func FindPorts(device api.Device, spec string) ([]api.Port, humane.Error) {
	if strings.TrimSpace(spec) == "" {
		return nil, humane.New("No port was named.",
			fmt.Sprintf("List the ports with `unifi ports get %q`.", device.Name),
			"Name ports by name, by number, as a list (`5,6,7`) or as a range (`5-8`).")
	}

	if port, named := portNamed(device, spec); named {
		return []api.Port{port}, nil
	}

	found := []api.Port{}
	seen := map[int]bool{}

	for item := range strings.SplitSeq(spec, ",") {
		ports, itemErr := portsOf(device, item)
		if itemErr != nil {
			return nil, itemErr
		}

		for _, port := range ports {
			if !seen[port.Idx] {
				seen[port.Idx] = true

				found = append(found, port)
			}
		}
	}

	return found, nil
}

// portsOf resolves one item of a port specification: a name, a number or a
// range.
func portsOf(device api.Device, item string) ([]api.Port, humane.Error) {
	if port, named := portNamed(device, item); named {
		return []api.Port{port}, nil
	}

	first, last, isRange := portRange(item)
	if !isRange {
		port, findErr := FindPort(device, item)
		if findErr != nil {
			return nil, findErr
		}

		return []api.Port{port}, nil
	}

	if first > last {
		return nil, humane.New(fmt.Sprintf("The port range %q runs backwards.", strings.TrimSpace(item)),
			fmt.Sprintf("Write the lower port first, as in `%d-%d`.", last, first))
	}

	ports := make([]api.Port, 0, last-first+1)

	for _, port := range device.Ports {
		if port.Idx >= first && port.Idx <= last {
			ports = append(ports, port)
		}
	}

	if len(ports) != last-first+1 {
		return nil, humane.New(
			fmt.Sprintf("The device %q does not have all ports of the range %d-%d; its ports are numbered 1 to %d.",
				device.Name, first, last, len(device.Ports)),
			fmt.Sprintf("List the ports with `unifi ports get %q`.", device.Name))
	}

	return ports, nil
}

// portNamed returns the port whose configured name is exactly the reference.
func portNamed(device api.Device, reference string) (api.Port, bool) {
	wanted := normalize(reference)
	if wanted == "" {
		return api.Port{}, false
	}

	for _, port := range device.Ports {
		if normalize(port.Name) == wanted {
			return port, true
		}
	}

	return api.Port{}, false
}

// portRange parses "5-8" into its bounds.
func portRange(item string) (first, last int, isRange bool) {
	low, high, cut := strings.Cut(strings.TrimSpace(item), "-")
	if !cut {
		return 0, 0, false
	}

	first, firstErr := strconv.Atoi(strings.TrimSpace(low))
	last, lastErr := strconv.Atoi(strings.TrimSpace(high))

	if firstErr != nil || lastErr != nil || first <= 0 || last <= 0 {
		return 0, 0, false
	}

	return first, last, true
}

// UplinkPort returns the port a device reaches the gateway through.
func UplinkPort(device api.Device) (api.Port, bool) {
	for _, port := range device.Ports {
		if port.Uplink {
			return port, true
		}
	}

	return api.Port{}, false
}

// PortFields lists the field names a port filter may use.
func PortFields() []string {
	return fieldsOf(api.Port{})
}

// FilterPorts keeps the ports matching a filter expression. An empty
// expression keeps all.
func FilterPorts(ports []api.Port, expression string) ([]api.Port, humane.Error) {
	if strings.TrimSpace(expression) == "" {
		return ports, nil
	}

	parsed, parseErr := parseFilterFor(expression, PortFields(), "unifi ports get \"Core Switch\"", "poeActive=true,speedMbps<1000", api.Port{})
	if parseErr != nil {
		return nil, parseErr
	}

	kept := make([]api.Port, 0, len(ports))

	for _, port := range ports {
		record, recordErr := filter.Record(port)
		if recordErr != nil {
			return nil, recordErr
		}

		if parsed.Match(record) {
			kept = append(kept, port)
		}
	}

	return kept, nil
}

// ParsePoEMode reads a PoE mode as users write it: auto (or on), off,
// passthrough, or 24v for passive 24 V.
func ParsePoEMode(value string) (api.PoEMode, humane.Error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "auto", "on":
		return api.PoEAuto, nil
	case "off":
		return api.PoEOff, nil
	case "passthrough":
		return api.PoEPassthrough, nil
	case "24v", "passv24", "passive24":
		return api.PoE24V, nil
	}

	return "", humane.New(fmt.Sprintf("%q is not a PoE mode.", value),
		fmt.Sprintf("Use one of: %s.", strings.Join(PoEModes(), ", ")))
}

// PoEModes lists the PoE modes as users write them.
func PoEModes() []string {
	return []string{"auto", "off", "passthrough", "24v"}
}
