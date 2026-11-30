package mockcontroller

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	fiveMinutes   = 5 * time.Minute
	reportWindow  = 24 * time.Hour
	localOffset   = time.Hour
	megabit       = 1_000_000
	burstFactor   = 2.2
	burstChance   = 0.97
	latencySpike  = 35
	spikeChance   = 0.985
	backupShare   = 0.6
	uploadShare   = 0.08
	hoursPerDay   = 24
	maxReportSize = 2000
)

// jitter returns a stable pseudo-random number in [0,1) for the given parts.
// It depends only on the seed and the parts, never on call order.
func (application *application) jitter(parts ...string) float64 {
	digits := hashID(append([]string{strconv.FormatInt(application.seed, 10)}, parts...)...)
	raw, _ := strconv.ParseUint(digits[:12], 16, 64)

	return float64(raw) / float64(uint64(1)<<48)
}

// bell is a bump of the given width around a center hour, wrapping at
// midnight.
func bell(hour, center, width float64) float64 {
	distance := math.Abs(hour - center)
	distance = math.Min(distance, hoursPerDay-distance)

	return math.Exp(-(distance * distance) / (2 * width * width))
}

// localHour is the time of day at the demo home, as a fractional hour.
func localHour(at time.Time) float64 {
	local := at.UTC().Add(localOffset)

	return float64(local.Hour()) + float64(local.Minute())/60
}

// downloadBps is the site's download rate at an instant: quiet nights, a
// morning bump, a working-day plateau and an evening streaming peak.
func (application *application) downloadBps(site *site, at time.Time) float64 {
	hour := localHour(at)
	shape := 0.03 + 0.10*bell(hour, 8, 1.2) + 0.16*bell(hour, 13.5, 3) + 0.80*bell(hour, 20.5, 1.7)
	stamp := strconv.FormatInt(at.Unix(), 10)
	rate := site.activeWAN().peakDownMbps * megabit * shape * (0.65 + 0.7*application.jitter(site.ref, "down", stamp))

	if application.jitter(site.ref, "burst", stamp) > burstChance {
		rate *= burstFactor
	}

	return math.Round(rate)
}

// uploadBps follows the download curve at a fraction and adds the nightly
// off-site backup.
func (application *application) uploadBps(site *site, at time.Time) float64 {
	hour := localHour(at)
	stamp := strconv.FormatInt(at.Unix(), 10)
	peak := site.activeWAN().peakUpMbps * megabit
	rate := application.downloadBps(site, at)*uploadShare*(0.6+0.8*application.jitter(site.ref, "up", stamp)) +
		peak*backupShare*bell(hour, 3, 0.6)*(0.85+0.3*application.jitter(site.ref, "backup", stamp))

	return math.Round(rate)
}

// clientCount is the number of connected clients at an instant.
func (application *application) clientCount(site *site, at time.Time) int {
	hour := localHour(at)
	swing := -float64(site.baseClients) * (0.22*bell(hour, 4, 3.5) + 0.12*bell(hour, 12, 3))
	wobble := -math.Round(2 * application.jitter(site.ref, "sta", strconv.FormatInt(at.Unix(), 10)))

	return max(site.baseClients+int(math.Round(swing)+wobble), 0)
}

// latencyMs is the WAN latency at an instant.
func (application *application) latencyMs(site *site, at time.Time) float64 {
	stamp := strconv.FormatInt(at.Unix(), 10)
	latency := float64(site.activeWAN().latencyMs) + 3*application.jitter(site.ref, "latency", stamp)

	if application.jitter(site.ref, "spike", stamp) > spikeChance {
		latency += latencySpike
	}

	return math.Round(latency*10) / 10
}

func (site *site) activeWAN() *wan {
	for _, connection := range site.wans {
		if connection.active {
			return connection
		}
	}

	return &wan{}
}

// handleReport serves stat/report/{interval}.{subject}, the legacy home of
// the traffic history. Controllers since UniFi Network 10 answer these with
// an empty list and serve history from the aggregated dashboard; the mock
// still fills them, so clients can be tested against both generations by
// failing one of the two endpoints.
func (application *application) handleReport(current *call, site *site, segments []string) {
	interval, subject, valid := reportKind(segments)
	if !valid {
		application.fail(current, http.StatusNotFound, errNotFound)

		return
	}

	body := object{}

	if current.request.Method == http.MethodPost {
		decoded, ok := application.body(current)
		if !ok {
			return
		}

		body = decoded
	}

	end := application.clock().UTC().Truncate(interval)
	start := end.Add(-reportWindow * (interval / fiveMinutes))

	if requested := int64(integer(body["end"])); requested > 0 && time.UnixMilli(requested).Before(end) {
		end = time.UnixMilli(requested).UTC().Truncate(interval)
	}

	if requested := int64(integer(body["start"])); requested > 0 {
		start = time.UnixMilli(requested).UTC()
	}

	attrs := requestedAttrs(body["attrs"])
	data := []any{}

	for at := end; at.After(start) && len(data) < maxReportSize; at = at.Add(-interval) {
		data = append(data, application.reportSample(site, subject, at, interval, attrs))
	}

	slices.Reverse(data)
	writeLegacy(current.writer, data)
}

func reportKind(segments []string) (time.Duration, string, bool) {
	if len(segments) != 1 {
		return 0, "", false
	}

	name, subject, found := strings.Cut(segments[0], ".")
	if !found || (subject != "site" && subject != "gw") {
		return 0, "", false
	}

	switch name {
	case "5minutes":
		return fiveMinutes, subject, true
	case "hourly":
		return time.Hour, subject, true
	default:
		return 0, "", false
	}
}

func requestedAttrs(raw any) []string {
	list, _ := raw.([]any)

	attrs := make([]string, 0, len(list))
	for _, attr := range list {
		attrs = append(attrs, text(attr))
	}

	return attrs
}

// reportSample renders the sample of the interval ending at the instant.
func (application *application) reportSample(site *site, subject string, at time.Time, interval time.Duration, attrs []string) object {
	seconds := interval.Seconds()
	all := object{
		"wan-tx_bytes": math.Round(application.uploadBps(site, at) / 8 * seconds),
		"wan-rx_bytes": math.Round(application.downloadBps(site, at) / 8 * seconds),
		"num_sta":      application.clientCount(site, at),
	}

	if subject == "gw" {
		all = object{"latency_avg": application.latencyMs(site, at), "cpu": 12 + math.Round(20*application.jitter(site.ref, "cpu", strconv.FormatInt(at.Unix(), 10))), "mem": 61.0}
	}

	sample := object{"time": at.UnixMilli(), "o": subject, "oid": site.ref}

	for name, value := range all {
		if len(attrs) == 0 || slices.Contains(attrs, name) {
			sample[name] = value
		}
	}

	return sample
}

// health renders stat/health from the current state.
func (application *application) health(site *site) []any {
	now := application.clock()
	primary := site.activeWAN()
	gateway := site.gateway()
	downRate := int64(application.downloadBps(site, now.Truncate(fiveMinutes)) / 8)
	upRate := int64(application.uploadBps(site, now.Truncate(fiveMinutes)) / 8)

	uptimeStats := object{}
	for _, connection := range site.wans {
		monitors := make([]any, 0, len(monitorTargets))
		for _, target := range monitorTargets {
			monitors = append(monitors, object{
				"availability": connection.availability, "health": "healthy", "latency_average": connection.latencyMs,
				"target": target, "type": "icmp",
			})
		}

		uptimeStats[connection.name] = object{
			"alerting_monitors": monitors,
			"availability":      connection.availability,
			"latency_average":   connection.latencyMs,
			"time_period":       86400,
		}
	}

	wlan := site.subsystem("uap")
	wlan["subsystem"] = "wlan"
	wlan["num_ap"] = wlan["num_adopted"]
	wlan["num_user"] = site.countClients(func(client *client) bool { return !client.wired && !client.guest && !client.vpn })
	wlan["num_guest"] = site.countClients(func(client *client) bool { return !client.wired && client.guest })
	wlan["tx_bytes-r"] = downRate * 6 / 10
	wlan["rx_bytes-r"] = upRate * 6 / 10

	lan := site.subsystem("usw")
	lan["subsystem"] = "lan"
	lan["num_sw"] = lan["num_adopted"]
	lan["lan_ip"] = gateway.ip
	lan["num_user"] = site.countClients(func(client *client) bool { return client.wired })
	lan["num_guest"] = 0
	lan["tx_bytes-r"] = downRate * 4 / 10
	lan["rx_bytes-r"] = upRate * 4 / 10

	wanHealth := site.subsystem("udm")
	wanHealth["subsystem"] = "wan"
	wanHealth["num_gw"] = wanHealth["num_adopted"]
	wanHealth["wan_ip"] = primary.ip
	wanHealth["isp_name"] = primary.isp
	wanHealth["isp_organization"] = primary.isp
	wanHealth["gw_mac"] = gateway.mac
	wanHealth["gw_name"] = gateway.name
	wanHealth["gw_version"] = gateway.version
	wanHealth["num_sta"] = site.countClients(func(client *client) bool { return !client.vpn })
	wanHealth["tx_bytes-r"] = upRate
	wanHealth["rx_bytes-r"] = downRate
	wanHealth["uptime_stats"] = uptimeStats
	wanHealth["gw_system-stats"] = object{"cpu": decimal(gateway.cpu), "mem": decimal(gateway.mem), "uptime": strconv.FormatInt(gateway.uptimeAt(now), 10)}

	www := object{
		"subsystem":         "www",
		"status":            "ok",
		"tx_bytes-r":        upRate,
		"rx_bytes-r":        downRate,
		"latency":           primary.latencyMs,
		"uptime":            gateway.uptimeAt(now),
		"drops":             2,
		"xput_down":         primary.downMbps,
		"xput_up":           primary.upMbps,
		"speedtest_status":  "Success",
		"speedtest_lastrun": application.lastSpeedTest().Unix(),
		"speedtest_ping":    primary.latencyMs,
		"gw_mac":            gateway.mac,
	}

	vpn := object{"subsystem": "vpn", "status": "ok"}

	return []any{wlan, wanHealth, www, lan, vpn}
}

// subsystem counts the devices of a kind for a health entry.
func (site *site) subsystem(kind string) object {
	adopted, disconnected, pending := 0, 0, 0

	for _, device := range site.devices {
		if device.kind != kind {
			continue
		}

		switch device.reported() {
		case statePending:
			pending++
		case stateOnline:
			adopted++
		default:
			adopted++
			disconnected++
		}
	}

	status := "ok"
	if disconnected > 0 {
		status = "warning"
	}

	return object{"status": status, "num_adopted": adopted, "num_disconnected": disconnected, "num_pending": pending}
}

func (site *site) countClients(keep func(*client) bool) int {
	count := 0

	for _, client := range site.clients {
		if client.active() && keep(client) {
			count++
		}
	}

	return count
}

func (site *site) gateway() *device {
	for _, device := range site.devices {
		if device.kind == "udm" || device.kind == "ugw" {
			return device
		}
	}

	return &device{}
}

// monitorTargets are the hosts the gateway pings to judge a WAN's health.
var monitorTargets = []string{"1.1.1.1", "8.8.8.8"}

const (
	dashboardWindow = 24 * time.Hour
	topClients      = 10
)

// handleDashboard serves the v2 aggregated dashboard, where current
// controllers keep the history the legacy reports used to serve.
func (application *application) handleDashboard(current *call, site *site) {
	query := current.request.URL.Query()

	interval := fiveMinutes
	if query.Get("scale") == "hourly" {
		interval = time.Hour
	}

	end := application.clock().UTC().Truncate(interval)
	start := end.Add(-dashboardWindow * (interval / fiveMinutes))

	if requested, parseErr := strconv.ParseInt(query.Get("end"), 10, 64); parseErr == nil && time.UnixMilli(requested).Before(end) {
		end = time.UnixMilli(requested).UTC().Truncate(interval)
	}

	if requested, parseErr := strconv.ParseInt(query.Get("start"), 10, 64); parseErr == nil {
		start = time.UnixMilli(requested).UTC()
	}

	history := []any{}
	for at := end; at.After(start) && len(history) < maxReportSize; at = at.Add(-interval) {
		history = append(history, application.dashboardSample(site, at))
	}

	slices.Reverse(history)

	writeJSON(current.writer, http.StatusOK, object{
		"wan_activity": object{
			"total_activity":            object{"history": history},
			"network_groups":            networkGroups(site),
			"activity_by_network_group": object{site.activeWAN().name: object{"history": history}},
		},
		"internet":                application.dashboardInternet(site),
		"most_active_clients":     mostActiveClients(site),
		"traffic_identification":  trafficIdentification(site),
		"upgradable_device_count": site.upgradableDevices(),
		"isp_metrics":             object{"no_stats_reason": "no_data"},
	})
}

func (application *application) dashboardSample(site *site, at time.Time) object {
	down, up, latency := application.downloadBps(site, at), application.uploadBps(site, at), application.latencyMs(site, at)

	return object{
		"timestamp":           at.UnixMilli(),
		"avg_rx_rate_bps":     down,
		"avg_tx_rate_bps":     up,
		"max_rx_rate_bps":     math.Round(down * 1.6),
		"max_tx_rate_bps":     math.Round(up * 1.6),
		"avg_latency_ms":      latency,
		"min_latency_ms":      float64(site.activeWAN().latencyMs),
		"max_latency_ms":      latency + 2,
		"avg_packet_loss_pct": 0,
		"client_count":        application.clientCount(site, at),
	}
}

func networkGroups(site *site) []any {
	groups := make([]any, 0, len(site.wans))
	for index, connection := range site.wans {
		groups = append(groups, object{"name": connection.name, "isp_name": []any{connection.isp}, "isp_asn": []any{64500 + index}})
	}

	return groups
}

func (application *application) dashboardInternet(site *site) object {
	primary := site.activeWAN()
	monitors := make([]any, 0, len(site.wans))

	for _, connection := range site.wans {
		latencies := make([]any, 0, len(monitorTargets))
		for _, target := range monitorTargets {
			latencies = append(latencies, object{"service_name": target, "latency": connection.latencyMs})
		}

		monitors = append(monitors, object{"wan_networkgroup": connection.name, "service_latencies": latencies})
	}

	return object{
		"speed_test": object{"latest": object{
			"download_mbps": primary.downMbps, "upload_mbps": primary.upMbps, "latency_ms": primary.latencyMs,
			"time": application.lastSpeedTest().UnixMilli(), "wan_networkgroup": primary.name,
		}},
		"health_history":   []any{},
		"downtime_history": []any{},
		"monitors":         monitors,
	}
}

func mostActiveClients(site *site) object {
	ranked := []*client{}

	for _, candidate := range site.clients {
		if candidate.active() && !candidate.vpn {
			ranked = append(ranked, candidate)
		}
	}

	slices.SortStableFunc(ranked, func(left, right *client) int {
		return cmp.Compare(right.txBytes+right.rxBytes, left.txBytes+left.rxBytes)
	})

	var total int64

	usage := []any{}

	for index, entry := range ranked {
		total += entry.txBytes + entry.rxBytes

		if index < topClients {
			usage = append(usage, object{
				"display_name": entry.displayName(), "mac": entry.mac, "is_wired": entry.wired, "satisfaction": entry.satisfaction,
				"total_bytes": entry.txBytes + entry.rxBytes, "received_bytes": entry.txBytes, "transmitted_bytes": entry.rxBytes,
			})
		}
	}

	return object{"total_bytes": total, "usage_by_client": usage}
}

// trafficIdentification renders the traffic by application. Like a real
// controller it names applications only by their numeric identifiers.
func trafficIdentification(site *site) object {
	var received, transmitted int64

	usage := make([]any, 0, len(site.apps))

	for _, entry := range site.apps {
		received += entry.rxBytes
		transmitted += entry.txBytes
		usage = append(usage, object{
			"application": entry.app, "category": entry.cat, "total_bytes": entry.rxBytes + entry.txBytes,
			"bytes_received": entry.rxBytes, "bytes_transmitted": entry.txBytes,
		})
	}

	return object{"rx_bytes": received, "tx_bytes": transmitted, "usage_by_app": usage}
}

func (site *site) upgradableDevices() int {
	count := 0

	for _, device := range site.devices {
		if device.upgradeTo != "" {
			count++
		}
	}

	return count
}
