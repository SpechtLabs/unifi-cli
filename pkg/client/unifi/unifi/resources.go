package unifi

import (
	"bytes"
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
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// collectionPath is where a kind's objects live for a site.
func collectionPath(site api.Site, descriptor resource.Descriptor) string {
	return familyPath(site, descriptor.Family) + "/" + descriptor.Path
}

// readPath is where a kind's objects are listed for a site.
func readPath(site api.Site, descriptor resource.Descriptor) string {
	return familyPath(site, descriptor.Family) + "/" + descriptor.ReadPath()
}

// familyPath is the prefix of a site's collections in an API.
func familyPath(site api.Site, family resource.Family) string {
	switch family {
	case resource.FamilyLegacy:
		return legacyPath(site)
	case resource.FamilyV2:
		return v2Path(site)
	default:
		return sitePath(site)
	}
}

// ListResources implements unifi.Client.
func (client *Client) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	return client.listManifests(ctx, site, descriptor, true)
}

// ListResourceSummaries implements unifi.Client.
func (client *Client) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	return client.listManifests(ctx, site, descriptor, false)
}

// GetResource implements unifi.Client. Kinds of the official API have an
// item endpoint; for the internal APIs the object is picked out of the
// kind's list, which the response cache shares with other calls.
func (client *Client) GetResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (api.Manifest, humane.Error) {
	object, err := client.getObject(ctx, site, descriptor, id)
	if err != nil {
		return api.Manifest{}, humane.Wrap(err, fmt.Sprintf("The %s with the ID %q cannot be read.", descriptor.Singular, id),
			fmt.Sprintf("Run `unifi %s get` to check that the object still exists.", descriptor.Plural),
			internalAdvice(descriptor))
	}

	return toManifest(site, descriptor, object), nil
}

// getObject fetches one object by its identifier.
func (client *Client) getObject(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (document, humane.Error) {
	path := collectionPath(site, descriptor)

	if descriptor.Family == resource.FamilyIntegration {
		var raw json.RawMessage
		if err := client.transport.Do(ctx, http.MethodGet, path+"/"+url.PathEscape(id), nil, nil, &raw); err != nil {
			return nil, err
		}

		return decodeObject(raw)
	}

	items, err := client.listObjects(ctx, site, descriptor, false)
	if err != nil {
		return nil, err
	}

	for _, raw := range items {
		object, decodeErr := decodeObject(raw)
		if decodeErr != nil {
			return nil, decodeErr
		}

		if fieldText(object[descriptor.IDField]) == id && matchesFilter(object, descriptor.Filter) {
			return object, nil
		}
	}

	// The same failure as a missing item of the official API, so callers
	// can tell "not found" apart with transport.IsNotFound for every kind.
	missing := &transport.StatusError{StatusCode: http.StatusNotFound, Method: http.MethodGet, Path: path + "/" + id}

	return nil, humane.Wrap(missing, fmt.Sprintf("The controller has no %s with the ID %q.", descriptor.Singular, id),
		"List the objects again; it may have been deleted or its identifier changed.")
}

// listManifests lists a kind. With full set, the summaries the official API
// lists are replaced by the complete objects.
func (client *Client) listManifests(ctx context.Context, site api.Site, descriptor resource.Descriptor, full bool) ([]api.Manifest, humane.Error) {
	items, err := client.listObjects(ctx, site, descriptor, full)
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
func (client *Client) listObjects(ctx context.Context, site api.Site, descriptor resource.Descriptor, full bool) ([]json.RawMessage, humane.Error) {
	path := readPath(site, descriptor)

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
		if err != nil || !full {
			return summaries, err
		}

		return client.details(ctx, detailRequest{path: path, idField: descriptor.IDField, kind: descriptor.Kind}, summaries)
	}
}

// detailWorkers bounds how many item requests run at once.
const detailWorkers = 8

// detailRequest says where the items of a collection live and which field
// identifies them.
type detailRequest struct {
	path    string
	idField string
	kind    api.Kind
}

// detailResults collects the full objects fetched by concurrent workers.
type detailResults struct {
	// ids names the items by position; it is set once and only read.
	ids []string

	mutex  sync.Mutex
	items  []json.RawMessage
	failed []string
}

// store replaces the item at index.
func (results *detailResults) store(index int, item json.RawMessage) {
	results.mutex.Lock()
	defer results.mutex.Unlock()

	results.items[index] = item
}

// fail remembers an item whose full object could not be read.
func (results *detailResults) fail(id string) {
	results.mutex.Lock()
	defer results.mutex.Unlock()

	results.failed = append(results.failed, id)
}

// details replaces the items of an official list by their full objects. The
// official API lists summaries; only the item endpoint returns everything,
// and everything is needed to change an object or apply it again. The order
// of the list is kept.
//
// The result is all or nothing: a summary that slipped through would look
// like a complete object, and a write built from it would drop the fields
// the summary lacks. When one item cannot be read, the call fails with a
// PartialResultError.
func (client *Client) details(ctx context.Context, request detailRequest, summaries []json.RawMessage) ([]json.RawMessage, humane.Error) {
	results := &detailResults{items: make([]json.RawMessage, len(summaries)), ids: itemIDs(summaries, request.idField)}
	indexes := make(chan int)

	var workers sync.WaitGroup

	for range min(detailWorkers, len(summaries)) {
		workers.Go(func() {
			for index := range indexes {
				if detail, found := client.detail(ctx, request, results.ids[index]); found {
					results.store(index, detail)
				} else {
					results.fail(results.ids[index])
				}
			}
		})
	}

	fed := 0

feed:
	for index := range summaries {
		select {
		case indexes <- index:
			fed++
		case <-ctx.Done():
			break feed
		}
	}

	close(indexes)
	workers.Wait()

	failed := slices.Concat(results.failed, results.ids[fed:])
	if len(failed) == 0 {
		return results.items, nil
	}

	slices.Sort(failed)

	partial := &PartialResultError{Kind: request.kind, FailedIDs: failed, Total: len(summaries)}

	return nil, humane.Wrap(partial, fmt.Sprintf("Only %d of %d objects could be read completely.", len(summaries)-len(failed), len(summaries)),
		"Run the command again; a single request may have failed or been rate limited.",
		"Set `UNIFI_LOG_LEVEL=debug` (or `unifi config set log.level debug`), rerun, and check the log for the failed requests.")
}

// itemIDs reads the identifier of every list item; an item without one gets
// its position, so that it can still be named in an error.
func itemIDs(summaries []json.RawMessage, idField string) []string {
	ids := make([]string, len(summaries))

	for index, summary := range summaries {
		var fields map[string]json.RawMessage

		var id string
		if json.Unmarshal(summary, &fields) == nil && json.Unmarshal(fields[idField], &id) == nil && id != "" {
			ids[index] = id

			continue
		}

		ids[index] = fmt.Sprintf("#%d", index)
	}

	return ids
}

// detail fetches the full object with the given identifier.
func (client *Client) detail(ctx context.Context, request detailRequest, id string) (json.RawMessage, bool) {
	var detail json.RawMessage
	if err := client.transport.Do(ctx, http.MethodGet, request.path+"/"+url.PathEscape(id), nil, nil, &detail); err != nil {
		client.logger.WarnContext(ctx, "item details unavailable", "path", request.path, "id", id, "error", err.Error())

		return nil, false
	}

	return detail, bytes.HasPrefix(bytes.TrimSpace(detail), []byte("{"))
}

// CreateResource implements unifi.Client.
func (client *Client) CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	if guardErr := guardWrite(descriptor, "created", !descriptor.Fixed()); guardErr != nil {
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

	if len(descriptor.Configurable) > 0 {
		return client.updateConfigurable(ctx, site, descriptor, manifest)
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
	if guardErr := guardWrite(descriptor, "deleted", !descriptor.Fixed()); guardErr != nil {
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
		return humane.Wrap(err, fmt.Sprintf("The %s with the ID %q cannot be deleted.", descriptor.Singular, id),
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
	spec := configuration(descriptor, object)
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
