package unifi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// dashboard is the part of the v2 aggregated dashboard the client reads.
// Current controllers keep traffic history and application usage here; the
// legacy reports and DPI statistics they used to live in are empty.
type dashboard struct {
	WANActivity struct {
		TotalActivity struct {
			History []dashboardSample `json:"history"`
		} `json:"total_activity"`
		NetworkGroups []struct {
			Name    string     `json:"name"`
			ISPName stringList `json:"isp_name"`
		} `json:"network_groups"`
	} `json:"wan_activity"`
	Internet struct {
		SpeedTest struct {
			Latest struct {
				DownloadMbps number `json:"download_mbps"`
				UploadMbps   number `json:"upload_mbps"`
				LatencyMs    number `json:"latency_ms"`
				Group        string `json:"wan_networkgroup"`
			} `json:"latest"`
		} `json:"speed_test"`
		Monitors []struct {
			Group            string `json:"wan_networkgroup"`
			ServiceLatencies []struct {
				Latency number `json:"latency"`
			} `json:"service_latencies"`
		} `json:"monitors"`
	} `json:"internet"`
	TrafficIdentification struct {
		UsageByApp []struct {
			Name        string `json:"name"`
			Application number `json:"application"`
			Category    number `json:"category"`
			TotalBytes  number `json:"total_bytes"`
		} `json:"usage_by_app"`
	} `json:"traffic_identification"`
}

// dashboardSample is one sample of the WAN activity history.
type dashboardSample struct {
	Timestamp     number  `json:"timestamp"`
	RxRateBps     *number `json:"avg_rx_rate_bps"`
	TxRateBps     *number `json:"avg_tx_rate_bps"`
	LatencyMs     *number `json:"avg_latency_ms"`
	PacketLossPct *number `json:"avg_packet_loss_pct"`
	ClientCount   *number `json:"client_count"`
}

// stringList is a field that is a string on some controllers and a list of
// strings on others.
type stringList []string

// UnmarshalJSON implements json.Unmarshaler.
func (list *stringList) UnmarshalJSON(raw []byte) error {
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		*list = many

		return nil
	}

	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		*list = []string{one}
	}

	return nil
}

// dashboard fetches the aggregated dashboard of the last 24 hours. A
// controller whose clock disagrees with this machine has no history in that
// window; the request is then repeated for the controller's own default
// window. Failures are logged and yield an empty dashboard.
func (client *Client) dashboard(ctx context.Context, site api.Site) dashboard {
	now := client.clock()
	windowed := url.Values{
		"scale": {"5minutes"},
		"start": {strconv.FormatInt(now.Add(-statsWindow).UnixMilli(), 10)},
		"end":   {strconv.FormatInt(now.UnixMilli(), 10)},
	}

	var board dashboard

	for _, query := range []url.Values{windowed, {"scale": {"5minutes"}}} {
		board = dashboard{}

		path := v2Path(site) + "/aggregated-dashboard"
		if err := client.transport.Do(ctx, http.MethodGet, path, query, nil, &board); err != nil {
			client.logger.WarnContext(ctx, "aggregated dashboard unavailable, falling back to the legacy reports",
				"site", site.Name, "error", err.Error())

			return dashboard{}
		}

		if len(board.WANActivity.TotalActivity.History) > 0 {
			break
		}
	}

	return board
}

// series fills the traffic, latency and client count series from the WAN
// activity history.
func (board dashboard) series(stats api.SiteStats) api.SiteStats {
	for _, sample := range board.WANActivity.TotalActivity.History {
		at := time.UnixMilli(sample.Timestamp.int64()).UTC()

		if sample.RxRateBps != nil {
			stats.Download = append(stats.Download, api.Point{Time: at, Value: float64(*sample.RxRateBps)})
		}

		if sample.TxRateBps != nil {
			stats.Upload = append(stats.Upload, api.Point{Time: at, Value: float64(*sample.TxRateBps)})
		}

		if sample.LatencyMs != nil {
			stats.Latency = append(stats.Latency, api.Point{Time: at, Value: float64(*sample.LatencyMs)})
		}

		if sample.ClientCount != nil {
			stats.ClientCount = append(stats.ClientCount, api.Point{Time: at, Value: float64(*sample.ClientCount)})
		}
	}

	return stats
}

// topApplications ranks the identified applications by traffic.
func (board dashboard) topApplications() []api.Usage {
	usage := make([]api.Usage, 0, len(board.TrafficIdentification.UsageByApp))

	for _, entry := range board.TrafficIdentification.UsageByApp {
		usage = append(usage, api.Usage{
			Name:  applicationName(entry.Name, entry.Category.int(), entry.Application.int()),
			Bytes: entry.TotalBytes.int64(),
		})
	}

	return rankApplications(usage)
}

// completeWAN fills what only the dashboard knows about a connection: the
// provider of every network group, the monitors' latency, the last speed
// test and, for the active connection, the current packet loss.
func (board dashboard) completeWAN(converted api.WAN) api.WAN {
	for _, group := range board.WANActivity.NetworkGroups {
		if group.Name == converted.Name && converted.ISP == "" && len(group.ISPName) > 0 {
			converted.ISP = group.ISPName[0]
		}
	}

	for _, monitor := range board.Internet.Monitors {
		if monitor.Group != converted.Name || converted.LatencyMs != 0 || len(monitor.ServiceLatencies) == 0 {
			continue
		}

		sum := 0.0
		for _, service := range monitor.ServiceLatencies {
			sum += float64(service.Latency)
		}

		converted.LatencyMs = sum / float64(len(monitor.ServiceLatencies))
	}

	if latest := board.Internet.SpeedTest.Latest; latest.Group == converted.Name {
		converted.DownloadMbps = firstNonZero(converted.DownloadMbps, float64(latest.DownloadMbps))
		converted.UploadMbps = firstNonZero(converted.UploadMbps, float64(latest.UploadMbps))
		converted.LatencyMs = firstNonZero(converted.LatencyMs, float64(latest.LatencyMs))
	}

	history := board.WANActivity.TotalActivity.History
	if converted.Active && len(history) > 0 && history[len(history)-1].PacketLossPct != nil {
		converted.PacketLossPercent = float64(*history[len(history)-1].PacketLossPct)
	}

	return converted
}
