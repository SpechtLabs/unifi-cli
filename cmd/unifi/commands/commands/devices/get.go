package devices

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
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// getConfig holds the flags of `unifi devices get`.
type getConfig struct {
	filter     string
	sort       string
	reverse    bool
	limit      int
	deviceType string
	offline    bool
	upgradable bool
	pending    bool

	application *app.App
}

// deviceTypes lists the values of --type.
func deviceTypes() []string {
	return []string{string(api.DeviceGateway), string(api.DeviceSwitch), string(api.DeviceAccessPoint)}
}

// newGetCommand returns `unifi devices get`.
func newGetCommand(opts *options) *cobra.Command {
	cfg := &getConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:     "get [device]",
		Aliases: []string{"list", "ls"},
		Short:   "List devices, or show one",
		Long: "List the gateways, switches and access points of the site.\n\n" +
			"A device whose firmware can be updated carries an arrow next to its\n" +
			"version; `--output wide` shows the version the update installs.\n\n" +
			"Narrow the list with the shortcut flags or with --filter, which takes\n" +
			"comma-separated terms such as `type=switch,cpuPercent>50` or a bare word\n" +
			"that matches any text field. Fields:\n\n" + support.FieldList(query.DeviceFields()) + "\n\n" +
			"`uptime` takes a duration, as in `uptime<7d`; `uptimeSeconds` is the same\n" +
			"in plain seconds, as JSON and YAML output carry it.",
		Example: "  unifi devices get\n" +
			"  unifi devices get --type switch --output wide\n" +
			"  unifi devices get --offline\n" +
			"  unifi devices get --upgradable\n" +
			"  unifi devices get --sort cpu --limit 3\n" +
			"  unifi devices get --filter 'clients>10'\n" +
			"  unifi devices get --filter 'state=ONLINE,uptime<7d'\n" +
			"  unifi devices get \"Core Switch\" --output yaml",
		Args:              support.RangeArgs(0, "device"),
		ValidArgsFunction: completion.FirstArg(completion.Devices(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, cfg, args)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&cfg.filter, "filter", "", "filter expression, such as 'type=switch,cpuPercent>50'")
	flags.StringVar(&cfg.sort, "sort", "", "sort key: "+strings.Join(query.DeviceSortKeys(), ", "))
	flags.BoolVar(&cfg.reverse, "reverse", false, "reverse the sort order")
	flags.IntVar(&cfg.limit, "limit", 0, "show at most this many devices")
	flags.StringVar(&cfg.deviceType, "type", "", "only devices of this type: "+strings.Join(deviceTypes(), ", "))
	flags.BoolVar(&cfg.offline, "offline", false, "only devices that are offline")
	flags.BoolVar(&cfg.upgradable, "upgradable", false, "only devices with a firmware update available")
	flags.BoolVar(&cfg.pending, "pending", false, "only devices waiting for adoption")

	cmd.MarkFlagsMutuallyExclusive("offline", "pending")
	_ = cmd.RegisterFlagCompletionFunc("sort", completion.Fixed(query.DeviceSortKeys()...))
	_ = cmd.RegisterFlagCompletionFunc("type", completion.Fixed(deviceTypes()...))
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.Filter(query.DeviceFields()))
	_ = cmd.RegisterFlagCompletionFunc("limit", completion.None)

	return cmd
}

// runGet lists the devices or shows the one named by the argument.
func runGet(cmd *cobra.Command, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	if limitErr := support.CheckLimit(cfg.limit, "devices"); limitErr != nil {
		return limitErr
	}

	wanted, typeErr := parseDeviceType(cfg.deviceType)
	if typeErr != nil {
		return typeErr
	}

	_, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return devicesErr
	}

	viewOptions := devicesview.Options{Wide: scope.Wide(), Now: cfg.application.Now()}

	if len(args) == 1 {
		device, findErr := query.FindDevice(devices, args[0])
		if findErr != nil {
			return findErr
		}

		return scope.Emit(device, func() string {
			return scope.Table(devicesview.Table(scope.Theme, []api.Device{device}, viewOptions))
		})
	}

	selected, selectErr := cfg.selectDevices(devices, wanted)
	if selectErr != nil {
		return selectErr
	}

	return scope.Emit(selected, func() string {
		return scope.Table(devicesview.Table(scope.Theme, selected, viewOptions))
	})
}

// parseDeviceType reads the value of --type.
func parseDeviceType(value string) (api.DeviceType, humane.Error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return "", nil
	case "gateway", "gateways", "gw", "router":
		return api.DeviceGateway, nil
	case "switch", "switches", "sw":
		return api.DeviceSwitch, nil
	case "ap", "aps", "access-point", "accesspoint":
		return api.DeviceAccessPoint, nil
	}

	return "", humane.New(fmt.Sprintf("%q is not a device type.", value),
		fmt.Sprintf("Use one of: %s.", strings.Join(deviceTypes(), ", ")))
}

// selectDevices applies the shortcut flags, the filter, the sort order and
// the limit.
func (cfg *getConfig) selectDevices(devices []api.Device, wanted api.DeviceType) ([]api.Device, error) {
	kept := make([]api.Device, 0, len(devices))

	for _, device := range devices {
		if cfg.keeps(device, wanted) {
			kept = append(kept, device)
		}
	}

	filtered, filterErr := query.FilterDevices(kept, cfg.filter)
	if filterErr != nil {
		return nil, filterErr
	}

	if sortErr := query.SortDevices(filtered, cfg.sort, cfg.reverse); sortErr != nil {
		return nil, sortErr
	}

	if cfg.limit > 0 && len(filtered) > cfg.limit {
		filtered = filtered[:cfg.limit]
	}

	return filtered, nil
}

// keeps reports whether a device passes the shortcut flags.
func (cfg *getConfig) keeps(device api.Device, wanted api.DeviceType) bool {
	switch {
	case wanted != "" && device.Type != wanted:
		return false
	case cfg.offline && device.State != api.DeviceOffline:
		return false
	case cfg.upgradable && !device.Upgradable:
		return false
	case cfg.pending && device.State != api.DevicePendingAdoption:
		return false
	}

	return true
}
