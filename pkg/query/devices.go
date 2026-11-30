package query

import (
	"cmp"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// FindDevice resolves a reference (name, MAC, IP or ID) to one device.
func FindDevice(devices []api.Device, reference string) (api.Device, humane.Error) {
	candidates := make([]candidate, 0, len(devices))
	for index, device := range devices {
		candidates = append(candidates, candidate{
			index: index, name: device.Name,
			keys: []string{device.Name, device.MAC, device.IP, device.ID, device.LegacyID},
		})
	}

	index, resolveErr := resolve(kind{
		noun: "device", plural: "devices", listCommand: "unifi devices get",
		identifiers: "name, MAC address, IP address or ID", distinct: "the full name or the MAC address",
	}, reference, candidates)
	if resolveErr != nil {
		return api.Device{}, resolveErr
	}

	return devices[index], nil
}

// fieldUptime is the filter field that holds a device's uptime as a
// duration, as in `uptime>1d`. The JSON form only has uptimeSeconds.
const fieldUptime = "uptime"

// DeviceFields lists the field names a device filter may use.
func DeviceFields() []string {
	fields := append(fieldsOf(api.Device{}), fieldUptime)
	slices.Sort(fields)

	return fields
}

// FilterDevices keeps the devices matching a filter expression. An empty
// expression keeps all.
func FilterDevices(devices []api.Device, expression string) ([]api.Device, humane.Error) {
	if strings.TrimSpace(expression) == "" {
		return devices, nil
	}

	parsed, parseErr := parseFilterFor(expression, DeviceFields(), "unifi devices get", "type=switch,uptime<7d", api.Device{})
	if parseErr != nil {
		return nil, parseErr
	}

	kept := make([]api.Device, 0, len(devices))

	for _, device := range devices {
		record, recordErr := recordOf(device)
		if recordErr != nil {
			return nil, recordErr
		}

		if parsed.Match(record) {
			kept = append(kept, device)
		}
	}

	return kept, nil
}

// DeviceSortKeys lists the keys devices can be sorted by.
func DeviceSortKeys() []string {
	return []string{sortKeyName, sortKeyType, sortKeyIP, "model", "state", "clients", "uptime", "cpu", "memory", "traffic"}
}

// SortDevices orders devices by a key. An empty key sorts by role (gateway,
// switches, access points) and then by name.
func SortDevices(devices []api.Device, key string, reverse bool) humane.Error {
	if key == "" {
		key = sortKeyType
	}

	compare, known := deviceComparers()[strings.ToLower(key)]
	if !known {
		return humane.New(fmt.Sprintf("Devices cannot be sorted by %q.", key),
			fmt.Sprintf("Use one of: %s.", strings.Join(DeviceSortKeys(), ", ")))
	}

	slices.SortStableFunc(devices, func(left, right api.Device) int {
		order := cmp.Or(compare(left, right), strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)))
		if reverse {
			return -order
		}

		return order
	})

	return nil
}

// deviceComparers maps sort keys to comparison functions.
func deviceComparers() map[string]func(left, right api.Device) int {
	return map[string]func(left, right api.Device) int{
		sortKeyName: func(left, right api.Device) int {
			return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
		},
		sortKeyType: func(left, right api.Device) int { return cmp.Compare(typeRank(left.Type), typeRank(right.Type)) },
		sortKeyIP:   func(left, right api.Device) int { return compareIP(left.IP, right.IP) },
		"model":     func(left, right api.Device) int { return strings.Compare(left.Model, right.Model) },
		"state":     func(left, right api.Device) int { return strings.Compare(string(left.State), string(right.State)) },
		"clients":   func(left, right api.Device) int { return cmp.Compare(right.Clients, left.Clients) },
		"uptime":    func(left, right api.Device) int { return cmp.Compare(right.Uptime, left.Uptime) },
		"cpu":       func(left, right api.Device) int { return cmp.Compare(right.CPUPercent, left.CPUPercent) },
		"memory":    func(left, right api.Device) int { return cmp.Compare(right.MemoryPercent, left.MemoryPercent) },
		"traffic": func(left, right api.Device) int {
			return cmp.Compare(right.TxBytes+right.RxBytes, left.TxBytes+left.RxBytes)
		},
	}
}

// typeRank orders device roles the way the network is built: gateway first.
func typeRank(deviceType api.DeviceType) int {
	switch deviceType {
	case api.DeviceGateway:
		return 0
	case api.DeviceSwitch:
		return 1
	case api.DeviceAccessPoint:
		return 2
	case api.DeviceOther:
		return 3
	}

	return 3
}

// compareIP compares two IP addresses numerically; unparsable addresses sort
// last, by text.
func compareIP(left, right string) int {
	leftAddr, leftErr := netip.ParseAddr(left)
	rightAddr, rightErr := netip.ParseAddr(right)

	switch {
	case leftErr == nil && rightErr == nil:
		return leftAddr.Compare(rightAddr)
	case leftErr == nil:
		return -1
	case rightErr == nil:
		return 1
	}

	return strings.Compare(left, right)
}

// fieldsOf lists the filterable field names of a struct value, as its JSON
// form names them.
func fieldsOf(value any) []string {
	valueType := reflect.TypeOf(value)
	fields := make([]string, 0, valueType.NumField())

	for field := range valueType.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name != "" && name != "-" {
			fields = append(fields, name)
		}
	}

	slices.Sort(fields)

	return fields
}
