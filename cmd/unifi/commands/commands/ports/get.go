package ports

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	portsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/ports"
)

// getConfig holds the flags of `unifi ports get`.
type getConfig struct {
	up     bool
	down   bool
	poe    bool
	filter string

	application *app.App
}

// DevicePorts is the structured form of one device in the site-wide port
// listing.
type DevicePorts struct {
	// Device is the device's name.
	Device string `json:"device" yaml:"device"`

	// MAC is the device's MAC address.
	MAC string `json:"mac" yaml:"mac"`

	// Model is the device's hardware model.
	Model string `json:"model" yaml:"model"`

	// Ports lists the device's ports, or the selected ones.
	Ports []api.Port `json:"ports" yaml:"ports"`
}

// newGetCommand returns `unifi ports get`.
func newGetCommand(opts *options) *cobra.Command {
	cfg := &getConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:     "get [device] [port]",
		Aliases: []string{"list", "ls"},
		Short:   "Show the ports of every switch, of one device, or one port",
		Long: "Show switch ports.\n\n" +
			"Without arguments every switch and gateway is drawn as its faceplate,\n" +
			"with how many ports are up and how much PoE power it delivers. With a\n" +
			"device the faceplate is followed by a table of its ports. With a device\n" +
			"and a port, named by its name or its number, that port is shown in full.\n\n" +
			"Narrow the ports with --up, --down and --poe, or with --filter, which\n" +
			"takes comma-separated terms such as `speedMbps<1000,profile=IoT` or a\n" +
			"bare word that matches any text field. Fields: " + strings.Join(query.PortFields(), ", ") + ".",
		Example: "  unifi ports get\n" +
			"  unifi ports get \"Core Switch\"\n" +
			"  unifi ports get \"Core Switch\" --poe\n" +
			"  unifi ports get \"Core Switch\" --down --output wide\n" +
			"  unifi ports get \"Core Switch\" NAS\n" +
			"  unifi ports get \"Core Switch\" 17 --output yaml\n" +
			"  unifi ports get --poe --output json",
		Args:              support.RangeArgs(0, "device", "port"),
		ValidArgsFunction: completion.DevicePorts(opts.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, cfg, args)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&cfg.up, "up", false, "only ports with link")
	flags.BoolVar(&cfg.down, "down", false, "only ports without link")
	flags.BoolVar(&cfg.poe, "poe", false, "only ports that deliver PoE power")
	flags.StringVarP(&cfg.filter, "filter", "f", "", "filter expression, such as 'speedMbps<1000,profile=IoT'")

	cmd.MarkFlagsMutuallyExclusive("up", "down")
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.None)

	return cmd
}

// runGet shows the overview, one device's ports, or one port.
func runGet(cmd *cobra.Command, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	_, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return devicesErr
	}

	if len(args) == 0 {
		return cfg.overview(scope, devices)
	}

	device, findErr := query.FindDevice(devices, args[0])
	if findErr != nil {
		return findErr
	}

	viewOptions := portsview.Options{Wide: scope.Wide(), Filtered: cfg.selective()}

	if len(args) == 2 {
		port, portErr := query.FindPort(device, args[1])
		if portErr != nil {
			return portErr
		}

		return scope.Emit(port, func() string {
			return portsview.Describe(scope.Theme, device, port, scope.Width, viewOptions)
		})
	}

	if len(device.Ports) == 0 {
		return humane.New("The device \""+device.Name+"\" has no ports.",
			"Pick a switch or gateway; see them all with `unifi ports get`.")
	}

	selected, selectErr := cfg.selectPorts(device.Ports)
	if selectErr != nil {
		return selectErr
	}

	return scope.Emit(selected, func() string {
		// A faceplate above an empty table reads as a broken listing; say
		// in one line what the selection came to.
		if len(selected) == 0 && cfg.selective() {
			return notice.Info(scope.Theme, cfg.nothingSelected("of "+device.Name),
				fmt.Sprintf("See every port with `unifi ports get %q`.", device.Name)).Render(scope.Width)
		}

		return portsview.List(scope.Theme, device, selected, scope.Width, viewOptions)
	})
}

// overview shows every device with ports: as faceplates, or, when ports are
// being selected, as one port table per device with matches.
func (cfg *getConfig) overview(scope *support.Scope, devices []api.Device) error {
	if sortErr := query.SortDevices(devices, "", false); sortErr != nil {
		return sortErr
	}

	viewOptions := portsview.Options{Wide: scope.Wide(), Filtered: cfg.selective()}
	listing := make([]DevicePorts, 0, len(devices))
	matching := make([]api.Device, 0, len(devices))

	for _, device := range devices {
		selected, selectErr := cfg.selectPorts(device.Ports)
		if selectErr != nil {
			return selectErr
		}

		if len(selected) == 0 {
			continue
		}

		matching = append(matching, device)
		listing = append(listing, DevicePorts{Device: device.Name, MAC: device.MAC, Model: device.Model, Ports: selected})
	}

	return scope.Emit(listing, func() string {
		if !cfg.selective() {
			return portsview.Overview(scope.Theme, matching, scope.Width, viewOptions)
		}

		if len(matching) == 0 {
			return notice.Info(scope.Theme, cfg.nothingSelected("on this site"),
				"See every port with `unifi ports get`.").Render(scope.Width)
		}

		blocks := make([]string, 0, len(matching))
		for index, device := range matching {
			blocks = append(blocks, portsview.List(scope.Theme, device, listing[index].Ports, scope.Width, viewOptions))
		}

		return layout.Rows(1, blocks...)
	})
}

// selective reports whether any flag narrows the ports.
func (cfg *getConfig) selective() bool {
	return cfg.up || cfg.down || cfg.poe || strings.TrimSpace(cfg.filter) != ""
}

// nothingSelected words the line shown when the selection leaves no port.
// where places the ports, as in "of Core Switch" or "on this site". A single
// shortcut flag is named for what it asks; anything else is "the filter".
func (cfg *getConfig) nothingSelected(where string) string {
	filtered := strings.TrimSpace(cfg.filter) != ""

	switch {
	case cfg.poe && !cfg.up && !cfg.down && !filtered:
		return fmt.Sprintf("No port %s is delivering PoE power.", where)
	case cfg.down && !cfg.poe && !filtered:
		return fmt.Sprintf("No port %s is down.", where)
	case cfg.up && !cfg.poe && !filtered:
		return fmt.Sprintf("No port %s is up.", where)
	}

	return fmt.Sprintf("No port %s matches the filter.", where)
}

// selectPorts applies the shortcut flags and the filter.
func (cfg *getConfig) selectPorts(ports []api.Port) ([]api.Port, humane.Error) {
	kept := make([]api.Port, 0, len(ports))

	for _, port := range ports {
		if cfg.keeps(port) {
			kept = append(kept, port)
		}
	}

	return query.FilterPorts(kept, cfg.filter)
}

// keeps reports whether a port passes the shortcut flags.
func (cfg *getConfig) keeps(port api.Port) bool {
	switch {
	case cfg.up && !port.Up:
		return false
	case cfg.down && port.Up:
		return false
	case cfg.poe && !port.PoEActive:
		return false
	}

	return true
}
