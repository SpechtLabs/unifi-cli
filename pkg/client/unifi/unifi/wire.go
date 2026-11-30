package unifi

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"
)

// number is a numeric field of the internal API, which reports the same
// value as a JSON number, a string or not at all depending on device and
// firmware. Anything unreadable becomes zero.
type number float64

// UnmarshalJSON implements json.Unmarshaler.
func (value *number) UnmarshalJSON(raw []byte) error {
	trimmed := bytes.Trim(raw, `"`)

	parsed, parseErr := strconv.ParseFloat(string(trimmed), 64)
	if parseErr != nil {
		*value = 0

		return nil //nolint:nilerr // unreadable numbers are treated as absent by design
	}

	*value = number(parsed)

	return nil
}

func (value number) int() int {
	return int(value)
}

func (value number) int64() int64 {
	return int64(value)
}

// officialDevice is a device of the official API, list item and details.
type officialDevice struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Model             string          `json:"model"`
	MACAddress        string          `json:"macAddress"`
	IPAddress         string          `json:"ipAddress"`
	State             string          `json:"state"`
	Features          []string        `json:"features"`
	FirmwareVersion   string          `json:"firmwareVersion"`
	FirmwareUpdatable bool            `json:"firmwareUpdatable"`
	Uplink            *officialUplink `json:"uplink"`
	Interfaces        json.RawMessage `json:"interfaces"`
}

type officialUplink struct {
	DeviceID string `json:"deviceId"`
}

// officialInterfaces is the interfaces object of the device details. The
// list endpoint reports an array of names in the same field instead.
type officialInterfaces struct {
	Ports  []officialPort  `json:"ports"`
	Radios []officialRadio `json:"radios"`
}

type officialPort struct {
	Idx          int          `json:"idx"`
	State        string       `json:"state"`
	Connector    string       `json:"connector"`
	MaxSpeedMbps int          `json:"maxSpeedMbps"`
	SpeedMbps    int          `json:"speedMbps"`
	PoE          *officialPoE `json:"poe"`
}

type officialPoE struct {
	Enabled bool   `json:"enabled"`
	State   string `json:"state"`
}

type officialRadio struct {
	FrequencyGHz    float64 `json:"frequencyGHz"`
	ChannelWidthMHz int     `json:"channelWidthMHz"`
	Channel         int     `json:"channel"`
}

type officialStatistics struct {
	UptimeSec            int64   `json:"uptimeSec"`
	CPUUtilizationPct    float64 `json:"cpuUtilizationPct"`
	MemoryUtilizationPct float64 `json:"memoryUtilizationPct"`
	Uplink               struct {
		TxRateBps int64 `json:"txRateBps"`
		RxRateBps int64 `json:"rxRateBps"`
	} `json:"uplink"`
}

type officialClient struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ConnectedAt    time.Time `json:"connectedAt"`
	IPAddress      string    `json:"ipAddress"`
	MACAddress     string    `json:"macAddress"`
	Type           string    `json:"type"`
	UplinkDeviceID string    `json:"uplinkDeviceId"`
	Access         struct {
		Type string `json:"type"`
	} `json:"access"`
}

// legacyDevice is a device of the internal stat/device endpoint.
type legacyDevice struct {
	ID              string               `json:"_id"`
	MAC             string               `json:"mac"`
	Name            string               `json:"name"`
	Model           string               `json:"model"`
	Type            string               `json:"type"`
	State           number               `json:"state"`
	Upgradable      bool                 `json:"upgradable"`
	UpgradeTo       string               `json:"upgrade_to_firmware"`
	Uptime          number               `json:"uptime"`
	NumSta          number               `json:"num_sta"`
	TxBytes         number               `json:"tx_bytes"`
	RxBytes         number               `json:"rx_bytes"`
	TxRate          number               `json:"tx_bytes-r"`
	RxRate          number               `json:"rx_bytes-r"`
	SystemStats     legacySystemStats    `json:"system-stats"`
	Uplink          *legacyUplink        `json:"uplink"`
	PortTable       []legacyPort         `json:"port_table"`
	PortOverrides   []json.RawMessage    `json:"port_overrides"`
	RadioTable      []legacyRadio        `json:"radio_table"`
	RadioTableStats []legacyRadioStats   `json:"radio_table_stats"`
	WAN1            *legacyWAN           `json:"wan1"`
	WAN2            *legacyWAN           `json:"wan2"`
	WAN3            *legacyWAN           `json:"wan3"`
	GeoInfo         map[string]legacyGeo `json:"active_geo_info"`
}

type legacySystemStats struct {
	CPU number `json:"cpu"`
	Mem number `json:"mem"`
}

// legacyUplink is a device's uplink. On a gateway it describes the active
// internet connection and carries the last speed test.
type legacyUplink struct {
	MAC        string `json:"uplink_mac"`
	DeviceName string `json:"uplink_device_name"`
	RemotePort number `json:"uplink_remote_port"`
	Type       string `json:"type"`
	Speed      number `json:"speed"`
	Name       string `json:"name"`
	IP         string `json:"ip"`
	Latency    number `json:"latency"`
	DownMbps   number `json:"xput_down"`
	UpMbps     number `json:"xput_up"`
}

type legacyPort struct {
	Idx        number `json:"port_idx"`
	Name       string `json:"name"`
	Up         bool   `json:"up"`
	Enable     *bool  `json:"enable"`
	Enabled    *bool  `json:"enabled"`
	Media      string `json:"media"`
	Speed      number `json:"speed"`
	FullDuplex bool   `json:"full_duplex"`
	PortPoE    bool   `json:"port_poe"`
	PoEMode    string `json:"poe_mode"`
	PoEEnable  bool   `json:"poe_enable"`
	PoEPower   number `json:"poe_power"`
	PortconfID string `json:"portconf_id"`
	NetworkID  string `json:"native_networkconf_id"`
	IsUplink   bool   `json:"is_uplink"`
	TxBytes    number `json:"tx_bytes"`
	RxBytes    number `json:"rx_bytes"`
	TxRate     number `json:"tx_bytes-r"`
	RxRate     number `json:"rx_bytes-r"`
}

type legacyRadio struct {
	Radio   string `json:"radio"`
	Width   number `json:"ht"`
	Channel number `json:"channel"`
}

type legacyRadioStats struct {
	Radio        string `json:"radio"`
	Channel      number `json:"channel"`
	Utilization  number `json:"cu_total"`
	Interference number `json:"cu_interf"`
	NumSta       number `json:"num_sta"`
	Satisfaction number `json:"satisfaction"`
	TxPower      number `json:"tx_power"`
}

// legacyWAN is one of the gateway's wan1, wan2, ... objects.
type legacyWAN struct {
	Name         string `json:"name"`
	IfName       string `json:"ifname"`
	IP           string `json:"ip"`
	Up           bool   `json:"up"`
	IsUplink     bool   `json:"is_uplink"`
	Latency      number `json:"latency"`
	Availability number `json:"availability"`
	DownMbps     number `json:"xput_down"`
	UpMbps       number `json:"xput_up"`
	TxRate       number `json:"tx_bytes-r"`
	RxRate       number `json:"rx_bytes-r"`
}

type legacyGeo struct {
	ISPName string `json:"isp_name"`
}

// legacyClient is a client of the internal stat/sta and rest/user endpoints.
type legacyClient struct {
	ID           string `json:"_id"`
	MAC          string `json:"mac"`
	Hostname     string `json:"hostname"`
	Name         string `json:"name"`
	IP           string `json:"ip"`
	FixedIP      string `json:"fixed_ip"`
	OUI          string `json:"oui"`
	Network      string `json:"network"`
	VLAN         number `json:"vlan"`
	IsWired      bool   `json:"is_wired"`
	IsGuest      bool   `json:"is_guest"`
	Blocked      bool   `json:"blocked"`
	ESSID        string `json:"essid"`
	Radio        string `json:"radio"`
	Channel      number `json:"channel"`
	Signal       number `json:"signal"`
	Satisfaction number `json:"satisfaction"`
	APMAC        string `json:"ap_mac"`
	SwMAC        string `json:"sw_mac"`
	SwPort       number `json:"sw_port"`
	TxBytes      number `json:"tx_bytes"`
	RxBytes      number `json:"rx_bytes"`
	TxRate       number `json:"tx_bytes-r"`
	RxRate       number `json:"rx_bytes-r"`
	AssocTime    number `json:"assoc_time"`
}

// named is any internal object the client only needs by identifier and name.
type named struct {
	ID   string `json:"_id"`
	Name string `json:"name"`
}
