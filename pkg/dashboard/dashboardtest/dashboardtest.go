// Package dashboardtest provides the deterministic snapshot the dashboard
// and topology goldens are rendered from. It is loaded the way the real
// application loads it: through the HTTP client, from the mock controller's
// home-lab data set at its fixed demo time.
package dashboardtest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	sitemanagerclient "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanager"
	unificlient "github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/loader"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

// ContextName is the context name the fixture snapshots carry.
const ContextName = "home"

// cloudPrefix is where the mock cloud is mounted on the test server.
const cloudPrefix = "/cloud"

// Local returns the snapshot of the demo site as a local account sees it:
// without ISP metrics.
func Local(t testing.TB) dashboard.Snapshot {
	t.Helper()

	return load(t, false)
}

// Cloud returns the snapshot of the demo site as a cloud account sees it:
// with the Site Manager's ISP metrics.
func Cloud(t testing.TB) dashboard.Snapshot {
	t.Helper()

	return load(t, true)
}

// load starts a mock controller and loads the demo site's snapshot from it.
func load(t testing.TB, withCloud bool) dashboard.Snapshot {
	t.Helper()

	controller := mockcontroller.New(mockcontroller.WithDeterministic())
	cloudServer := cloud.New(controller, cloud.WithClock(mockcontroller.DemoTime))

	mux := http.NewServeMux()
	mux.Handle(cloudPrefix+"/", http.StripPrefix(cloudPrefix, cloudServer))
	mux.Handle("/", controller)

	server := httptest.NewServer(mux)
	defer server.Close()

	client := unificlient.New(server.URL+"/proxy/network",
		unificlient.WithAPIKey(mockcontroller.DefaultAPIKey),
		unificlient.WithClock(mockcontroller.DemoTime),
	)

	sites, sitesErr := client.Sites(t.Context())
	if sitesErr != nil {
		t.Fatalf("listing the mock controller's sites: %v", sitesErr)
	}

	site := api.Site{}

	for _, candidate := range sites {
		if candidate.Name == mockcontroller.DefaultSiteName {
			site = candidate
		}
	}

	options := []loader.Option{
		loader.WithClock(mockcontroller.DemoTime),
		loader.WithContextName(ContextName),
	}

	if withCloud {
		options = append(options,
			loader.WithSiteManager(sitemanagerclient.New(cloud.DefaultAPIKey, sitemanagerclient.WithBaseURL(server.URL+cloudPrefix))),
			loader.WithConsoleID(cloud.ConsoleHomeID),
		)
	}

	snapshot, loadErr := loader.New(client, options...).Load(t.Context(), site)
	if loadErr != nil {
		t.Fatalf("loading the demo snapshot: %v", loadErr)
	}

	if len(snapshot.Errors) > 0 {
		t.Fatalf("the demo snapshot is incomplete: %v", snapshot.Errors)
	}

	return snapshot
}
