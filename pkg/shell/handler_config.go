package shell

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// The bounds of a VLAN ID.
const (
	minVLAN = 1
	maxVLAN = 4094
)

// enabledField is the field `enable` and `disable` stage.
const enabledField = "enabled"

// vlanField is the field `vlan` stages on a network.
const vlanField = "vlanId"

// enterInterface enters the mode of one port.
func (shell *Shell) enterInterface(ctx context.Context, args arguments) outcome {
	device, findErr := shell.findDevice(ctx, args.get("device"))
	if findErr != nil {
		return failed(findErr)
	}

	port, portErr := findPort(device, args.get("port"))
	if portErr != nil {
		return failed(portErr)
	}

	shell.push(mode{kind: ModeInterface, device: device, ports: []api.Port{port}, portsLabel: port.Name})

	return outcome{blocks: []Block{guide("Commands in this mode change the port immediately; there is nothing to commit.")}}
}

// enterRange enters the mode of several ports of a device.
func (shell *Shell) enterRange(ctx context.Context, args arguments) outcome {
	device, findErr := shell.findDevice(ctx, args.get("device"))
	if findErr != nil {
		return failed(findErr)
	}

	numbers, parseErr := parseRange(args.get("ports"))
	if parseErr != nil {
		return failed(parseErr)
	}

	ports := make([]api.Port, 0, len(numbers))

	for _, number := range numbers {
		index := portIndex(device.Ports, number)
		if index < 0 {
			return failed(humane.New(fmt.Sprintf("The device %q has no port %d.", device.Name, number),
				fmt.Sprintf("List its ports with `show interfaces %s`.", quoteWord(device.Name))))
		}

		ports = append(ports, device.Ports[index])
	}

	shell.push(mode{kind: ModeInterface, device: device, ports: ports, portsLabel: formatRange(numbers)})

	return outcome{blocks: []Block{guide(fmt.Sprintf("%d ports selected. Every command changes all of them immediately; there is nothing to commit.", len(ports)))}}
}

// portIndex returns the index of the port with a number, or -1.
func portIndex(ports []api.Port, number int) int {
	for index, port := range ports {
		if port.Idx == number {
			return index
		}
	}

	return -1
}

// parseRange parses a port list such as "1-8,12" into sorted, unique port
// numbers.
func parseRange(text string) ([]int, humane.Error) {
	malformed := humane.New(fmt.Sprintf("%q is not a list of port numbers.", text),
		"Use numbers and ranges separated by commas, as in `interface range \"Core Switch\" 1-8,12`.")

	seen := map[int]bool{}

	for part := range strings.SplitSeq(strings.ReplaceAll(text, " ", ""), ",") {
		first, last, isRange := strings.Cut(part, "-")
		if !isRange {
			last = first
		}

		low, lowErr := strconv.Atoi(first)
		high, highErr := strconv.Atoi(last)

		if lowErr != nil || highErr != nil || low < 1 || high < low || high-low > maxVLAN {
			return nil, malformed
		}

		for number := low; number <= high; number++ {
			seen[number] = true
		}
	}

	numbers := make([]int, 0, len(seen))
	for number := range seen {
		numbers = append(numbers, number)
	}

	sort.Ints(numbers)

	return numbers, nil
}

// formatRange renders sorted port numbers compactly, as in "1-8,12".
func formatRange(numbers []int) string {
	parts := []string{}

	for start := 0; start < len(numbers); {
		end := start
		for end+1 < len(numbers) && numbers[end+1] == numbers[end]+1 {
			end++
		}

		if end > start {
			parts = append(parts, fmt.Sprintf("%d-%d", numbers[start], numbers[end]))
		} else {
			parts = append(parts, strconv.Itoa(numbers[start]))
		}

		start = end + 1
	}

	return strings.Join(parts, ",")
}

// enterDevice enters the mode of one device.
func (shell *Shell) enterDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.findDevice(ctx, args.get("device"))
	if findErr != nil {
		return failed(findErr)
	}

	shell.push(mode{kind: ModeDevice, device: device})

	return outcome{}
}

// enterClient enters the mode of one client.
func (shell *Shell) enterClient(ctx context.Context, args arguments) outcome {
	client, findErr := shell.targetClient(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	shell.push(mode{kind: ModeClient, client: client})

	return outcome{}
}

// portsTitle names the ports of the current interface mode in messages.
func portsTitle(current mode) string {
	if len(current.ports) == 1 {
		return fmt.Sprintf("%s port %d (%s)", current.device.Name, current.ports[0].Idx, current.ports[0].Name)
	}

	return fmt.Sprintf("%s ports %s", current.device.Name, current.portsLabel)
}

// patchPorts applies a patch to every port of the current interface mode
// and confirms it in one line.
func (shell *Shell) patchPorts(ctx context.Context, patch api.PortPatch, what string) outcome {
	current := shell.top()
	title := portsTitle(current)

	for index, port := range current.ports {
		if setErr := shell.backend.Client().SetPort(ctx, shell.backend.Site(), current.device, port.Idx, patch); setErr != nil {
			return outcome{changed: index > 0, touched: []cacheKey{keyDevices}, err: humane.Wrap(setErr,
				fmt.Sprintf("Port %d of %q could not be changed.", port.Idx, current.device.Name),
				"Check the port with `show`.",
				"Check that the device is online with `do show devices`.")}
		}

		current.ports[index] = patched(port, patch)
	}

	if patch.Name != nil && len(current.ports) == 1 {
		shell.stack[len(shell.stack)-1].portsLabel = *patch.Name
	}

	return outcome{changed: true, touched: []cacheKey{keyDevices}, blocks: []Block{success(title + ": " + what)}}
}

// patched returns the shell's copy of a port with a patch applied.
func patched(port api.Port, patch api.PortPatch) api.Port {
	if patch.Name != nil {
		port.Name = *patch.Name
	}

	if patch.PoEMode != nil {
		port.PoEMode = *patch.PoEMode
	}

	if patch.Enabled != nil {
		port.Enabled = *patch.Enabled
	}

	if patch.Profile != nil {
		port.Profile = *patch.Profile
	}

	if patch.NativeNetwork != nil {
		port.NativeNetwork = *patch.NativeNetwork
	}

	return port
}

// setDescription renames the port.
func (shell *Shell) setDescription(ctx context.Context, args arguments) outcome {
	name := strings.TrimSpace(args.get("text"))
	if name == "" {
		return failed(humane.New("The port name is empty.",
			"Give a name, as in `description NAS`, or reset it with `no description`."))
	}

	return shell.patchPorts(ctx, api.PortPatch{Name: &name}, fmt.Sprintf("renamed to %q.", name))
}

// clearDescription resets the name of every selected port to its number.
func (shell *Shell) clearDescription(ctx context.Context, _ arguments) outcome {
	current := shell.top()

	for index, port := range current.ports {
		name := fmt.Sprintf("Port %d", port.Idx)

		if setErr := shell.backend.Client().SetPort(ctx, shell.backend.Site(), current.device, port.Idx, api.PortPatch{Name: &name}); setErr != nil {
			return outcome{changed: index > 0, touched: []cacheKey{keyDevices}, err: humane.Wrap(setErr,
				fmt.Sprintf("Port %d of %q could not be renamed.", port.Idx, current.device.Name),
				"Check the port with `show`.")}
		}

		current.ports[index].Name = name
	}

	title := portsTitle(current)

	if len(current.ports) == 1 {
		shell.stack[len(shell.stack)-1].portsLabel = current.ports[0].Name
	}

	return outcome{changed: true, touched: []cacheKey{keyDevices}, blocks: []Block{success(title + ": name reset.")}}
}

// requirePoE fails when one of the selected ports cannot deliver power.
func requirePoE(current mode) humane.Error {
	for _, port := range current.ports {
		if !port.PoECapable {
			return humane.New(fmt.Sprintf("Port %d (%s) of %q cannot deliver PoE.", port.Idx, port.Name, current.device.Name),
				"List the PoE ports with `do show poe`.")
		}
	}

	return nil
}

// poeAuto sets PoE to auto.
func (shell *Shell) poeAuto(ctx context.Context, _ arguments) outcome {
	return shell.setPoE(ctx, api.PoEAuto)
}

// poeOff turns PoE off.
func (shell *Shell) poeOff(ctx context.Context, _ arguments) outcome {
	return shell.setPoE(ctx, api.PoEOff)
}

// poePassthrough sets PoE to passthrough.
func (shell *Shell) poePassthrough(ctx context.Context, _ arguments) outcome {
	return shell.setPoE(ctx, api.PoEPassthrough)
}

// poe24V sets PoE to passive 24 V.
func (shell *Shell) poe24V(ctx context.Context, _ arguments) outcome {
	return shell.setPoE(ctx, api.PoE24V)
}

// setPoE switches the PoE mode of the selected ports.
func (shell *Shell) setPoE(ctx context.Context, poeMode api.PoEMode) outcome {
	if capableErr := requirePoE(shell.top()); capableErr != nil {
		return failed(capableErr)
	}

	current := shell.top()

	// Only cutting power that something runs on is worth a question.
	return shell.confirmed(ctx, poeMode == api.PoEOff && anyPort(current.ports, poweringPort),
		fmt.Sprintf("Turn PoE off on %s? What it powers goes dark.", portsTitle(current)),
		func(ctx context.Context) outcome {
			return shell.patchPorts(ctx, api.PortPatch{PoEMode: &poeMode}, "PoE "+poeWord(poeMode)+".")
		})
}

// cyclePoE power-cycles the PoE output of the selected ports.
func (shell *Shell) cyclePoE(ctx context.Context, _ arguments) outcome {
	current := shell.top()

	if capableErr := requirePoE(current); capableErr != nil {
		return failed(capableErr)
	}

	for index, port := range current.ports {
		if cycleErr := shell.backend.Client().CyclePort(ctx, shell.backend.Site(), current.device, port.Idx); cycleErr != nil {
			return outcome{changed: index > 0, err: humane.Wrap(cycleErr,
				fmt.Sprintf("The PoE output of port %d of %q could not be cycled.", port.Idx, current.device.Name),
				"Check that PoE is on with `show`.")}
		}
	}

	return outcome{changed: true, blocks: []Block{success(portsTitle(current) + ": PoE power-cycled.")}}
}

// shutdownPorts disables the selected ports.
func (shell *Shell) shutdownPorts(ctx context.Context, _ arguments) outcome {
	current := shell.top()

	// Like `unifi ports disable`: a port nothing hangs on goes down without
	// a question; one with link or power asks first.
	return shell.confirmed(ctx, anyPort(current.ports, livePort),
		fmt.Sprintf("Shut down %s? What is connected there loses its link.", portsTitle(current)),
		func(ctx context.Context) outcome {
			enabled := false

			return shell.patchPorts(ctx, api.PortPatch{Enabled: &enabled}, "shut down.")
		})
}

// livePort reports whether shutting a port down would cut something off:
// it is enabled and has link or delivers power.
func livePort(port api.Port) bool {
	return port.Enabled && (port.Up || port.PoEActive)
}

// poweringPort reports whether a port delivers power right now.
func poweringPort(port api.Port) bool {
	return port.Enabled && port.PoEActive
}

// anyPort reports whether one of the ports satisfies a condition.
func anyPort(ports []api.Port, condition func(api.Port) bool) bool {
	return slices.ContainsFunc(ports, condition)
}

// enablePorts enables the selected ports.
func (shell *Shell) enablePorts(ctx context.Context, _ arguments) outcome {
	enabled := true

	return shell.patchPorts(ctx, api.PortPatch{Enabled: &enabled}, "enabled.")
}

// setProfile assigns a port profile.
func (shell *Shell) setProfile(ctx context.Context, args arguments) outcome {
	name := args.get("profile")

	// A controller that cannot list profiles still gets the name as typed;
	// it validates the name itself.
	if _, profiles, listErr := shell.summarizeKind(ctx, string(resource.KindPortProfile)); listErr == nil {
		index := indexOfName(profiles, name)
		if index < 0 {
			return failed(humane.New(fmt.Sprintf("There is no port profile %q.", name),
				"List the profiles with `do show port-profiles`."))
		}

		name = profiles[index].Metadata.Name
	}

	return shell.patchPorts(ctx, api.PortPatch{Profile: &name}, fmt.Sprintf("profile %q.", name))
}

// setAccessVLAN sets the native network by name or VLAN ID.
func (shell *Shell) setAccessVLAN(ctx context.Context, args arguments) outcome {
	reference := args.get("network")

	_, networks, listErr := shell.summarizeKind(ctx, string(resource.KindNetwork))
	if listErr != nil {
		return failed(listErr)
	}

	index := indexOfName(networks, reference)
	if index < 0 {
		index = indexOfVLAN(networks, reference)
	}

	if index < 0 {
		return failed(humane.New(fmt.Sprintf("No network is named %q or has that VLAN ID.", reference),
			"List the networks with `do show vlans`."))
	}

	name := networks[index].Metadata.Name

	return shell.patchPorts(ctx, api.PortPatch{NativeNetwork: &name}, fmt.Sprintf("native network %q.", name))
}

// indexOfName returns the index of the manifest with a name, ignoring
// case, or -1.
func indexOfName(manifests []api.Manifest, name string) int {
	for index, current := range manifests {
		if strings.EqualFold(current.Metadata.Name, name) {
			return index
		}
	}

	return -1
}

// indexOfVLAN returns the index of the network with a VLAN ID, or -1.
func indexOfVLAN(networks []api.Manifest, reference string) int {
	wanted, parseErr := strconv.ParseFloat(reference, 64)
	if parseErr != nil {
		return -1
	}

	for index, current := range networks {
		if number, isNumber := numberOf(current.Spec[vlanField]); isNumber && number == wanted {
			return index
		}
	}

	return -1
}

// showCurrent shows the object of the current mode.
func (shell *Shell) showCurrent(ctx context.Context, _ arguments) outcome {
	current := shell.top()

	switch current.kind {
	case ModeInterface:
		return shell.showModePorts(ctx, current)
	case ModeDevice:
		device, findErr := shell.findDevice(ctx, current.device.MAC)
		if findErr != nil {
			return failed(findErr)
		}

		return outcome{data: device, blocks: deviceBlocks(device)}
	case ModeClient:
		return shell.showModeClient(ctx, current)
	case ModeResource:
		return shell.showEdit(current.edit)
	case ModeExec, ModeConfig:
	}

	return failed(humane.New("There is no current object to show in this mode.",
		"Use a full `show` command, such as `show devices`."))
}

// showModePorts shows the fresh state of the ports of an interface mode.
func (shell *Shell) showModePorts(ctx context.Context, current mode) outcome {
	device, findErr := shell.findDevice(ctx, current.device.MAC)
	if findErr != nil {
		return failed(findErr)
	}

	selected := device
	selected.Ports = nil

	for _, port := range current.ports {
		if index := portIndex(device.Ports, port.Idx); index >= 0 {
			selected.Ports = append(selected.Ports, device.Ports[index])
		}
	}

	if len(selected.Ports) == 1 {
		return outcome{data: selected.Ports[0], blocks: []Block{portPairs(device, selected.Ports[0])}}
	}

	return outcome{data: selected.Ports, blocks: []Block{portTable(device.Name, selected)}}
}

// showModeClient shows the fresh state of the client of a client mode.
func (shell *Shell) showModeClient(ctx context.Context, current mode) outcome {
	clients, loadErr := shell.loadClients(ctx)
	if loadErr != nil {
		return failed(loadErr)
	}

	client, findErr := query.FindClient(clients, current.client.MAC)
	if findErr != nil {
		client = current.client
	}

	return outcome{data: client, blocks: []Block{clientPairs(client)}}
}

// showEdit shows the staged object as a manifest, and what is staged.
func (shell *Shell) showEdit(current *edit) outcome {
	if current == nil {
		return outcome{}
	}

	// The staged object is shown redacted: a passphrase must not end up in
	// the scrollback or in a pipe.
	staged := manifest.RedactManifest(current.manifest(shell.backend.Site()))
	staged.Metadata.ID = ""

	var body bytes.Buffer
	if encodeErr := manifest.EncodeYAML(&body, []api.Manifest{staged}); encodeErr != nil {
		return failed(humane.Wrap(encodeErr, "The object could not be rendered.", "Inspect single fields with `diff`."))
	}

	blocks := []Block{Text{Body: strings.TrimRight(body.String(), "\n")}}
	if current.dirty() {
		blocks = append(blocks, current.diff())
	}

	return outcome{data: staged, blocks: blocks}
}

// diff describes the staged changes of the edit.
func (current *edit) diff() Diff {
	title := fmt.Sprintf("%s %q", current.descriptor.Singular, current.name)
	if current.isNew() {
		title += " (new)"
	}

	return Diff{Title: title, Changes: current.shownChanges(), Empty: "No changes are staged."}
}

// descriptorFor looks up a kind that can be edited in the shell.
func (shell *Shell) descriptorFor(kindName string) (resource.Descriptor, humane.Error) {
	descriptor, known := shell.backend.Registry().Lookup(kindName)
	if !known {
		return resource.Descriptor{}, humane.New(fmt.Sprintf("%q is not a known kind.", kindName),
			fmt.Sprintf("Use one of: %s.", strings.Join(shell.backend.Registry().Kinds(), ", ")))
	}

	if descriptor.ReadOnly {
		return resource.Descriptor{}, humane.New(fmt.Sprintf("The controller only lets the CLI read %s.", descriptor.HumanPlural()),
			fmt.Sprintf("Look at them with `do show running-config %s`.", descriptor.Kind))
	}

	return descriptor, nil
}

// enterNetwork enters the resource mode of a network.
func (shell *Shell) enterNetwork(ctx context.Context, args arguments) outcome {
	return shell.enterObject(ctx, string(resource.KindNetwork), args.get("name"))
}

// enterWifi enters the resource mode of a WiFi network.
func (shell *Shell) enterWifi(ctx context.Context, args arguments) outcome {
	return shell.enterObject(ctx, string(resource.KindWifiBroadcast), args.get("name"))
}

// enterResource enters the resource mode of any kind.
func (shell *Shell) enterResource(ctx context.Context, args arguments) outcome {
	return shell.enterObject(ctx, args.get("kind"), args.get("name"))
}

// enterObject enters the resource mode of an object, staging a new object
// when the name does not exist yet.
func (shell *Shell) enterObject(ctx context.Context, kindName, name string) outcome {
	descriptor, descriptorErr := shell.descriptorFor(kindName)
	if descriptorErr != nil {
		return failed(descriptorErr)
	}

	// One list call finds the object; only the one that is edited is read
	// with its whole configuration.
	_, summaries, listErr := shell.summarizeKind(ctx, kindName)
	if listErr != nil {
		return failed(listErr)
	}

	if index := indexOfName(summaries, name); index >= 0 {
		found := summaries[index]

		existing, getErr := shell.backend.Client().GetResource(ctx, shell.backend.Site(), descriptor, found.Metadata.ID)
		if getErr != nil {
			return failed(humane.Wrap(getErr,
				fmt.Sprintf("The %s %q could not be read.", descriptor.Singular, found.Metadata.Name),
				"Check that the controller is reachable, then try again."))
		}

		if existing.Metadata.ID == "" {
			existing.Metadata.ID = found.Metadata.ID
		}

		shell.push(mode{kind: ModeResource, edit: newEdit(descriptor, found.Metadata.Name, existing)})

		return outcome{blocks: []Block{guide("Changes in this mode are staged. `diff` shows them; only `commit` applies them.")}}
	}

	if descriptor.Singleton {
		return failed(humane.New(fmt.Sprintf("There is no %s %q, and %s cannot be created.", descriptor.Singular, name, descriptor.HumanPlural()),
			fmt.Sprintf("List them with `do show running-config %s`.", descriptor.Kind)))
	}

	shell.push(mode{kind: ModeResource, edit: newEdit(descriptor, name, api.Manifest{Kind: descriptor.Kind})})

	return outcome{blocks: []Block{guide(
		fmt.Sprintf("New %s %q. Only `commit` creates it; leaving the mode without it discards it.", descriptor.Singular, name),
	)}}
}

// currentEdit returns the edit of the current resource mode.
func (shell *Shell) currentEdit() (*edit, humane.Error) {
	if current := shell.top().edit; current != nil {
		return current, nil
	}

	return nil, humane.New("This command only works while editing an object.",
		"Enter a mode such as `network <name>` from configuration mode first.")
}

// staged confirms a staged change in one line.
func (current *edit) staged(what string) outcome {
	current.touch()

	return outcome{blocks: []Block{guide(fmt.Sprintf("Staged: %s (%d pending, `commit` applies).", what, len(current.changes())))}}
}

// setField stages a value for a field.
func (shell *Shell) setField(args arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	path := args.get("path")
	value := parseValue(args.get("value"), args.quoted["value"])

	if setErr := current.spec.set(path, value); setErr != nil {
		return failed(setErr)
	}

	if name, isText := value.(string); isText && path == current.descriptor.NameField && name != "" {
		current.name = name
	}

	return current.staged(path + " = " + shownValue(path, value))
}

// unsetField stages the removal of a field.
func (shell *Shell) unsetField(args arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	path := args.get("path")
	if !current.spec.unset(path) {
		return failed(humane.New(fmt.Sprintf("The object has no field %q.", path),
			"Run `show` to see its fields; tab completes field paths."))
	}

	return current.staged(path + " removed")
}

// enableObject stages enabling the object.
func (shell *Shell) enableObject(_ arguments) outcome {
	return shell.stageEnabled(true)
}

// disableObject stages disabling the object.
func (shell *Shell) disableObject(_ arguments) outcome {
	return shell.stageEnabled(false)
}

// stageEnabled stages the enabled field of the object.
func (shell *Shell) stageEnabled(enabled bool) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	current.spec[enabledField] = enabled

	return current.staged(enabledField + " = " + strconv.FormatBool(enabled))
}

// setVLAN stages the VLAN ID of a network.
func (shell *Shell) setVLAN(args arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	id, parseErr := strconv.ParseInt(args.get("id"), 10, 64)
	if parseErr != nil || id < minVLAN || id > maxVLAN {
		return failed(humane.New(fmt.Sprintf("%q is not a VLAN ID.", args.get("id")),
			fmt.Sprintf("Use a number from %d to %d, as in `vlan 20`.", minVLAN, maxVLAN)))
	}

	current.spec[vlanField] = id

	return current.staged(vlanField + " = " + strconv.FormatInt(id, 10))
}

// showDiff shows the staged changes.
func (shell *Shell) showDiff(_ arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	return outcome{data: current.shownChanges(), blocks: []Block{current.diff()}}
}

// commitEdit applies the staged changes and stays in the mode.
func (shell *Shell) commitEdit(ctx context.Context, _ arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	if !current.dirty() {
		return outcome{blocks: []Block{info("Nothing to commit.")}}
	}

	return shell.commit(ctx, current)
}

// commit prints the staged changes and sends the object to the controller.
func (shell *Shell) commit(ctx context.Context, current *edit) outcome {
	if current == nil {
		return outcome{}
	}

	result := outcome{blocks: []Block{current.diff()}}
	desired := current.manifest(shell.backend.Site())
	client := shell.backend.Client()

	var (
		stored  api.Manifest
		sendErr humane.Error
		verb    = "updated"
	)

	if current.isNew() {
		verb = "created"
		stored, sendErr = client.CreateResource(ctx, shell.backend.Site(), current.descriptor, desired)
	} else {
		stored, sendErr = client.UpdateResource(ctx, shell.backend.Site(), current.descriptor, desired)
	}

	if sendErr != nil {
		result.err = humane.Wrap(sendErr,
			fmt.Sprintf("The %s %q could not be %s.", current.descriptor.Singular, current.name, verb),
			"Fix the staged fields with `set` and `commit` again, or discard them with `abort`.")

		return result
	}

	if stored.Spec == nil {
		stored.Spec = desired.Spec
	}

	if stored.Metadata.ID == "" {
		stored.Metadata.ID = desired.Metadata.ID
	}

	current.original = stored
	current.spec = fields(stored.Spec).clone()
	current.touch()

	result.changed = true
	result.touched = []cacheKey{kindKey(current.descriptor.Kind)}
	result.data = manifest.RedactManifest(stored)
	result.blocks = append(result.blocks,
		success(fmt.Sprintf("%s %q %s.", capitalize(current.descriptor.Singular), current.name, verb)))

	return result
}

// capitalize upper-cases the first letter of a text.
func capitalize(text string) string {
	if text == "" {
		return text
	}

	return strings.ToUpper(text[:1]) + text[1:]
}

// abortEdit discards the staged changes and leaves the mode.
func (shell *Shell) abortEdit(_ arguments) outcome {
	current, editErr := shell.currentEdit()
	if editErr != nil {
		return failed(editErr)
	}

	discarded := len(current.changes())
	shell.stack = shell.stack[:len(shell.stack)-1]

	if current.isNew() {
		return outcome{blocks: []Block{info(fmt.Sprintf("Discarded the new %s %q.", current.descriptor.Singular, current.name))}}
	}

	return outcome{blocks: []Block{info("Discarded " + format.Plural(discarded, "staged change", "staged changes") + ".")}}
}

// deleteNetwork deletes a network after confirmation.
func (shell *Shell) deleteNetwork(ctx context.Context, args arguments) outcome {
	return shell.deleteObject(ctx, string(resource.KindNetwork), args.get("name"))
}

// deleteWifi deletes a WiFi network after confirmation.
func (shell *Shell) deleteWifi(ctx context.Context, args arguments) outcome {
	return shell.deleteObject(ctx, string(resource.KindWifiBroadcast), args.get("name"))
}

// deleteResource deletes an object of any kind.
func (shell *Shell) deleteResource(ctx context.Context, args arguments) outcome {
	return shell.deleteObject(ctx, args.get("kind"), args.get("name"))
}

// deleteObject deletes an object after confirmation.
func (shell *Shell) deleteObject(ctx context.Context, kindName, name string) outcome {
	descriptor, descriptorErr := shell.descriptorFor(kindName)
	if descriptorErr != nil {
		return failed(descriptorErr)
	}

	if descriptor.Singleton {
		return failed(humane.New(fmt.Sprintf("%s cannot be deleted, only changed.", capitalize(descriptor.HumanPlural())),
			fmt.Sprintf("Edit it with `resource %s %s`.", descriptor.Kind, quoteWord(name))))
	}

	_, manifests, listErr := shell.summarizeKind(ctx, kindName)
	if listErr != nil {
		return failed(listErr)
	}

	index := indexOfName(manifests, name)
	if index < 0 {
		return failed(humane.New(fmt.Sprintf("There is no %s %q.", descriptor.Singular, name),
			fmt.Sprintf("List them with `do show running-config %s`.", descriptor.Kind)))
	}

	target := manifests[index]

	return outcome{confirm: &confirmation{
		question: fmt.Sprintf("Delete the %s %q?", descriptor.Singular, target.Metadata.Name),
		run: func(ctx context.Context) outcome {
			if deleteErr := shell.backend.Client().DeleteResource(ctx, shell.backend.Site(), descriptor, target.Metadata.ID); deleteErr != nil {
				return failed(humane.Wrap(deleteErr,
					fmt.Sprintf("The %s %q could not be deleted.", descriptor.Singular, target.Metadata.Name),
					"Check whether something still uses it, such as a WiFi network or a port profile."))
			}

			return outcome{changed: true, touched: []cacheKey{kindKey(descriptor.Kind)}, blocks: []Block{
				success(fmt.Sprintf("%s %q deleted.", capitalize(descriptor.Singular), target.Metadata.Name)),
			}}
		},
	}}
}
