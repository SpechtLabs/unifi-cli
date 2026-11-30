package backend_test

import (
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/backend"
	"github.com/spechtlabs/unifi-cli/pkg/shell/plain"
)

// newClient returns a mock controller with two sites.
func newClient() *unifimocks.Client {
	client := unifimocks.NewClient()
	client.SitesResult = append(client.SitesResult, api.Site{ID: "site-2", Name: "Lake House", InternalReference: "lake"})

	return client
}

func TestDefaults(t *testing.T) {
	client := newClient()
	current := backend.New(client, unifimocks.DefaultSite())

	if current.Client() != client {
		t.Errorf("Client() does not return the injected client")
	}

	if current.ContextName() != "unifi" {
		t.Errorf("ContextName() = %q, want the default", current.ContextName())
	}

	if current.Site().Name != "Default" {
		t.Errorf("Site() = %+v", current.Site())
	}

	if len(current.Registry().Kinds()) != len(resource.Builtin().Kinds()) {
		t.Errorf("Registry() is not the built-in catalog")
	}
}

func TestOptions(t *testing.T) {
	registry := resource.NewRegistry(resource.Descriptor{Kind: "Widget", Plural: "widgets", Singular: "widget"})
	current := backend.New(newClient(), unifimocks.DefaultSite(),
		backend.WithContextName("home"), backend.WithRegistry(registry), nil)

	if current.ContextName() != "home" {
		t.Errorf("ContextName() = %q", current.ContextName())
	}

	if kinds := current.Registry().Kinds(); len(kinds) != 1 || kinds[0] != "Widget" {
		t.Errorf("Registry() = %v", kinds)
	}
}

func TestUseSite(t *testing.T) {
	cases := []struct {
		name    string
		site    string
		want    string
		wantErr bool
	}{
		{name: "by name", site: "Lake House", want: "Lake House"},
		{name: "by name in another case", site: "lake house", want: "Lake House"},
		{name: "by internal reference", site: "lake", want: "Lake House"},
		{name: "by id", site: "site-2", want: "Lake House"},
		{name: "the current site", site: "Default", want: "Default"},
		{name: "unknown", site: "Nowhere", want: "Default", wantErr: true},
		{name: "empty", site: "", want: "Default", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := backend.New(newClient(), unifimocks.DefaultSite())

			site, useErr := current.UseSite(t.Context(), tc.site)
			if (useErr != nil) != tc.wantErr {
				t.Fatalf("UseSite(%q) error = %v, wantErr %v", tc.site, useErr, tc.wantErr)
			}

			if useErr != nil && len(useErr.Advice()) == 0 {
				t.Errorf("the error carries no advice: %v", useErr)
			}

			if useErr == nil && site.Name != tc.want {
				t.Errorf("UseSite(%q) = %q, want %q", tc.site, site.Name, tc.want)
			}

			if current.Site().Name != tc.want {
				t.Errorf("Site() after UseSite(%q) = %q, want %q", tc.site, current.Site().Name, tc.want)
			}
		})
	}
}

func TestSitesFailure(t *testing.T) {
	client := newClient()
	client.Err = humane.New("The controller is unreachable.", "Check the cable.")

	current := backend.New(client, unifimocks.DefaultSite())

	if _, listErr := current.Sites(t.Context()); listErr == nil || len(listErr.Advice()) == 0 {
		t.Errorf("Sites() error = %v, want a humane error with advice", listErr)
	}

	if _, useErr := current.UseSite(t.Context(), "Lake House"); useErr == nil {
		t.Errorf("UseSite succeeded although the sites could not be listed")
	}
}

func TestShellOnTheBackend(t *testing.T) {
	current := backend.New(newClient(), unifimocks.DefaultSite(), backend.WithContextName("home"))
	engine := shell.New(current, shell.WithRenderer(plain.Renderer{}))

	if prompt := engine.Prompt().String(); prompt != "home/Default> " {
		t.Errorf("prompt = %q", prompt)
	}

	if result := engine.Execute(t.Context(), "site lake"); result.Err != nil {
		t.Fatalf("site lake: %v", result.Err)
	}

	if prompt := engine.Prompt().String(); prompt != "home/Lake House> " {
		t.Errorf("prompt after the switch = %q", prompt)
	}
}
