package v1alpha1

import "time"

// ClientType tells how a client reaches the network.
type ClientType string

// The connection types of a client.
const (
	ClientWired    ClientType = "WIRED"
	ClientWireless ClientType = "WIRELESS"
	ClientVPN      ClientType = "VPN"
)

// Client is one device connected to the network.
type Client struct {
	// ID is the client's identifier in the official integration API.
	ID string `json:"id" yaml:"id"`

	// Name is the display name: the alias, else the hostname, else the MAC.
	Name string `json:"name" yaml:"name"`

	// Hostname is the name the client announced over DHCP.
	Hostname string `json:"hostname,omitempty" yaml:"hostname,omitempty"`

	// MAC is the client's MAC address in lowercase colon notation.
	MAC string `json:"mac" yaml:"mac"`

	// IP is the client's IP address.
	IP string `json:"ip" yaml:"ip"`

	// Type tells how the client is connected.
	Type ClientType `json:"type" yaml:"type"`

	// Vendor is the manufacturer derived from the MAC address.
	Vendor string `json:"vendor,omitempty" yaml:"vendor,omitempty"`

	// Network is the name of the network the client is on.
	Network string `json:"network,omitempty" yaml:"network,omitempty"`

	// VLAN is the client's VLAN ID, zero when untagged.
	VLAN int `json:"vlan" yaml:"vlan"`

	// ConnectedAt is when the client connected.
	ConnectedAt time.Time `json:"connectedAt" yaml:"connectedAt"`

	// UplinkDeviceMAC is the MAC address of the switch or access point the
	// client is attached to.
	UplinkDeviceMAC string `json:"uplinkDeviceMac,omitempty" yaml:"uplinkDeviceMac,omitempty"`

	// UplinkDeviceName is the display name of that device.
	UplinkDeviceName string `json:"uplinkDeviceName,omitempty" yaml:"uplinkDeviceName,omitempty"`

	// UplinkPortIdx is the switch port a wired client is attached to.
	UplinkPortIdx int `json:"uplinkPortIdx,omitempty" yaml:"uplinkPortIdx,omitempty"`

	// SSID is the wireless network a wireless client joined.
	SSID string `json:"ssid,omitempty" yaml:"ssid,omitempty"`

	// Band is the frequency band a wireless client uses.
	Band string `json:"band,omitempty" yaml:"band,omitempty"`

	// Channel is the channel a wireless client uses.
	Channel int `json:"channel,omitempty" yaml:"channel,omitempty"`

	// SignalDBm is the signal strength of a wireless client.
	SignalDBm int `json:"signalDbm,omitempty" yaml:"signalDbm,omitempty"`

	// Experience is the client's experience score from 0 to 100.
	Experience int `json:"experience,omitempty" yaml:"experience,omitempty"`

	// TxBytes is the total number of bytes the network sent to the client:
	// its download. Tx and Rx count from the network equipment's side.
	TxBytes int64 `json:"txBytes" yaml:"txBytes"`

	// RxBytes is the total number of bytes the network received from the
	// client: its upload.
	RxBytes int64 `json:"rxBytes" yaml:"rxBytes"`

	// TxRateBps is the current rate to the client (download) in bits per
	// second.
	TxRateBps int64 `json:"txRateBps" yaml:"txRateBps"`

	// RxRateBps is the current rate from the client (upload) in bits per
	// second.
	RxRateBps int64 `json:"rxRateBps" yaml:"rxRateBps"`

	// Guest reports whether the client is on a guest network.
	Guest bool `json:"guest" yaml:"guest"`

	// Blocked reports whether the client is blocked from the network.
	Blocked bool `json:"blocked" yaml:"blocked"`

	// Online reports whether the client is currently connected.
	Online bool `json:"online" yaml:"online"`
}

// ClientAction is an operation performed on a client.
type ClientAction string

// The supported client actions.
const (
	ClientActionBlock     ClientAction = "block"
	ClientActionUnblock   ClientAction = "unblock"
	ClientActionReconnect ClientAction = "reconnect"
	ClientActionForget    ClientAction = "forget"
)
