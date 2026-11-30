package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// collectionPath is where a kind's objects live for a site.
func collectionPath(site api.Site, descriptor resource.Descriptor) string {
	switch descriptor.Family {
	case resource.FamilyLegacy:
		return legacyPath(site) + "/" + descriptor.Path
	case resource.FamilyV2:
		return v2Path(site) + "/" + descriptor.Path
	default:
		return sitePath(site) + "/" + descriptor.Path
	}
}

// ListResources implements unifi.Client.
func (client *Client) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	items, err := client.listObjects(ctx, site, descriptor)
	if err != nil {
		return nil, humane.Wrap(err, fmt.Sprintf("The %s of site %q cannot be listed.", descriptor.HumanPlural(), site.Name),
			internalAdvice(descriptor),
			"Check that the API key belongs to an administrator of the site.")
	}

	manifests := make([]api.Manifest, 0, len(items))

	for _, raw := range items {
		object, decodeErr := decodeObject(raw)
		if decodeErr != nil {
			return nil, decodeErr
		}

		if matchesFilter(object, descriptor.Filter) {
			manifests = append(manifests, toManifest(site, descriptor, object))
		}
	}

	return manifests, nil
}

// listObjects fetches a kind's raw objects from the API that serves it.
func (client *Client) listObjects(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]json.RawMessage, humane.Error) {
	path := collectionPath(site, descriptor)

	switch descriptor.Family {
	case resource.FamilyLegacy:
		return client.legacy(ctx, http.MethodGet, path, nil)
	case resource.FamilyV2:
		var items []json.RawMessage
		if err := client.transport.Do(ctx, http.MethodGet, path, nil, nil, &items); err != nil {
			return nil, err
		}

		return items, nil
	default:
		summaries, err := client.listAll(ctx, path)
		if err != nil {
			return nil, err
		}

		return client.details(ctx, detailRequest{path: path, idField: descriptor.IDField}, summaries), nil
	}
}

// detailWorkers bounds how many item requests run at once.
const detailWorkers = 8

// detailRequest says where the items of a collection live and which field
// identifies them.
type detailRequest struct {
	path    string
	idField string
}

// detailResults collects the full objects fetched by concurrent workers.
type detailResults struct {
	mutex sync.Mutex
	items []json.RawMessage
}

// summary returns the item at index as listed.
func (results *detailResults) summary(index int) json.RawMessage {
	results.mutex.Lock()
	defer results.mutex.Unlock()

	return results.items[index]
}

// store replaces the item at index.
func (results *detailResults) store(index int, item json.RawMessage) {
	results.mutex.Lock()
	defer results.mutex.Unlock()

	results.items[index] = item
}

// details replaces the items of an official list by their full objects. The
// official API lists summaries; only the item endpoint returns everything,
// and an export needs everything to be applied again faithfully. The order
// of the list is kept. An item whose details cannot be read stays a summary.
func (client *Client) details(ctx context.Context, request detailRequest, summaries []json.RawMessage) []json.RawMessage {
	results := &detailResults{items: slices.Clone(summaries)}
	indexes := make(chan int)

	var workers sync.WaitGroup

	for range min(detailWorkers, len(summaries)) {
		workers.Go(func() {
			for index := range indexes {
				if detail, found := client.detail(ctx, request, results.summary(index)); found {
					results.store(index, detail)
				}
			}
		})
	}

feed:
	for index := range summaries {
		select {
		case indexes <- index:
		case <-ctx.Done():
			break feed
		}
	}

	close(indexes)
	workers.Wait()

	return results.items
}

// detail fetches the full object behind one list item.
func (client *Client) detail(ctx context.Context, request detailRequest, summary json.RawMessage) (json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(summary, &fields) != nil {
		return nil, false
	}

	var id string
	if json.Unmarshal(fields[request.idField], &id) != nil || id == "" {
		return nil, false
	}

	var detail json.RawMessage
	if err := client.transport.Do(ctx, http.MethodGet, request.path+"/"+url.PathEscape(id), nil, nil, &detail); err != nil {
		client.logger.DebugContext(ctx, "item details unavailable, keeping the list summary", "path", request.path, "id", id, "error", err.Error())

		return nil, false
	}

	if json.Unmarshal(detail, &fields) != nil || len(detail) == 0 {
		return nil, false
	}

	return detail, true
}

// CreateResource implements unifi.Client.
func (client *Client) CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	if guardErr := guardWrite(descriptor, "created", !descriptor.Singleton); guardErr != nil {
		return api.Manifest{}, guardErr
	}

	body := requestBody(descriptor, manifest)

	stored, err := client.write(ctx, descriptor, http.MethodPost, collectionPath(site, descriptor), body)
	if err != nil {
		return api.Manifest{}, humane.Wrap(err, fmt.Sprintf("The %s %q cannot be created.", descriptor.Singular, manifest.Metadata.Name),
			fmt.Sprintf("Compare the manifest with an existing one from `unifi export %s`.", descriptor.Plural),
			"Check that the API key belongs to an administrator with write access.")
	}

	return toManifest(site, descriptor, stored), nil
}

// UpdateResource implements unifi.Client.
func (client *Client) UpdateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	if guardErr := guardWrite(descriptor, "updated", true); guardErr != nil {
		return api.Manifest{}, guardErr
	}

	id := manifest.Metadata.ID
	if id == "" {
		return api.Manifest{}, humane.New(fmt.Sprintf("The %s %q has no ID, so it cannot be updated.", descriptor.Singular, manifest.Metadata.Name),
			"Look the object up by name first; `unifi apply` does this for you.")
	}

	body := requestBody(descriptor, manifest)
	path := collectionPath(site, descriptor) + "/" + url.PathEscape(id)

	if descriptor.Family != resource.FamilyIntegration {
		body[descriptor.IDField] = id
	}

	if descriptor.Singleton {
		path = collectionPath(site, descriptor) + "/" + url.PathEscape(manifest.Metadata.Name) + "/" + url.PathEscape(id)
	}

	stored, err := client.write(ctx, descriptor, http.MethodPut, path, body)
	if err != nil {
		return api.Manifest{}, humane.Wrap(err, fmt.Sprintf("The %s %q cannot be updated.", descriptor.Singular, manifest.Metadata.Name),
			fmt.Sprintf("Compare the manifest with the current object from `unifi export %s`.", descriptor.Plural),
			"Check that the API key belongs to an administrator with write access.")
	}

	if stored[descriptor.IDField] == nil {
		stored[descriptor.IDField] = id
	}

	return toManifest(site, descriptor, stored), nil
}

// DeleteResource implements unifi.Client.
func (client *Client) DeleteResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error {
	if guardErr := guardWrite(descriptor, "deleted", !descriptor.Singleton); guardErr != nil {
		return guardErr
	}

	path := collectionPath(site, descriptor) + "/" + url.PathEscape(id)

	var err humane.Error
	if descriptor.Family == resource.FamilyLegacy {
		_, err = client.legacy(ctx, http.MethodDelete, path, nil)
	} else {
		err = client.transport.Do(ctx, http.MethodDelete, path, nil, nil, nil)
	}

	if err != nil {
		return humane.Wrap(err, fmt.Sprintf("The %s %q cannot be deleted.", descriptor.Singular, id),
			"Check that the object still exists and nothing else refers to it.",
			"Check that the API key belongs to an administrator with write access.")
	}

	return nil
}

// write sends an object and returns it as the controller stored it. When the
// controller answers without a body, the object as sent is returned.
func (client *Client) write(ctx context.Context, descriptor resource.Descriptor, method, path string, body document) (document, humane.Error) {
	var raw json.RawMessage

	if descriptor.Family == resource.FamilyLegacy {
		data, err := client.legacy(ctx, method, path, body)
		if err != nil {
			return nil, err
		}

		if len(data) > 0 {
			raw = data[0]
		}
	} else if err := client.transport.Do(ctx, method, path, nil, body, &raw); err != nil {
		return nil, err
	}

	if len(raw) == 0 {
		return maps.Clone(body), nil
	}

	return decodeObject(raw)
}

// capitalized returns text with its first letter in upper case, for the start
// of a sentence.
func capitalized(text string) string {
	if text == "" {
		return ""
	}

	return strings.ToUpper(text[:1]) + text[1:]
}

// guardWrite rejects writes the kind does not allow.
func guardWrite(descriptor resource.Descriptor, verb string, allowed bool) humane.Error {
	if descriptor.ReadOnly {
		return humane.New(fmt.Sprintf("%s is read-only and cannot be %s.", capitalized(resource.Indefinite(descriptor.Singular)), verb),
			"Change it in the controller's web interface instead.")
	}

	if !allowed {
		return humane.New(fmt.Sprintf("%s cannot be %s; it always exists and can only be updated.", capitalized(resource.Indefinite(descriptor.Singular)), verb),
			fmt.Sprintf("Export it with `unifi export %s`, change the values and apply it again.", descriptor.Plural))
	}

	return nil
}

// requestBody builds the object sent to the controller: the manifest's spec
// with the name and the kind's filter fields guaranteed to be present.
func requestBody(descriptor resource.Descriptor, manifest api.Manifest) document {
	body := maps.Clone(manifest.Spec)
	if body == nil {
		body = document{}
	}

	if _, present := body[descriptor.NameField]; !present && manifest.Metadata.Name != "" {
		body[descriptor.NameField] = manifest.Metadata.Name
	}

	for _, field := range slices.Sorted(maps.Keys(descriptor.Filter)) {
		if _, present := body[field]; !present {
			body[field] = descriptor.Filter[field]
		}
	}

	return body
}

// matchesFilter reports whether an object belongs to a kind that shares its
// collection with other kinds.
func matchesFilter(object document, filter map[string]string) bool {
	for field, want := range filter {
		if fieldText(object[field]) != want {
			return false
		}
	}

	return true
}

// toManifest wraps a controller object in the manifest envelope, without
// the fields the controller manages itself.
func toManifest(site api.Site, descriptor resource.Descriptor, object document) api.Manifest {
	spec := maps.Clone(object)
	delete(spec, descriptor.IDField)

	// Server-managed fields move from the spec to the status, so that they
	// stay visible (a voucher's code, an object's origin) without becoming
	// part of what apply compares and sends.
	var status map[string]any

	for _, field := range descriptor.ReadOnlyFields {
		value, present := spec[field]
		if !present {
			continue
		}

		delete(spec, field)

		if field != descriptor.IDField && value != nil {
			if status == nil {
				status = map[string]any{}
			}

			status[field] = value
		}
	}

	return api.Manifest{
		APIVersion: api.APIVersion,
		Kind:       descriptor.Kind,
		Metadata: api.Metadata{
			Name: fieldText(object[descriptor.NameField]),
			Site: site.Name,
			ID:   fieldText(object[descriptor.IDField]),
		},
		Spec:   spec,
		Status: status,
	}
}

// internalAdvice explains why a kind of the internal APIs may be missing.
func internalAdvice(descriptor resource.Descriptor) string {
	if descriptor.Internal() {
		return "This kind uses the controller's internal API, which a cloud connector or another UniFi Network version may not offer; connect to the controller directly."
	}

	return "Update the UniFi Network application; this kind needs a recent version of the official API."
}
