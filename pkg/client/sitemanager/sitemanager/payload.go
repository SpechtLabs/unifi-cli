package sitemanager

import (
	"strconv"
	"strings"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

// stateConnected is the reported state of a console that is online.
const stateConnected = "connected"

// kilo converts the API's kilobit rates to bits per second.
const kilo = 1000

// hostsResponse is one page of GET /v1/hosts.
type hostsResponse struct {
	Data      []host `json:"data"`
	NextToken string `json:"nextToken"`
}

// host is one console as the API reports it. Only the fields unifi-cli maps
// are declared; reportedState is null for consoles that never connected.
type host struct {
	ID                        string        `json:"id"`
	IPAddress                 string        `json:"ipAddress"`
	Owner                     bool          `json:"owner"`
	LastConnectionStateChange string        `json:"lastConnectionStateChange"`
	ReportedState             reportedState `json:"reportedState"`
}

// reportedState is the state a console last pushed to the cloud.
type reportedState struct {
	Hostname string   `json:"hostname"`
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	State    string   `json:"state"`
	Hardware hardware `json:"hardware"`
}

// hardware describes the model of a console.
type hardware struct {
	Name      string `json:"name"`
	Shortname string `json:"shortname"`
}

// console maps the API's host to the CLI's console.
func (entry host) console() api.Console {
	return api.Console{
		ID:        entry.ID,
		Name:      firstNonEmpty(entry.ReportedState.Name, entry.ReportedState.Hostname, entry.ID),
		Model:     firstNonEmpty(entry.ReportedState.Hardware.Name, entry.ReportedState.Hardware.Shortname),
		Version:   entry.ReportedState.Version,
		IPAddress: entry.IPAddress,
		Online:    strings.EqualFold(entry.ReportedState.State, stateConnected),
		Owner:     entry.Owner,
		LastSeen:  parseTime(entry.LastConnectionStateChange),
	}
}

// ispMetricsResponse is the body of GET /ea/isp-metrics/5m.
type ispMetricsResponse struct {
	Data []ispMetricsEntry `json:"data"`
}

// ispMetricsEntry is the metric history of one site of one console.
type ispMetricsEntry struct {
	HostID  string      `json:"hostId"`
	SiteID  string      `json:"siteId"`
	Periods []ispPeriod `json:"periods"`
}

// ispPeriod is one sample of the history.
type ispPeriod struct {
	MetricTime string        `json:"metricTime"`
	Data       ispPeriodData `json:"data"`
}

// ispPeriodData wraps the WAN figures of a sample.
type ispPeriodData struct {
	WAN ispWAN `json:"wan"`
}

// ispWAN holds the WAN figures of a sample. Rates are in kilobits per
// second, latency in milliseconds, packet loss and uptime in percent.
type ispWAN struct {
	AvgLatency   float64 `json:"avgLatency"`
	DownloadKbps float64 `json:"download_kbps"`
	UploadKbps   float64 `json:"upload_kbps"`
	PacketLoss   float64 `json:"packetLoss"`
	Uptime       float64 `json:"uptime"`
}

// metrics maps the API's history to the CLI's time series. Samples whose
// timestamp cannot be parsed are skipped.
func (entry ispMetricsEntry) metrics() sitemanager.ISPMetrics {
	metrics := sitemanager.ISPMetrics{
		ConsoleID:  entry.HostID,
		SiteID:     entry.SiteID,
		Latency:    make([]api.Point, 0, len(entry.Periods)),
		Download:   make([]api.Point, 0, len(entry.Periods)),
		Upload:     make([]api.Point, 0, len(entry.Periods)),
		PacketLoss: make([]api.Point, 0, len(entry.Periods)),
		Uptime:     make([]api.Point, 0, len(entry.Periods)),
	}

	for _, period := range entry.Periods {
		sampledAt := parseTime(period.MetricTime)
		if sampledAt.IsZero() {
			continue
		}

		wan := period.Data.WAN
		metrics.Latency = append(metrics.Latency, api.Point{Time: sampledAt, Value: wan.AvgLatency})
		metrics.Download = append(metrics.Download, api.Point{Time: sampledAt, Value: wan.DownloadKbps * kilo})
		metrics.Upload = append(metrics.Upload, api.Point{Time: sampledAt, Value: wan.UploadKbps * kilo})
		metrics.PacketLoss = append(metrics.PacketLoss, api.Point{Time: sampledAt, Value: wan.PacketLoss})
		metrics.Uptime = append(metrics.Uptime, api.Point{Time: sampledAt, Value: wan.Uptime})
	}

	return metrics
}

// parseTime reads an RFC 3339 timestamp and returns the zero time for
// anything else, because the API omits timestamps it does not know.
func parseTime(value string) time.Time {
	parsed, parseErr := time.Parse(time.RFC3339Nano, value)
	if parseErr != nil {
		return time.Time{}
	}

	return parsed.UTC()
}

// firstNonEmpty returns the first value that is not blank.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}

// itoa formats an integer for a query parameter.
func itoa(value int) string {
	return strconv.Itoa(value)
}
