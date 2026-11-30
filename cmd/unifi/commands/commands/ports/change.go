package ports

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// writeAdvice is the advice for a change the controller refused.
const writeAdvice = "Check that your API key may change the network; read-only keys cannot."

// Change is the structured form of a completed port change.
type Change struct {
	// Status is "ok".
	Status string `json:"status" yaml:"status"`

	// Device is the name of the device the ports belong to.
	Device string `json:"device" yaml:"device"`

	// Ports lists the numbers of the changed ports.
	Ports []int `json:"ports" yaml:"ports"`

	// Changes describes what was done, one sentence per change.
	Changes []string `json:"changes" yaml:"changes"`
}

// target is what a port verb acts on: ports of one device.
type target struct {
	session app.Session
	device  api.Device
	ports   []api.Port
}

// resolveTarget resolves `<device> <port>` to exactly one port.
func resolveTarget(scope *support.Scope, deviceReference, portReference string) (target, humane.Error) {
	session, device, deviceErr := scope.Device(deviceReference)
	if deviceErr != nil {
		return target{}, deviceErr
	}

	port, portErr := query.FindPort(device, portReference)
	if portErr != nil {
		return target{}, portErr
	}

	return target{session: session, device: device, ports: []api.Port{port}}, nil
}

// resolveTargets resolves `<device> <ports>`, where ports is a name, a
// number, a list or a range.
func resolveTargets(scope *support.Scope, deviceReference, spec string) (target, humane.Error) {
	session, device, deviceErr := scope.Device(deviceReference)
	if deviceErr != nil {
		return target{}, deviceErr
	}

	ports, portsErr := query.FindPorts(device, spec)
	if portsErr != nil {
		return target{}, portsErr
	}

	return target{session: session, device: device, ports: ports}, nil
}

// apply sends one patch to every port of the target.
func (target target) apply(scope *support.Scope, patch api.PortPatch) humane.Error {
	for _, port := range target.ports {
		if setErr := target.session.Client.SetPort(scope.Context(), target.session.Site, target.device, port.Idx, patch); setErr != nil {
			return humane.Wrap(setErr, fmt.Sprintf("%s of %q could not be changed.", capitalize(portLabel(port)), target.device.Name),
				writeAdvice,
				fmt.Sprintf("Check the port with `unifi ports get %q %d`.", target.device.Name, port.Idx))
		}
	}

	return nil
}

// report prints what was done: the first change as the headline, further
// ones below it.
func (target target) report(scope *support.Scope, changes []string, hints ...string) humane.Error {
	numbers := make([]int, 0, len(target.ports))
	for _, port := range target.ports {
		numbers = append(numbers, port.Idx)
	}

	result := Change{Status: "ok", Device: target.device.Name, Ports: numbers, Changes: changes}

	return scope.Emit(result, func() string {
		return notice.New(scope.Theme,
			notice.WithKind(notice.KindSuccess),
			notice.WithMessage(changes[0]),
			notice.WithDetails(changes[1:]...),
			notice.WithHints(hints...),
		).Render(scope.Width)
	})
}

// requireNotUplink refuses to cut the port a device reaches the network
// through, unless forced.
func (target target) requireNotUplink(force bool, verb string) humane.Error {
	if force {
		return nil
	}

	for _, port := range target.ports {
		if !port.Uplink {
			continue
		}

		return humane.New(
			fmt.Sprintf("%s is the uplink of %q, so the command would cut the device off from the network.",
				capitalize(portLabel(port)), target.device.Name),
			fmt.Sprintf("Once the uplink is down the controller cannot reach %q to turn it back on; someone has to do that on site.", target.device.Name),
			fmt.Sprintf("Pass `--force` if you really want to %s the uplink.", verb))
	}

	return nil
}

// requirePoE refuses ports that cannot supply power.
func (target target) requirePoE() humane.Error {
	incapable := []string{}

	for _, port := range target.ports {
		if !port.PoECapable {
			incapable = append(incapable, portLabel(port))
		}
	}

	if len(incapable) == 0 {
		return nil
	}

	verb := "does"
	if len(incapable) > 1 {
		verb = "do"
	}

	return humane.New(
		fmt.Sprintf("%s of %q %s not supply PoE.", capitalize(strings.Join(incapable, ", ")), target.device.Name, verb),
		poeAdvice(target.device),
		fmt.Sprintf("See what every port delivers with `unifi ports get %q`.", target.device.Name))
}

// poeAdvice tells which ports of a device can supply power.
func poeAdvice(device api.Device) string {
	capable := []int{}

	for _, port := range device.Ports {
		if port.PoECapable {
			capable = append(capable, port.Idx)
		}
	}

	if len(capable) == 0 {
		return fmt.Sprintf("%q has no PoE ports at all; pick a PoE switch from `unifi devices get --type switch`.", device.Name)
	}

	return fmt.Sprintf("The PoE ports of %q are %s.", device.Name, ranges(capable))
}

// ranges writes ascending port numbers compactly, as in "1-16, 18, 20-24".
func ranges(numbers []int) string {
	parts := []string{}

	for start := 0; start < len(numbers); {
		end := start
		for end+1 < len(numbers) && numbers[end+1] == numbers[end]+1 {
			end++
		}

		if end == start {
			parts = append(parts, strconv.Itoa(numbers[start]))
		} else {
			parts = append(parts, strconv.Itoa(numbers[start])+"-"+strconv.Itoa(numbers[end]))
		}

		start = end + 1
	}

	return strings.Join(parts, ", ")
}

// portLabel names a port in a sentence: `port 5 "Printer"`, or just
// `port 8` for a port that was never named.
func portLabel(port api.Port) string {
	label := "port " + strconv.Itoa(port.Idx)
	if port.Name == "" || strings.EqualFold(port.Name, label) {
		return label
	}

	return label + " " + strconv.Quote(port.Name)
}

// portsLabel names the target's ports in a sentence.
func (target target) portsLabel() string {
	if len(target.ports) == 1 {
		return portLabel(target.ports[0])
	}

	numbers := make([]int, 0, len(target.ports))
	for _, port := range target.ports {
		numbers = append(numbers, port.Idx)
	}

	slices.Sort(numbers)

	return "ports " + ranges(numbers)
}

// capitalize upper-cases the first letter of a sentence.
func capitalize(sentence string) string {
	if sentence == "" {
		return sentence
	}

	return strings.ToUpper(sentence[:1]) + sentence[1:]
}

// devicePortsThen completes `<device> <port>` and then a fixed set of values
// for the third argument.
func devicePortsThen(application *app.App, values ...string) completion.Func {
	devicePorts := completion.DevicePorts(application)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 2 {
			return values, cobra.ShellCompDirectiveNoFileComp
		}

		return devicePorts(cmd, args, toComplete)
	}
}
