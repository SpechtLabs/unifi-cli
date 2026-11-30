package mockcontroller

import (
	"net/http"
	"strconv"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

const (
	defaultPageLimit = 25
	maxPageLimit     = 200
)

// routeIntegration serves /integration/v1/...
func (application *application) routeIntegration(current *call, segments []string) {
	switch {
	case len(segments) == 1 && segments[0] == "info":
		writeJSON(current.writer, http.StatusOK, object{"applicationVersion": ApplicationVersion})
	case len(segments) == 1 && segments[0] == "sites":
		application.handleSites(current)
	case len(segments) >= 3 && segments[0] == "sites":
		site := application.state.siteByID(segments[1])
		if site == nil {
			application.fail(current, http.StatusNotFound, "Site "+strconv.Quote(segments[1])+" not found.")

			return
		}

		application.routeIntegrationSite(current, site, segments[2:])
	default:
		application.fail(current, http.StatusNotFound, "Not Found")
	}
}

func (application *application) routeIntegrationSite(current *call, site *site, segments []string) {
	switch segments[0] {
	case "devices":
		application.routeIntegrationDevices(current, site, segments[1:])
	case "clients":
		application.routeIntegrationClients(current, site, segments[1:])
	default:
		application.routeCollection(current, site, resource.FamilyIntegration, segments)
	}
}

func (application *application) handleSites(current *call) {
	items := make([]any, 0, len(application.state.sites))
	for _, site := range application.state.sites {
		items = append(items, object{"id": site.id, "internalReference": site.ref, "name": site.name})
	}

	application.writePage(current, items)
}

func (application *application) routeIntegrationDevices(current *call, site *site, segments []string) {
	if len(segments) == 0 {
		items := make([]any, 0, len(site.devices))
		for _, device := range site.devices {
			items = append(items, integrationDevice(device))
		}

		application.writePage(current, items)

		return
	}

	device := site.deviceByID(segments[0])
	if device == nil {
		application.fail(current, http.StatusNotFound, "Device "+strconv.Quote(segments[0])+" not found.")

		return
	}

	rest := segments[1:]

	switch {
	case len(rest) == 0:
		writeJSON(current.writer, http.StatusOK, application.integrationDeviceDetails(site, device))
	case hasPrefix(rest, "statistics", "latest"):
		writeJSON(current.writer, http.StatusOK, application.integrationStatistics(device))
	case len(rest) == 1 && rest[0] == "actions":
		application.handleIntegrationDeviceAction(current, site, device)
	case len(rest) == 4 && hasPrefix(rest, "interfaces", "ports") && rest[3] == "actions":
		application.handleIntegrationPortAction(current, site, device, rest[2])
	default:
		application.fail(current, http.StatusNotFound, "Not Found")
	}
}

func (application *application) handleIntegrationDeviceAction(current *call, site *site, device *device) {
	if current.request.Method != http.MethodPost {
		application.fail(current, http.StatusMethodNotAllowed, "Use POST for actions.")

		return
	}

	if !application.requireWrite(current) {
		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	if text(body["action"]) != "RESTART" {
		application.fail(current, http.StatusBadRequest, "Unknown device action "+strconv.Quote(text(body["action"]))+".")

		return
	}

	application.restartDevice(current, site, device)
	writeJSON(current.writer, http.StatusOK, object{})
}

func (application *application) handleIntegrationPortAction(current *call, site *site, device *device, rawIdx string) {
	if current.request.Method != http.MethodPost {
		application.fail(current, http.StatusMethodNotAllowed, "Use POST for actions.")

		return
	}

	if !application.requireWrite(current) {
		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	idx, _ := strconv.Atoi(rawIdx)

	target := device.port(idx)
	if target == nil {
		application.fail(current, http.StatusNotFound, "Port "+rawIdx+" not found.")

		return
	}

	if text(body["action"]) != "POWER_CYCLE" || !target.poe {
		application.fail(current, http.StatusBadRequest, "Port "+rawIdx+" cannot perform action "+strconv.Quote(text(body["action"]))+".")

		return
	}

	application.cyclePort(current, site, device, site.effective(device, target))
	writeJSON(current.writer, http.StatusOK, object{})
}

func (application *application) routeIntegrationClients(current *call, site *site, segments []string) {
	if len(segments) == 0 {
		items := []any{}

		for _, client := range site.clients {
			if client.active() {
				items = append(items, application.integrationClient(site, client))
			}
		}

		application.writePage(current, items)

		return
	}

	client := site.clientByID(segments[0])
	if client == nil || !client.active() || len(segments) > 1 {
		application.fail(current, http.StatusNotFound, "Client "+strconv.Quote(segments[0])+" not found.")

		return
	}

	writeJSON(current.writer, http.StatusOK, application.integrationClient(site, client))
}

// writePage writes one page of the official API's list envelope.
func (application *application) writePage(current *call, items []any) {
	query := current.request.URL.Query()

	offset, _ := strconv.Atoi(query.Get("offset"))
	offset = min(max(offset, 0), len(items))

	limit, limitErr := strconv.Atoi(query.Get("limit"))
	if limitErr != nil || limit <= 0 {
		limit = defaultPageLimit
	}

	limit = min(limit, maxPageLimit)
	page := items[offset:min(offset+limit, len(items))]

	writeJSON(current.writer, http.StatusOK, object{
		"offset":     offset,
		"limit":      limit,
		"count":      len(page),
		"totalCount": len(items),
		"data":       page,
	})
}
