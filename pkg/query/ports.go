package query

import (
	"fmt"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// FindPort resolves a reference to one port of a device. A port is named by
// its configured name ("NAS"), its number ("5") or "port 5". An exact name
// wins over a number, so a port that was renamed to "8" is still reachable
// by name; a number wins over a partial name, so "5" is always port 5 and
// never the only port whose name happens to contain a 5.
func FindPort(device api.Device, reference string) (api.Port, humane.Error) {
	listCommand := fmt.Sprintf("unifi ports get %q", device.Name)

	if len(device.Ports) == 0 {
		return api.Port{}, humane.New(fmt.Sprintf("The device %q has no ports.", device.Name),
			"Pick a switch or gateway; list them with `unifi devices get`.")
	}

	if port, named := portNamed(device, reference); named {
		return port, nil
	}

	if idx, isNumber := portNumber(reference); isNumber {
		for _, port := range device.Ports {
			if port.Idx == idx {
				return port, nil
			}
		}

		return api.Port{}, humane.New(
			fmt.Sprintf("The device %q has no port %d; its ports are numbered 1 to %d.", device.Name, idx, len(device.Ports)),
			fmt.Sprintf("List the ports with `%s`.", listCommand))
	}

	candidates := make([]candidate, 0, len(device.Ports))
	for index, port := range device.Ports {
		candidates = append(candidates, candidate{index: index, name: port.Name, keys: []string{port.Name}})
	}

	index, resolveErr := resolve("port", listCommand, reference, candidates)
	if resolveErr != nil {
		return api.Port{}, humane.Wrap(resolveErr, fmt.Sprintf("The device %q has no port named %q.", device.Name, reference),
			fmt.Sprintf("List the ports with `%s`.", listCommand),
			"Refer to a port by its name or its number.")
	}

	return device.Ports[index], nil
}

// portNumber reads a reference that names a port by number: "5", "#5" or
// "port 5".
func portNumber(reference string) (int, bool) {
	number := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(reference)), "port"))
	number = strings.TrimPrefix(number, "#")

	idx, parseErr := strconv.Atoi(number)

	return idx, parseErr == nil
}

// CheckPortName reports why a port of a device cannot be given a name: ports
// are managed by name, so a name has to keep identifying exactly one port.
// It refuses a name another port of the device already has, ignoring case,
// and a name that reads as the number of another port ("5", "#5",
// "port 5"), which would capture every reference to that port by number.
func CheckPortName(device api.Device, port api.Port, name string) humane.Error {
	wanted := normalize(name)
	if wanted == "" {
		return humane.New("A port name cannot be empty.",
			"Give the port a name, for example `Printer`.")
	}

	for _, other := range device.Ports {
		if other.Idx != port.Idx && normalize(other.Name) == wanted {
			return humane.New(
				fmt.Sprintf("Port %d of %q is already named %q.", other.Idx, device.Name, other.Name),
				"Pick a name no other port of the device has; a name has to identify one port.",
				fmt.Sprintf("Or free the name first: `unifi ports rename %q %d <other name>`.", device.Name, other.Idx))
		}
	}

	idx, isNumber := portNumber(name)
	if !isNumber || idx == port.Idx {
		return nil
	}

	for _, other := range device.Ports {
		if other.Idx == idx {
			return humane.New(
				fmt.Sprintf("The name %q reads as the number of port %d of %q.", name, idx, device.Name),
				fmt.Sprintf("A port named like that would answer to `%s`, and port %d could no longer be reached by its number.", strings.TrimSpace(name), idx),
				fmt.Sprintf("Pick a name that says what is plugged in, for example `unifi ports rename %q %d Printer`.", device.Name, port.Idx))
		}
	}

	return nil
}
