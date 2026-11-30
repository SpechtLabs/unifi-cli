package shell

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// configDepth is the depth of the mode stack in configuration mode: exec
// below, config on top.
const configDepth = 2

// execDepth is the depth of the mode stack in exec mode.
const execDepth = 1

// enterConfig enters configuration mode.
func (shell *Shell) enterConfig(_ arguments) outcome {
	if shell.top().kind != ModeExec {
		return outcome{blocks: []Block{guide("Already in configuration mode.")}}
	}

	shell.push(mode{kind: ModeConfig})

	return outcome{blocks: []Block{guide("Enter configuration commands, one per line. End with `end` or ctrl+z.")}}
}

// clearScreen asks the front end to clear the screen.
func (shell *Shell) clearScreen(_ arguments) outcome {
	return outcome{clear: true}
}

// exitMode goes up one mode, or leaves the shell from exec mode.
func (shell *Shell) exitMode(_ arguments) outcome {
	if shell.top().kind == ModeExec {
		return outcome{quit: true}
	}

	return shell.leaveTo(len(shell.stack) - 1)
}

// endModes returns to exec mode.
func (shell *Shell) endModes(_ arguments) outcome {
	return shell.leaveTo(execDepth)
}

// quitShell applies staged changes and leaves the shell.
func (shell *Shell) quitShell(_ arguments) outcome {
	left := shell.leaveTo(execDepth)
	if left.err != nil {
		return left
	}

	left.quit = true

	return left
}

// leaveTo pops modes until the stack has the given depth. Nothing is ever
// applied on the way out: staged changes of a resource mode are discarded,
// with a notice at the prompt. A script that leaves staged changes behind
// fails instead, and the shell stays in the mode.
func (shell *Shell) leaveTo(depth int) outcome {
	result := outcome{}

	for len(shell.stack) > max(depth, execDepth) {
		if top := shell.top(); top.edit != nil && top.edit.dirty() {
			result = result.then(shell.discard(top.edit))
		}

		if result.err != nil {
			return result
		}

		shell.stack = shell.stack[:len(shell.stack)-1]
	}

	return result
}

// discard handles leaving a resource mode with uncommitted work. Only an
// explicit `commit` applies anything, so a mistyped name never creates an
// object and ctrl+d never changes the network. At the prompt the staged
// work is discarded with a notice; a script fails instead, because it ends
// in a state its author did not write down.
func (shell *Shell) discard(current *edit) outcome {
	if current == nil {
		return outcome{}
	}

	staged := format.Plural(len(current.changes()), "staged change", "staged changes")
	object := fmt.Sprintf("%s %q", current.descriptor.Singular, current.name)

	if shell.script {
		problem := fmt.Sprintf("The script leaves the %s without applying its %s.", object, staged)
		if current.isNew() {
			problem = fmt.Sprintf("The script leaves the new %s without creating it.", object)
		}

		return failed(humane.New(problem,
			"Add a `commit` line before the script leaves the mode.",
			"Add `abort` instead if the changes are not wanted."))
	}

	message := fmt.Sprintf("Discarded %s of the %s. Use `commit` to apply.", staged, object)
	if current.isNew() {
		message = fmt.Sprintf("The new %s was not created. Use `commit` to create it.", object)
	}

	return outcome{blocks: []Block{Notice{Kind: NoticeWarning, Message: message}}}
}

// useSite switches the shell to another site.
func (shell *Shell) useSite(ctx context.Context, args arguments) outcome {
	if shell.top().kind != ModeExec {
		return failed(humane.New("The site can only be switched from exec mode.",
			"Leave configuration mode with `end` first."))
	}

	site, useErr := shell.backend.UseSite(ctx, args.get("site"))
	if useErr != nil {
		return failed(humane.Wrap(useErr, fmt.Sprintf("The shell could not switch to the site %q.", args.get("site")),
			"List the sites with `show sites`."))
	}

	shell.cache.reset()

	return outcome{data: site, blocks: []Block{success(fmt.Sprintf("Now on site %q.", site.Name))}}
}

// targetDevice returns the device a command is about: the one named on the
// line, or the one of the current device mode.
func (shell *Shell) targetDevice(ctx context.Context, args arguments) (api.Device, humane.Error) {
	if args.has("device") {
		return shell.findDevice(ctx, args.get("device"))
	}

	if top := shell.top(); top.kind == ModeDevice {
		return top.device, nil
	}

	return api.Device{}, humane.New("No device was named.", "Name one, as in `reload \"Core Switch\"`.")
}

// reloadDevice restarts a device after confirmation.
func (shell *Shell) reloadDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.targetDevice(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	return shell.confirmed(ctx, device.State == api.DeviceOnline,
		fmt.Sprintf("Proceed with reload of %q? Its clients lose their connection.", device.Name),
		func(ctx context.Context) outcome {
			return shell.deviceAction(ctx, device, api.DeviceActionRestart, fmt.Sprintf("%s is restarting.", device.Name))
		})
}

// upgradeDevice installs the available firmware after confirmation.
func (shell *Shell) upgradeDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.targetDevice(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	if !device.Upgradable {
		return outcome{blocks: []Block{info(fmt.Sprintf("%s already runs the newest firmware (%s).", device.Name, device.Version))}}
	}

	return shell.confirmed(ctx, device.State == api.DeviceOnline,
		fmt.Sprintf("Upgrade %q from %s to %s? It restarts during the upgrade.", device.Name, device.Version, device.UpgradeVersion),
		func(ctx context.Context) outcome {
			return shell.deviceAction(ctx, device, api.DeviceActionUpgrade,
				fmt.Sprintf("%s is upgrading to %s.", device.Name, device.UpgradeVersion))
		})
}

// locateDevice blinks a device's LED.
func (shell *Shell) locateDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.targetDevice(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	return shell.deviceAction(ctx, device, api.DeviceActionLocate,
		fmt.Sprintf("%s is blinking. Stop it with `locate %s off`.", device.Name, quoteWord(device.Name)))
}

// unlocateDevice stops blinking a device's LED.
func (shell *Shell) unlocateDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.targetDevice(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	return shell.deviceAction(ctx, device, api.DeviceActionUnlocate, fmt.Sprintf("%s stopped blinking.", device.Name))
}

// deviceAction performs an action on a device and reports it.
func (shell *Shell) deviceAction(ctx context.Context, device api.Device, action api.DeviceAction, message string) outcome {
	if actionErr := shell.backend.Client().DeviceAction(ctx, shell.backend.Site(), device, action); actionErr != nil {
		return failed(humane.Wrap(actionErr, fmt.Sprintf("The device %q did not accept the %s.", device.Name, action),
			"Check its state with `show devices`."))
	}

	return outcome{changed: true, touched: []cacheKey{keyDevices}, blocks: []Block{success(message)}}
}

// targetClient returns the client a command is about: the one named on the
// line, or the one of the current client mode.
func (shell *Shell) targetClient(ctx context.Context, args arguments) (api.Client, humane.Error) {
	if !args.has("client") {
		if top := shell.top(); top.kind == ModeClient {
			return top.client, nil
		}

		return api.Client{}, humane.New("No client was named.", "Name one, as in `block nas`.")
	}

	clients, loadErr := shell.loadClients(ctx)
	if loadErr != nil {
		return api.Client{}, loadErr
	}

	client, findErr := query.FindClient(clients, args.get("client"))
	if findErr != nil {
		return api.Client{}, humane.Wrap(findErr, fmt.Sprintf("No client matches %q.", args.get("client")),
			"List the clients with `show clients`.",
			"Put names with blanks in quotes, or press tab to complete them.")
	}

	return client, nil
}

// blockClient blocks a client from the network.
func (shell *Shell) blockClient(ctx context.Context, args arguments) outcome {
	return shell.clientAction(ctx, args, api.ClientActionBlock)
}

// unblockClient lets a blocked client back on the network.
func (shell *Shell) unblockClient(ctx context.Context, args arguments) outcome {
	return shell.clientAction(ctx, args, api.ClientActionUnblock)
}

// kickClient disconnects a client so that it reconnects.
func (shell *Shell) kickClient(ctx context.Context, args arguments) outcome {
	return shell.clientAction(ctx, args, api.ClientActionReconnect)
}

// clientAction resolves the client of a command and acts on it.
func (shell *Shell) clientAction(ctx context.Context, args arguments, action api.ClientAction) outcome {
	client, findErr := shell.targetClient(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

	// Blocking a client that is connected cuts it off: that asks first,
	// like `unifi clients block`.
	return shell.confirmed(ctx, action == api.ClientActionBlock && client.Online && !client.Blocked,
		fmt.Sprintf("Block %q from the network? It is connected right now.", client.Name),
		func(ctx context.Context) outcome { return shell.actOnClient(ctx, client, action) })
}

// actOnClient performs an action on a client and reports it.
func (shell *Shell) actOnClient(ctx context.Context, client api.Client, action api.ClientAction) outcome {
	if actionErr := shell.backend.Client().ClientAction(ctx, shell.backend.Site(), client, action); actionErr != nil {
		return failed(humane.Wrap(actionErr, fmt.Sprintf("The client %q could not be changed (%s).", client.Name, action),
			"Check its state with `show clients`."))
	}

	message := ""

	switch action {
	case api.ClientActionBlock:
		message = fmt.Sprintf("%s is blocked. Undo with `unblock %s`.", client.Name, quoteWord(client.Name))
	case api.ClientActionUnblock:
		message = fmt.Sprintf("%s is unblocked.", client.Name)
	case api.ClientActionReconnect:
		message = fmt.Sprintf("%s was disconnected and will reconnect.", client.Name)
	case api.ClientActionForget:
		message = fmt.Sprintf("%s was forgotten.", client.Name)
	}

	return outcome{changed: true, touched: []cacheKey{keyClients}, blocks: []Block{success(message)}}
}

// clientPairs describes one client.
func clientPairs(client api.Client) Pairs {
	connection := clientConnection(client)

	items := []Pair{
		{Label: "Connection", Value: connection.Text, Tone: connection.Tone},
		{Label: "Address", Value: format.OrPlaceholder(client.IP)},
		{Label: labelMAC, Value: client.MAC},
		{Label: "Vendor", Value: format.OrPlaceholder(client.Vendor)},
		{Label: "Network", Value: format.OrPlaceholder(client.Network) + " (VLAN " + strconv.Itoa(client.VLAN) + ")"},
		{Label: labelUplink, Value: clientUplink(client)},
	}

	if client.Type == api.ClientWireless {
		items = append(items, Pair{
			Label: "WiFi",
			Value: strings.TrimSpace(client.SSID + " " + client.Band + " " + format.Signal(client.SignalDBm)),
		})
	}

	items = append(items,
		Pair{Label: "Traffic", Value: "down " + format.Rate(client.TxRateBps) + ", up " + format.Rate(client.RxRateBps)},
	)

	return Pairs{Title: client.Name, Items: items}
}

// showHelp explains how the shell works.
func (shell *Shell) showHelp(_ arguments) outcome {
	return outcome{blocks: []Block{
		Pairs{Title: "Modes", Items: []Pair{
			{Label: "exec  >", Value: "Look and act: show, reload, locate, upgrade, block, unblock, kick, site."},
			{Label: "config  #", Value: "`configure terminal` enters it. From there: interface, device, client, network, wifi, resource."},
			{Label: "leaving", Value: "`exit` goes up one mode, `end` or ctrl+z returns to exec mode, `quit` or ctrl+d leaves the shell."},
			{Label: "do", Value: "Runs an exec command from any configuration mode, as in `do show clients`."},
			{Label: "example", Value: "`conf t`, `network IoT`, `vlan 30`, `commit`, `end` moves a network to another VLAN; without `commit` nothing changes."},
		}},
		Pairs{Title: "When changes apply", Items: []Pair{
			{Label: "interface", Value: "Immediately, like a running-config: every command changes the port and confirms in one line. There is nothing to commit, and the prompt never shows `*`."},
			{Label: "network, wifi, resource", Value: "Staged. `diff` shows what is staged, and only `commit` applies it. The prompt shows `*` while something is staged. Leaving the mode by any means (`exit`, `end`, `quit`, ctrl+d, `abort`) discards it and says so; a script that leaves staged changes behind fails."},
			{Label: "confirmations", Value: "Commands that would cut something off ask first, like the command line: reload and upgrade of an online device, shutdown of a port with link or power, `poe off` on a port that delivers power, block of a connected client, and every `no ...` delete. Enter or `y` proceeds, anything else cancels. Scripts need `--yes`."},
		}},
		Pairs{Title: "Typing", Items: []Pair{
			{Label: "abbreviations", Value: "Every keyword can be shortened while it stays unambiguous: `sh int`, `conf t`. `sh` always means show; shorten shutdown to `shut`."},
			{Label: "names", Value: "Names with blanks work quoted (\"Core Switch\") or as typed, when they match a known name."},
			{Label: "?", Value: "Lists what can follow, at any point of a line. Inside quotes it is a plain character."},
			{Label: "tab", Value: "Completes keywords and names; press it again to cycle through several candidates."},
			{Label: "filters", Value: "Append " + describeFilters() + " to any command."},
			{Label: "keys", Value: "up/down history, ctrl+r search, ctrl+a/e line ends, alt+b/f words, ctrl+w/u/k delete, ctrl+l or `clear` clears the screen, ctrl+c cancels."},
		}},
	}}
}
