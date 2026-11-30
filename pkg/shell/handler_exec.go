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

// exitMode goes up one mode, or leaves the shell from exec mode.
func (shell *Shell) exitMode(ctx context.Context, _ arguments) outcome {
	if shell.top().kind == ModeExec {
		return outcome{quit: true}
	}

	return shell.leaveTo(ctx, len(shell.stack)-1)
}

// endModes returns to exec mode.
func (shell *Shell) endModes(ctx context.Context, _ arguments) outcome {
	return shell.leaveTo(ctx, execDepth)
}

// quitShell applies staged changes and leaves the shell.
func (shell *Shell) quitShell(ctx context.Context, _ arguments) outcome {
	left := shell.leaveTo(ctx, execDepth)
	if left.err != nil {
		return left
	}

	left.quit = true

	return left
}

// leaveTo pops modes until the stack has the given depth. Leaving a
// resource mode applies its staged changes; when that fails the shell stays
// in the mode so nothing is lost.
func (shell *Shell) leaveTo(ctx context.Context, depth int) outcome {
	result := outcome{}

	for len(shell.stack) > max(depth, execDepth) {
		top := shell.top()

		if top.edit != nil && top.edit.dirty() {
			result = result.then(shell.commit(ctx, top.edit))
			if result.err != nil {
				return result
			}
		}

		shell.stack = shell.stack[:len(shell.stack)-1]
	}

	return result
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

	return outcome{confirm: &confirmation{
		question: fmt.Sprintf("Proceed with reload of %q? Its clients lose their connection.", device.Name),
		run: func(ctx context.Context) outcome {
			return shell.deviceAction(ctx, device, api.DeviceActionRestart, fmt.Sprintf("%s is restarting.", device.Name))
		},
	}}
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

	return outcome{confirm: &confirmation{
		question: fmt.Sprintf("Upgrade %q from %s to %s? It restarts during the upgrade.", device.Name, device.Version, device.UpgradeVersion),
		run: func(ctx context.Context) outcome {
			return shell.deviceAction(ctx, device, api.DeviceActionUpgrade,
				fmt.Sprintf("%s is upgrading to %s.", device.Name, device.UpgradeVersion))
		},
	}}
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

	return outcome{changed: true, blocks: []Block{success(message)}}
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

// clientAction performs an action on a client and reports it.
func (shell *Shell) clientAction(ctx context.Context, args arguments, action api.ClientAction) outcome {
	client, findErr := shell.targetClient(ctx, args)
	if findErr != nil {
		return failed(findErr)
	}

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

	return outcome{changed: true, blocks: []Block{success(message)}}
}

// clientPairs describes one client.
func clientPairs(client api.Client) Pairs {
	connection := clientConnection(client)

	items := []Pair{
		{Label: "Link", Value: connection.Text, Tone: connection.Tone},
		{Label: "Address", Value: orPlaceholder(client.IP)},
		{Label: labelMAC, Value: client.MAC},
		{Label: "Vendor", Value: orPlaceholder(client.Vendor)},
		{Label: "Network", Value: orPlaceholder(client.Network) + " (VLAN " + strconv.Itoa(client.VLAN) + ")"},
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
		}},
		Pairs{Title: "When changes apply", Items: []Pair{
			{Label: "interface", Value: "Immediately, like a running-config: every command changes the port and confirms in one line."},
			{Label: "network, wifi, resource", Value: "Staged. `diff` shows what is staged, `commit` applies it, `abort` discards it. Leaving the mode applies it too, after printing the changes. The prompt shows `*` while changes are staged."},
			{Label: "reload, upgrade, no ...", Value: "Ask first. Enter or `y` proceeds, anything else cancels."},
		}},
		Pairs{Title: "Typing", Items: []Pair{
			{Label: "abbreviations", Value: "Every keyword can be shortened while it stays unambiguous: `sh int`, `conf t`. `sh` always means show; shorten shutdown to `shut`."},
			{Label: "names", Value: "Names with blanks work quoted (\"Core Switch\") or as typed, when they match a known name."},
			{Label: "?", Value: "Lists what can follow, at any point of a line. Inside quotes it is a plain character."},
			{Label: "tab", Value: "Completes keywords and names; press it again to cycle through several candidates."},
			{Label: "filters", Value: "Append " + describeFilters() + " to any command."},
			{Label: "keys", Value: "up/down history, ctrl+r search, ctrl+a/e line ends, alt+b/f words, ctrl+w/u/k delete, ctrl+l clear, ctrl+c cancel."},
		}},
	}}
}
