package cloud

import (
	"math"
	"net/http"
	"strconv"
	"time"
)

const (
	// defaultPageSize is the page size of the hosts listing.
	defaultPageSize = 100

	// sampleInterval is the distance between two ISP metric samples.
	sampleInterval = 5 * time.Minute

	// sampleCount is the number of samples in 24 hours.
	sampleCount = 24 * 60 / 5
)

// console is one demo console.
type console struct {
	id        string
	name      string
	hostname  string
	model     string
	shortname string
	ipAddress string
	owner     bool

	// downloadKbps and uploadKbps are the line rates the metrics hover at.
	downloadKbps float64
	uploadKbps   float64
}

// consoles returns the demo consoles in listing order.
func consoles() []console {
	return []console{
		{
			id: ConsoleHomeID, name: "Dream Machine Pro Max", hostname: "dream-machine-pro-max",
			model: "UDM Pro Max", shortname: "UDMPROMAX", ipAddress: "203.0.113.10", owner: true,
			downloadKbps: 940_000, uploadKbps: 480_000,
		},
		{
			id: ConsoleLakeID, name: "Lake House Gateway", hostname: "lake-house-gateway",
			model: "Cloud Gateway Ultra", shortname: "UCGULTRA", ipAddress: "198.51.100.24", owner: false,
			downloadKbps: 250_000, uploadKbps: 40_000,
		},
	}
}

// knownConsole reports whether id names a demo console.
func knownConsole(id string) bool {
	for _, entry := range consoles() {
		if entry.id == id {
			return true
		}
	}

	return false
}

// handleHosts serves GET /v1/hosts with pageSize/nextToken pagination. The
// token is the index of the first host of the next page.
func (server *Server) handleHosts(writer http.ResponseWriter, request *http.Request) {
	all := consoles()
	query := request.URL.Query()

	pageSize := positiveInt(query.Get("pageSize"), defaultPageSize)
	start := positiveInt(query.Get("nextToken"), 0)

	start = min(start, len(all))

	end := min(start+pageSize, len(all))

	data := make([]map[string]any, 0, end-start)
	for _, entry := range all[start:end] {
		data = append(data, server.host(entry))
	}

	body := map[string]any{"data": data, "httpStatusCode": http.StatusOK, "traceId": "demo-trace"}
	if end < len(all) {
		body["nextToken"] = strconv.Itoa(end)
	}

	writeJSON(writer, http.StatusOK, body)
}

// host renders a console the way the Site Manager API reports a host.
func (server *Server) host(entry console) map[string]any {
	now := server.clock().UTC().Truncate(time.Hour)

	return map[string]any{
		"id":                        entry.id,
		"hardwareId":                "hw-" + entry.id,
		"type":                      "console",
		"ipAddress":                 entry.ipAddress,
		"owner":                     entry.owner,
		"isBlocked":                 false,
		"registrationTime":          now.Add(-90 * 24 * time.Hour).Format(time.RFC3339),
		"lastConnectionStateChange": now.Add(-72 * time.Hour).Format(time.RFC3339),
		"latestBackupTime":          now.Add(-6 * time.Hour).Format(time.RFC3339),
		"reportedState": map[string]any{
			"hostname": entry.hostname,
			"name":     entry.name,
			"version":  "4.3.6",
			"state":    "connected",
			"hardware": map[string]any{"name": entry.model, "shortname": entry.shortname},
		},
		"userData": map[string]any{},
	}
}

// handleISPMetrics serves GET /ea/isp-metrics/5m: 24 hours of samples per
// console, ending at the clock's current 5-minute boundary.
func (server *Server) handleISPMetrics(writer http.ResponseWriter, _ *http.Request) {
	end := server.clock().UTC().Truncate(sampleInterval)
	data := make([]map[string]any, 0, len(consoles()))

	for _, entry := range consoles() {
		data = append(data, map[string]any{
			"metricType": "5m",
			"hostId":     entry.id,
			"siteId":     DemoSiteID,
			"periods":    periods(entry, end),
		})
	}

	writeJSON(writer, http.StatusOK, map[string]any{"data": data, "httpStatusCode": http.StatusOK, "traceId": "demo-trace"})
}

// periods renders the samples of one console, oldest first. The values
// depend only on the sample's position in the day, so they are stable for
// a given clock.
func periods(entry console, end time.Time) []map[string]any {
	samples := make([]map[string]any, 0, sampleCount)

	for index := sampleCount - 1; index >= 0; index-- {
		sampledAt := end.Add(-time.Duration(index) * sampleInterval)
		slot := float64(sampledAt.Hour()*60+sampledAt.Minute()) / float64(sampleInterval/time.Minute)
		wave := math.Sin(slot / sampleCount * 2 * math.Pi)

		samples = append(samples, map[string]any{
			"metricTime": sampledAt.Format(time.RFC3339),
			"version":    "4.3.6",
			"data": map[string]any{
				"wan": map[string]any{
					"avgLatency":    math.Round(9 + 3*wave),
					"maxLatency":    math.Round(18 + 6*wave),
					"download_kbps": math.Round(entry.downloadKbps * (0.9 + 0.1*wave)),
					"upload_kbps":   math.Round(entry.uploadKbps * (0.9 + 0.1*wave)),
					"packetLoss":    0,
					"uptime":        100,
					"downtime":      0,
					"ispName":       "Demo Fiber",
					"ispAsn":        "64496",
				},
			},
		})
	}

	return samples
}

// handleConnector forwards a connector request to the network handler,
// rewriting /v1/connector/consoles/{id}/proxy/network/... to
// /proxy/network/....
func (server *Server) handleConnector(writer http.ResponseWriter, request *http.Request) {
	if !knownConsole(request.PathValue("id")) {
		writeError(writer, http.StatusNotFound, "not_found", "The console does not exist or is not reachable by this account.")

		return
	}

	forwarded := request.Clone(request.Context())
	forwarded.URL.Path = "/proxy/network"
	forwarded.URL.RawPath = ""

	if rest := request.PathValue("rest"); rest != "" {
		forwarded.URL.Path += "/" + rest
	}

	forwarded.RequestURI = forwarded.URL.RequestURI()

	server.network.ServeHTTP(writer, forwarded)
}

// positiveInt parses a non-negative integer query value, with a fallback.
func positiveInt(value string, fallback int) int {
	parsed, parseErr := strconv.Atoi(value)
	if parseErr != nil || parsed < 0 {
		return fallback
	}

	return parsed
}
