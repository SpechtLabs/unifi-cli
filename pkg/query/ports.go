package query

import (
	"fmt"
	"slices"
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
			fmt.Sprintf("The device %q has no port %d; its ports are numbered %s.", device.Name, idx, portNumbers(device)),
			fmt.Sprintf("List the ports with `%s`.", listCommand))
	}

	candidates := make([]candidate, 0, len(device.Ports))
	for index, port := range device.Ports {
		candidates = append(candidates, candidate{index: index, name: port.Name, keys: []string{port.Name}})
	}

	index, resolveErr := resolve(kind{
		noun: "port", plural: "ports", listCommand: listCommand,
		identifiers: "its name or its number", distinct: "the full name or the port number",
		missing: func(reference string) string {
			return fmt.Sprintf("The device %q has no port named %q.", device.Name, reference)
		},
	}, reference, candidates)
	if resolveErr != nil {
		return api.Port{}, resolveErr
	}

	return device.Ports[index], nil
}

// portNumbers describes the port numbers of a device for an error message:
// "1 to 26" when they run without a gap, else the runs, as in "1-8, 17-18".
// Port numbers are what is printed on the device, and devices with SFP cages
// or modules do not always number them consecutively.
func portNumbers(device api.Device) string {
	numbers := make([]int, 0, len(device.Ports))
	for _, port := range device.Ports {
		numbers = append(numbers, port.Idx)
	}

	slices.Sort(numbers)
	numbers = slices.Compact(numbers)

	if len(numbers) == 0 {
		return "not known"
	}

	lowest, highest := numbers[0], numbers[len(numbers)-1]
	if highest-lowest+1 == len(numbers) {
		if lowest == highest {
			return strconv.Itoa(lowest)
		}

		return strconv.Itoa(lowest) + " to " + strconv.Itoa(highest)
	}

	runs := []string{}

	for start := 0; start < len(numbers); {
		end := start
		for end+1 < len(numbers) && numbers[end+1] == numbers[end]+1 {
			end++
		}

		if end == start {
			runs = append(runs, strconv.Itoa(numbers[start]))
		} else {
			runs = append(runs, strconv.Itoa(numbers[start])+"-"+strconv.Itoa(numbers[end]))
		}

		start = end + 1
	}

	return strings.Join(runs, ", ")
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
