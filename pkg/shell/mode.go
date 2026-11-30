package shell

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// ModeKind names a mode of the shell.
type ModeKind string

// The modes of the shell.
const (
	// ModeExec is the mode the shell starts in: looking and acting.
	ModeExec ModeKind = "exec"

	// ModeConfig is the configuration mode entered with "configure terminal".
	ModeConfig ModeKind = "config"

	// ModeInterface configures one port or a range of ports of a device.
	ModeInterface ModeKind = "interface"

	// ModeDevice acts on one device.
	ModeDevice ModeKind = "device"

	// ModeClient acts on one client.
	ModeClient ModeKind = "client"

	// ModeResource edits one configuration object, such as a network.
	ModeResource ModeKind = "resource"
)

// mode is one entry of the mode stack with the object it is about.
type mode struct {
	kind ModeKind

	// device and ports are the target of the interface and device modes.
	device api.Device
	ports  []api.Port

	// portsLabel names the ports in the prompt: a port name or a range.
	portsLabel string

	// client is the target of the client mode.
	client api.Client

	// edit is the object the resource mode edits.
	edit *edit
}

// label returns the text between the parentheses of the prompt.
func (current mode) label() string {
	switch current.kind {
	case ModeExec:
		return ""
	case ModeConfig:
		return "config"
	case ModeInterface:
		prefix := "config-if:"
		if len(current.ports) > 1 {
			prefix = "config-if-range:"
		}

		return prefix + current.device.Name + "/" + current.portsLabel
	case ModeDevice:
		return "config-device:" + current.device.Name
	case ModeClient:
		return "config-client:" + current.client.Name
	case ModeResource:
		return current.edit.label()
	}

	return string(current.kind)
}

// Prompt is the prompt of the shell in its parts, so a front end can style
// them. String joins them the way a network operating system prints it.
type Prompt struct {
	// Context is the name of the context the shell is attached to.
	Context string

	// Site is the name of the site commands act on.
	Site string

	// Mode is the text between the parentheses, empty in exec mode.
	Mode string

	// Privileged reports whether the shell is in a configuration mode, which
	// ends the prompt with "#" instead of ">".
	Privileged bool

	// Confirm is the question of a pending confirmation. When set, the
	// prompt is the question alone.
	Confirm string
}

// String returns the prompt with a trailing blank.
func (prompt Prompt) String() string {
	if prompt.Confirm != "" {
		return prompt.Confirm + " [confirm] "
	}

	var builder strings.Builder

	builder.WriteString(prompt.Context)
	builder.WriteString("/")
	builder.WriteString(prompt.Site)

	if prompt.Mode != "" {
		builder.WriteString("(" + prompt.Mode + ")")
	}

	if prompt.Privileged {
		builder.WriteString("# ")
	} else {
		builder.WriteString("> ")
	}

	return builder.String()
}

// modeNames maps the kinds with a mode of their own name to the word used in
// the prompt and in the commands.
func modeNames() map[api.Kind]string {
	return map[api.Kind]string{
		resource.KindNetwork:       "network",
		resource.KindWifiBroadcast: "wifi",
	}
}

// modeWord returns the word naming a kind in prompts: "network", "wifi", or
// the lowercase kind.
func modeWord(kind api.Kind) string {
	if word, known := modeNames()[kind]; known {
		return word
	}

	return strings.ToLower(string(kind))
}
