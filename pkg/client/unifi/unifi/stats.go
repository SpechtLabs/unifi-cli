package unifi

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

const (
	statsWindow    = 24 * time.Hour
	sampleSeconds  = 300
	topApplication = 10
)

// legacyHealth is one subsystem of the internal stat/health endpoint. The
// internet connection is split over two of them: "wan" knows the provider,
// the address and the availability, "www" the latency and the last speed
// test.
type legacyHealth struct {
	Subsystem       string                 `json:"subsystem"`
	Status          string                 `json:"status"`
	NumAdopted      number                 `json:"num_adopted"`
	NumDisconnected number                 `json:"num_disconnected"`
	NumUser         number                 `json:"num_user"`
	NumGuest        number                 `json:"num_guest"`
	NumIoT          number                 `json:"num_iot"`
	NumSta          number                 `json:"num_sta"`
	RemoteUsers     number                 `json:"remote_user_num_active"`
	WANIP           string                 `json:"wan_ip"`
	ISPName         string                 `json:"isp_name"`
	Latency         number                 `json:"latency"`
	DownMbps        number                 `json:"xput_down"`
	UpMbps          number                 `json:"xput_up"`
	SpeedtestPing   number                 `json:"speedtest_ping"`
	TxRate          number                 `json:"tx_bytes-r"`
	RxRate          number                 `json:"rx_bytes-r"`
	UptimeStats     map[string]uptimeStats `json:"uptime_stats"`
}

// uptimeStats is the availability of one WAN network group.
type uptimeStats struct {
	Availability     number `json:"availability"`
	AlertingMonitors []struct {
		Availability *number `json:"availability"`
	} `json:"alerting_monitors"`
}

// availability averages the monitors' availability and falls back to the
// group's own figure when no monitor reports one.
func (stats uptimeStats) availability() float64 {
	sum, count := 0.0, 0

	for _, monitor := range stats.AlertingMonitors {
		if monitor.Availability != nil {
			sum += float64(*monitor.Availability)
			count++
		}
	}

	if count == 0 {
		return float64(stats.Availability)
	}

	return sum / float64(count)
}

// reportSample is one sample of an internal statistics report.
type reportSample struct {
	Time    number  `json:"time"`
	WANTx   *number `json:"wan-tx_bytes"`
	WANRx   *number `json:"wan-rx_bytes"`
	NumSta  *number `json:"num_sta"`
	Latency *number `json:"latency_avg"`
}

// Stats implements unifi.Client. Health is required. History and application
// usage come from the v2 aggregated dashboard; controllers without it answer
// from the legacy reports. Whatever is missing stays empty.
func (client *Client) Stats(ctx context.Context, site api.Site) (api.SiteStats, humane.Error) {
	var (
		health     []legacyHealth
		healthErr  humane.Error
		board      dashboard
		devices    map[string]legacyDevice
		devicesErr humane.Error
	)

	parallel(
		func() {
			healthErr = client.legacyGet(ctx, legacyPath(site)+"/stat/health", &health)
		},
		func() { board = client.dashboard(optional(ctx), site) },
		func() { devices, devicesErr = client.legacyDevices(optional(ctx), site) },
	)

	if healthErr != nil {
		return api.SiteStats{}, humane.Wrap(healthErr, fmt.Sprintf("The statistics of site %q cannot be read.", site.Name),
			"Statistics need the controller's internal API, which a cloud connector may not expose; connect to the controller directly.",
			"Check that the API key belongs to an administrator of the site.")
	}

	if devicesErr != nil {
		client.degraded(ctx, devicesErr, "the internal device API", "the internet connection as health describes it")
	}

	stats := api.SiteStats{
		Health:          convertHealth(health),
		WANs:            wans(devices, health, board),
		Download:        []api.Point{},
		Upload:          []api.Point{},
		Latency:         []api.Point{},
		ClientCount:     []api.Point{},
		TopApplications: board.topApplications(),
	}

	stats = board.series(stats)
	if len(stats.Download) == 0 {
		stats = client.reportSeries(optional(ctx), site, stats)
	}

	if len(stats.TopApplications) == 0 {
		stats.TopApplications = client.legacyApplications(optional(ctx), site)
	}

	return stats, nil
}

// reportSeries fills the series from the legacy 5-minute reports.
func (client *Client) reportSeries(ctx context.Context, site api.Site, stats api.SiteStats) api.SiteStats {
	var traffic, gateway []reportSample

	parallel(
		func() {
			traffic = client.report(ctx, site, "site", []string{"wan-tx_bytes", "wan-rx_bytes", "num_sta", "time"})
		},
		func() { gateway = client.report(ctx, site, "gw", []string{"latency_avg", "time"}) },
	)

	for _, sample := range traffic {
		at := time.UnixMilli(sample.Time.int64()).UTC()

		if sample.WANRx != nil {
			stats.Download = append(stats.Download, api.Point{Time: at, Value: float64(*sample.WANRx) * bitsPerByte / sampleSeconds})
		}

		if sample.WANTx != nil {
			stats.Upload = append(stats.Upload, api.Point{Time: at, Value: float64(*sample.WANTx) * bitsPerByte / sampleSeconds})
		}

		if sample.NumSta != nil {
			stats.ClientCount = append(stats.ClientCount, api.Point{Time: at, Value: float64(*sample.NumSta)})
		}
	}

	for _, sample := range gateway {
		if sample.Latency != nil {
			stats.Latency = append(stats.Latency, api.Point{Time: time.UnixMilli(sample.Time.int64()).UTC(), Value: float64(*sample.Latency)})
		}
	}

	return stats
}

func convertHealth(health []legacyHealth) []api.SubsystemHealth {
	converted := make([]api.SubsystemHealth, 0, len(health))

	for _, entry := range health {
		clients := entry.NumUser.int() + entry.NumGuest.int() + entry.NumIoT.int()
		if clients == 0 {
			clients = entry.NumSta.int() + entry.RemoteUsers.int()
		}

		converted = append(converted, api.SubsystemHealth{
			Subsystem: entry.Subsystem,
			Status:    entry.Status,
			Devices:   entry.NumAdopted.int(),
			Offline:   entry.NumDisconnected.int(),
			Clients:   clients,
		})
	}

	return converted
}

// report fetches the last 24 hours of a 5-minute report. A controller whose
// clock disagrees with this machine answers an explicit window with nothing;
// the request is then repeated for the controller's own default window.
func (client *Client) report(ctx context.Context, site api.Site, subject string, attrs []string) []reportSample {
	now := client.clock()
	path := legacyPath(site) + "/stat/report/5minutes." + subject
	windowed := document{"attrs": attrs, "start": now.Add(-statsWindow).UnixMilli(), "end": now.UnixMilli()}

	for _, body := range []document{windowed, {"attrs": attrs}} {
		var samples []reportSample
		if err := client.legacyQuery(ctx, path, body, &samples); err != nil {
			client.degraded(ctx, err, "the legacy "+subject+" report", "no history")

			return nil
		}

		if len(samples) > 0 {
			slices.SortStableFunc(samples, func(left, right reportSample) int { return cmp.Compare(left.Time, right.Time) })

			return samples
		}
	}

	return nil
}

// wans describes the gateway's internet connections. The gateway's device
// object knows every connection; without it, health describes the active
// one. The dashboard adds provider names, latencies and the speed test.
func wans(devices map[string]legacyDevice, health []legacyHealth, board dashboard) []api.WAN {
	var wan, www legacyHealth

	for _, entry := range health {
		switch entry.Subsystem {
		case "wan":
			wan = entry
		case "www":
			www = entry
		}
	}

	wans := gatewayWANs(devices, wan)
	if len(wans) == 0 && (wan.WANIP != "" || wan.ISPName != "") {
		wans = []api.WAN{{
			Name: "WAN", IP: wan.WANIP, Up: wan.Status == "ok", Active: true,
			TxRateBps: bitsPerSecond(wan.TxRate), RxRateBps: bitsPerSecond(wan.RxRate),
		}}
	}

	for index := range wans {
		wans[index] = completeWAN(wans[index], wan, www)
		wans[index] = board.completeWAN(wans[index])
	}

	return wans
}

// gatewayWANs reads the connections from the gateway's wan1, wan2, ...
// objects and its uplink, which carries the active connection's speed test.
func gatewayWANs(devices map[string]legacyDevice, wan legacyHealth) []api.WAN {
	for _, mac := range slices.Sorted(maps.Keys(devices)) {
		gateway := devices[mac]
		wans := []api.WAN{}

		for index, connection := range []*legacyWAN{gateway.WAN1, gateway.WAN2, gateway.WAN3} {
			if connection == nil {
				continue
			}

			name := "WAN"
			if index > 0 {
				name = fmt.Sprintf("WAN%d", index+1)
			}

			wans = append(wans, convertWAN(name, *connection, gateway, wan.WANIP))
		}

		if len(wans) > 0 {
			return wans
		}
	}

	return nil
}

func convertWAN(name string, connection legacyWAN, gateway legacyDevice, activeIP string) api.WAN {
	converted := api.WAN{
		Name:          name,
		ISP:           gateway.GeoInfo[name].ISPName,
		IP:            connection.IP,
		Up:            connection.Up,
		Active:        connection.IsUplink || (connection.IP != "" && connection.IP == activeIP),
		LatencyMs:     float64(connection.Latency),
		UptimePercent: float64(connection.Availability),
		DownloadMbps:  float64(connection.DownMbps),
		UploadMbps:    float64(connection.UpMbps),
		TxRateBps:     bitsPerSecond(connection.TxRate),
		RxRateBps:     bitsPerSecond(connection.RxRate),
	}

	uplink := gateway.Uplink
	if uplink == nil {
		return converted
	}

	if uplink.Name != "" && (uplink.Name == connection.IfName || uplink.Name == connection.Name) {
		converted.Active = true
	}

	if converted.Active {
		converted.LatencyMs = firstNonZero(converted.LatencyMs, float64(uplink.Latency))
		converted.DownloadMbps = firstNonZero(converted.DownloadMbps, float64(uplink.DownMbps))
		converted.UploadMbps = firstNonZero(converted.UploadMbps, float64(uplink.UpMbps))
	}

	return converted
}

// completeWAN fills what stat/health knows: availability per network group
// from "wan", and for the active connection the provider from "wan" and
// latency and speed test from "www".
func completeWAN(converted api.WAN, wan, www legacyHealth) api.WAN {
	if stats, found := wan.UptimeStats[converted.Name]; found {
		converted.UptimePercent = firstNonZero(converted.UptimePercent, stats.availability())
	}

	if !converted.Active {
		return converted
	}

	if converted.ISP == "" {
		converted.ISP = wan.ISPName
	}

	converted.LatencyMs = firstNonZero(converted.LatencyMs, float64(www.Latency), float64(www.SpeedtestPing))
	converted.DownloadMbps = firstNonZero(converted.DownloadMbps, float64(www.DownMbps))
	converted.UploadMbps = firstNonZero(converted.UploadMbps, float64(www.UpMbps))

	return converted
}

func firstNonZero(values ...float64) float64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}

	return 0
}

// legacyApplications reads the traffic by application from the legacy DPI
// statistics, which current controllers leave empty.
func (client *Client) legacyApplications(ctx context.Context, site api.Site) []api.Usage {
	var response []struct {
		ByApp []struct {
			Name    string `json:"name"`
			App     number `json:"app"`
			Cat     number `json:"cat"`
			TxBytes number `json:"tx_bytes"`
			RxBytes number `json:"rx_bytes"`
		} `json:"by_app"`
	}

	usage := []api.Usage{}

	path := legacyPath(site) + "/stat/sitedpi"
	if err := client.legacyQuery(ctx, path, document{"type": "by_app"}, &response); err != nil {
		client.degraded(ctx, err, "the legacy application statistics", "no application usage")

		return usage
	}

	for _, group := range response {
		for _, entry := range group.ByApp {
			usage = append(usage, api.Usage{
				Name:  applicationName(entry.Name, entry.Cat.int(), entry.App.int()),
				Bytes: entry.TxBytes.int64() + entry.RxBytes.int64(),
			})
		}
	}

	return rankApplications(usage)
}

// applicationName names an application. Controllers identify applications
// by number only, so without a name the numbers are shown.
func applicationName(name string, category, application int) string {
	if name != "" {
		return name
	}

	return fmt.Sprintf("App %d/%d", category, application)
}

// rankApplications sorts by traffic and keeps the top entries.
func rankApplications(usage []api.Usage) []api.Usage {
	slices.SortStableFunc(usage, func(left, right api.Usage) int { return cmp.Compare(right.Bytes, left.Bytes) })

	if len(usage) > topApplication {
		usage = usage[:topApplication]
	}

	return usage
}
