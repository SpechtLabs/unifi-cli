// Package buckle makes unifi-cli a plugin of Buckle, the change orchestrator:
// its driver keeps the networks, WiFi networks and switch port profiles of a
// UniFi site as a Buckle configuration repository describes them.
//
// A target is one site of one controller, and a unit is a set of unifi-cli
// manifests, the same documents `unifi export` writes. Objects are found on
// the controller by their name, so the driver keeps no state of its own.
//
//	plugin.go      the driver, its options and the plugin that offers it
//	target.go      a target's spec and the one client kept per target
//	unit.go        a unit's spec and the manifests it lists
//	references.go  references to other objects, by name or by ID
//	plan.go        the steps that make a site match a unit
//	render.go      the text of a step's diff
//	check.go       the health of a unit and whether a target can take work
//	schema.go      the JSON schemas of the specs
package buckle

import (
	"context"
	"log/slog"
	"sync"
	"time"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	unifiimpl "github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// DriverName is the driver's name: the folder of its units in a Buckle
// repository, and the `driver` of its targets.
const DriverName = "unifi"

// Connection is how a target's controller is reached.
type Connection struct {
	// Address is the controller's address as a user types it, such as
	// "https://192.168.1.1".
	Address string

	// APIKey authenticates the calls.
	APIKey string

	// InsecureSkipTLSVerify disables certificate verification.
	InsecureSkipTLSVerify bool

	// CAFile is a PEM file with the controller's certificate authority.
	CAFile string
}

// Connector builds the client of a controller. It is called once per target,
// and again only when the target's spec changes.
type Connector func(connection Connection) (unifi.Client, humane.Error)

// Option configures a Driver.
type Option func(*options)

type options struct {
	version  string
	logger   *slog.Logger
	connect  Connector
	registry resource.Registry
	clock    func() time.Time
}

// WithVersion sets the version the plugin reports to the server.
func WithVersion(version string) Option {
	return func(options *options) { options.version = version }
}

// WithLogger sets the logger of the driver.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithConnector sets how clients are built, so that the caller's
// instrumentation and address rules apply.
func WithConnector(connect Connector) Option {
	return func(options *options) { options.connect = connect }
}

// WithRegistry sets the catalog of resource kinds.
func WithRegistry(registry resource.Registry) Option {
	return func(options *options) { options.registry = registry }
}

// WithClock sets the clock that times health checks.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// resolveOptions applies the options over the production defaults.
func resolveOptions(setters []Option) options {
	resolved := options{}

	for _, setter := range setters {
		if setter != nil {
			setter(&resolved)
		}
	}

	if resolved.version == "" {
		resolved.version = "dev"
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	if resolved.connect == nil {
		resolved.connect = connectDirectly
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if len(resolved.registry.All()) == 0 {
		resolved.registry = resource.Builtin()
	}

	return resolved
}

// connectDirectly builds the real client, with the address as the root of
// the Network application.
func connectDirectly(connection Connection) (unifi.Client, humane.Error) {
	return unifiimpl.New(connection.Address,
		unifiimpl.WithAPIKey(connection.APIKey),
		unifiimpl.WithInsecureSkipVerify(connection.InsecureSkipTLSVerify),
		unifiimpl.WithCAFile(connection.CAFile),
	), nil
}

// Driver is the UniFi driver. It is safe for concurrent use.
type Driver struct {
	options options

	mu       sync.Mutex
	sessions map[string]*session
}

// New returns the driver.
func New(setters ...Option) *Driver {
	return &Driver{options: resolveOptions(setters), sessions: map[string]*session{}}
}

// Definition is the driver as the Buckle SDK takes it.
func (driver *Driver) Definition() sdk.Driver {
	return sdk.Driver{
		Name:         DriverName,
		UnitSchema:   unitSchema,
		TargetSchema: targetSchema,
		Plan: func(ctx context.Context, unit *sdk.Unit) ([]sdk.Step, error) {
			steps, planErr := driver.plan(ctx, unit)

			return steps, forSDK(planErr)
		},
		Check: func(ctx context.Context, unit *sdk.Unit) ([]sdk.Reading, error) {
			readings, checkErr := driver.check(ctx, unit)

			return readings, forSDK(checkErr)
		},
		Ready: func(ctx context.Context, target *sdk.Target) error {
			return forSDK(driver.ready(ctx, target))
		},
	}
}

// Plugin is the plugin that offers the driver, for sdk.Serve.
func (driver *Driver) Plugin() sdk.Plugin {
	return sdk.Plugin{Name: "unifi", Version: driver.options.version, Drivers: []sdk.Driver{driver.Definition()}}
}
