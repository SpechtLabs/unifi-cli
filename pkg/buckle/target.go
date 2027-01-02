package buckle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
)

// defaultSite is the internal reference of the only site of a single-site
// controller.
const defaultSite = "default"

// targetSpec is the `spec` of a target.
type targetSpec struct {
	// URL is the controller's address.
	URL string `json:"url"`

	// APIKey authenticates the calls: a Buckle secret, as
	// "{{ secrets.UNIFI_API_KEY }}".
	APIKey string `json:"api_key"`

	// Site is the name or internal reference of the site. Empty means
	// "default".
	Site string `json:"site,omitempty"`

	// InsecureSkipTLSVerify disables certificate verification.
	InsecureSkipTLSVerify bool `json:"insecure_skip_tls_verify,omitempty"`

	// CAFile is a PEM file with the controller's certificate authority, on
	// the machine the plugin runs on.
	CAFile string `json:"ca_file,omitempty"`
}

// session is the client of one target, and the spec it was built for.
type session struct {
	fingerprint string
	client      unifi.Client
}

// connection is a target's client and site.
type connection struct {
	client unifi.Client
	site   api.Site
}

// connect returns the client of a target, built once for as long as its spec
// stays the same, and finds its site.
func (driver *Driver) connect(ctx context.Context, target *sdk.Target) (connection, humane.Error) {
	var spec targetSpec
	if decodeErr := decodeSpec(target.Spec, &spec, "the target "+target.Name); decodeErr != nil {
		return connection{}, decodeErr
	}

	if spec.URL == "" || spec.APIKey == "" {
		return connection{}, humane.New(
			fmt.Sprintf("The target %s has no `url` or no `api_key` in its spec.", target.Name),
			"Set both, the key from a Buckle secret: `api_key: \"{{ secrets.UNIFI_API_KEY }}\"`.")
	}

	client, clientErr := driver.client(target.Name, spec)
	if clientErr != nil {
		return connection{}, humane.Wrap(clientErr, fmt.Sprintf("No client could be made for the target %s.", target.Name),
			"Check the target's `url`, `ca_file` and `insecure_skip_tls_verify`.")
	}

	site, siteErr := findSite(ctx, client, spec.Site)
	if siteErr != nil {
		return connection{}, humane.Wrap(siteErr, fmt.Sprintf("The target %s has no site to manage.", target.Name),
			"Check the target's `site`.")
	}

	return connection{client: client, site: site}, nil
}

// client returns the target's client, and builds one when the target has
// none yet or its spec changed: a controller limits how often one may sign
// in, so the client is kept.
func (driver *Driver) client(target string, spec targetSpec) (unifi.Client, humane.Error) {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%t\x00%s", spec.URL, spec.APIKey, spec.InsecureSkipTLSVerify, spec.CAFile))
	fingerprint := hex.EncodeToString(sum[:])

	driver.mu.Lock()
	defer driver.mu.Unlock()

	if kept, known := driver.sessions[target]; known && kept.fingerprint == fingerprint {
		return kept.client, nil
	}

	client, connectErr := driver.options.connect(Connection{
		Address:               spec.URL,
		APIKey:                spec.APIKey,
		InsecureSkipTLSVerify: spec.InsecureSkipTLSVerify,
		CAFile:                spec.CAFile,
	})
	if connectErr != nil {
		return nil, connectErr
	}

	driver.sessions[target] = &session{fingerprint: fingerprint, client: client}
	driver.options.logger.Info("connected a target", "target", target)

	return client, nil
}

// findSite returns the site of a target by its name or internal reference.
func findSite(ctx context.Context, client unifi.Client, wanted string) (api.Site, humane.Error) {
	if wanted == "" {
		wanted = defaultSite
	}

	sites, sitesErr := client.Sites(ctx)
	if sitesErr != nil {
		return api.Site{}, controllerFailure(sitesErr)
	}

	names := make([]string, 0, len(sites))

	for _, site := range sites {
		if strings.EqualFold(site.Name, wanted) || strings.EqualFold(site.InternalReference, wanted) {
			return site, nil
		}

		names = append(names, fmt.Sprintf("%q", site.Name))
	}

	return api.Site{}, humane.New(
		fmt.Sprintf("The controller has no site %q.", wanted),
		fmt.Sprintf("Set the target's `site` to one of %s.", strings.Join(names, ", ")))
}
