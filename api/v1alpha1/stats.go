package v1alpha1

import "time"

// Point is one sample of a time series.
type Point struct {
	// Time is when the sample was taken.
	Time time.Time `json:"time" yaml:"time"`

	// Value is the sampled value.
	Value float64 `json:"value" yaml:"value"`
}

// WAN describes one internet connection of the gateway.
type WAN struct {
	// Name is the interface name, for example "WAN" or "WAN2".
	Name string `json:"name" yaml:"name"`

	// ISP is the provider name.
	ISP string `json:"isp" yaml:"isp"`

	// IP is the public IP address.
	IP string `json:"ip" yaml:"ip"`

	// Up reports whether the connection is online.
	Up bool `json:"up" yaml:"up"`

	// Active reports whether traffic currently uses this connection.
	Active bool `json:"active" yaml:"active"`

	// LatencyMs is the latency to the monitoring target.
	LatencyMs float64 `json:"latencyMs" yaml:"latencyMs"`

	// PacketLossPercent is the packet loss toward the monitoring target.
	PacketLossPercent float64 `json:"packetLossPercent" yaml:"packetLossPercent"`

	// UptimePercent is the availability over the last 24 hours.
	UptimePercent float64 `json:"uptimePercent" yaml:"uptimePercent"`

	// DownloadMbps is the last speed test's download result.
	DownloadMbps float64 `json:"downloadMbps" yaml:"downloadMbps"`

	// UploadMbps is the last speed test's upload result.
	UploadMbps float64 `json:"uploadMbps" yaml:"uploadMbps"`

	// TxRateBps is the current upload rate in bits per second: what the
	// gateway sends out of the WAN port.
	TxRateBps int64 `json:"txRateBps" yaml:"txRateBps"`

	// RxRateBps is the current download rate in bits per second: what the
	// gateway receives on the WAN port.
	RxRateBps int64 `json:"rxRateBps" yaml:"rxRateBps"`
}

// SubsystemHealth is the state of one part of the network.
type SubsystemHealth struct {
	// Subsystem is "wan", "lan", "wlan", "vpn" or "www".
	Subsystem string `json:"subsystem" yaml:"subsystem"`

	// Status is "ok", "warning" or "error".
	Status string `json:"status" yaml:"status"`

	// Devices is the number of adopted devices in the subsystem.
	Devices int `json:"devices" yaml:"devices"`

	// Offline is the number of those devices that are disconnected.
	Offline int `json:"offline" yaml:"offline"`

	// Clients is the number of clients in the subsystem.
	Clients int `json:"clients" yaml:"clients"`
}

// SiteStats is the data behind the site dashboard.
type SiteStats struct {
	// Health lists the state of each subsystem.
	Health []SubsystemHealth `json:"health" yaml:"health"`

	// WANs lists the gateway's internet connections.
	WANs []WAN `json:"wans" yaml:"wans"`

	// Download is the site's download rate over time in bits per second.
	Download []Point `json:"download" yaml:"download"`

	// Upload is the site's upload rate over time in bits per second.
	Upload []Point `json:"upload" yaml:"upload"`

	// Latency is the WAN latency over time in milliseconds.
	Latency []Point `json:"latency" yaml:"latency"`

	// ClientCount is the number of connected clients over time.
	ClientCount []Point `json:"clientCount" yaml:"clientCount"`

	// TopApplications lists the applications with the most traffic.
	TopApplications []Usage `json:"topApplications" yaml:"topApplications"`
}

// Usage is the traffic attributed to one named thing.
type Usage struct {
	// Name is the application, client or device name.
	Name string `json:"name" yaml:"name"`

	// Bytes is the traffic volume in bytes.
	Bytes int64 `json:"bytes" yaml:"bytes"`
}
