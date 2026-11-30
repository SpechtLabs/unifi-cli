package manifest

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// SiteManifests is the set of manifests that target one site.
type SiteManifests struct {
	// Site is the targeted site.
	Site api.Site

	// Manifests are the manifests for the site, in their given order.
	Manifests []api.Manifest
}

// GroupBySite sorts manifests by the site their metadata names. A manifest
// without a site goes to selected, the site of the current context. The
// groups come back in the controller's site order. A manifest naming a site
// the controller does not have fails.
func GroupBySite(manifests []api.Manifest, sites []api.Site, selected api.Site) ([]SiteManifests, humane.Error) {
	grouped := map[string][]api.Manifest{}

	for _, document := range manifests {
		site, siteErr := siteOf(document, sites, selected)
		if siteErr != nil {
			return nil, siteErr
		}

		grouped[site.ID] = append(grouped[site.ID], document)
	}

	groups := []SiteManifests{}

	for _, site := range withSelected(sites, selected) {
		if documents, targeted := grouped[site.ID]; targeted {
			groups = append(groups, SiteManifests{Site: site, Manifests: documents})
		}
	}

	return groups, nil
}

// siteOf resolves the site a manifest targets.
func siteOf(document api.Manifest, sites []api.Site, selected api.Site) (api.Site, humane.Error) {
	wanted := strings.TrimSpace(document.Metadata.Site)
	if wanted == "" {
		return selected, nil
	}

	index := slices.IndexFunc(sites, func(site api.Site) bool {
		return strings.EqualFold(site.Name, wanted) || strings.EqualFold(site.InternalReference, wanted) || site.ID == wanted
	})
	if index >= 0 {
		return sites[index], nil
	}

	names := make([]string, 0, len(sites))
	for _, site := range sites {
		names = append(names, site.Name)
	}

	return api.Site{}, humane.New(
		fmt.Sprintf("The %s %q targets the site %q, which the controller does not have.", document.Kind, document.Metadata.Name, wanted),
		fmt.Sprintf("Set metadata.site to one of: %s.", strings.Join(names, ", ")),
		"Remove metadata.site to apply the object to the site of the current context.",
		"List the sites with `unifi sites get`.")
}

// withSelected returns the sites with selected guaranteed to be among them.
func withSelected(sites []api.Site, selected api.Site) []api.Site {
	if slices.ContainsFunc(sites, func(site api.Site) bool { return site.ID == selected.ID }) {
		return sites
	}

	return append([]api.Site{selected}, sites...)
}
