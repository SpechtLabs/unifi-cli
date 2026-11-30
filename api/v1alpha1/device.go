package v1alpha1

import "time"

// DeviceState is the adoption and connection state of a device.
type DeviceState string

// The device states the CLI distinguishes.
const (
	DeviceOnline          DeviceState = "ONLINE"
	DeviceOffline         DeviceState = "OFFLINE"
	DevicePendingAdoption DeviceState = "PENDING_ADOPTION"
	DeviceUpdating        DeviceState = "UPDATING"
	DeviceAdopting        DeviceState = "ADOPTING"
	DeviceUnknown         DeviceState = "UNKNOWN"
)

// DeviceType groups devices by their role in the network.
type DeviceType string

// The device roles the CLI distinguishes.
const (
	DeviceGateway     DeviceType = "gateway"
	DeviceSwitch      DeviceType = "switch"
	DeviceAccessPoint DeviceType = "ap"
	DeviceOther       DeviceType = "other"
)

// Device is one adopted (or pending) UniFi device.
type Device struct {
	// ID is the device's identifier in the official integration API.
	ID string `json:"id" yaml:"id"`

	// LegacyID is the device's identifier in the controller's internal API.
	LegacyID string `json:"legacyId,omitempty" yaml:"legacyId,omitempty"`

	// Name is the device's display name.
	Name string `json:"name" yaml:"name"`

	// Model is the hardware model, for example "USW Pro 24 PoE".
	Model string `json:"model" yaml:"model"`

	// Type is the device's role.
	Type DeviceType `json:"type" yaml:"type"`

	// MAC is the device's MAC address in lowercase colon notation.
	MAC string `json:"mac" yaml:"mac"`

	// IP is the device's management address.
	IP string `json:"ip" yaml:"ip"`

	// State is the adoption and connection state.
	State DeviceState `json:"state" yaml:"state"`

	// Version is the installed firmware version.
	Version string `json:"version" yaml:"version"`

	// Upgradable reports whether a firmware update is available.
	Upgradable bool `json:"upgradable" yaml:"upgradable"`

	// UpgradeVersion is the firmware version an update would install.
	UpgradeVersion string `json:"upgradeVersion,omitempty" yaml:"upgradeVersion,omitempty"`

	// Uptime is how long the device has been running. JSON and YAML carry
	// it as whole seconds under the name uptimeSeconds, see MarshalJSON.
	Uptime time.Duration `json:"uptimeSeconds" yaml:"uptimeSeconds"`

	// CPUPercent is the CPU utilization from 0 to 100.
	CPUPercent float64 `json:"cpuPercent" yaml:"cpuPercent"`

	// MemoryPercent is the memory utilization from 0 to 100.
	MemoryPercent float64 `json:"memoryPercent" yaml:"memoryPercent"`

	// Clients is the number of clients connected to the device.
	Clients int `json:"clients" yaml:"clients"`

	// TxBytes is the total number of bytes the device sent on toward its
	// clients: their download. Every Tx and Rx in this API counts from the
	// network equipment's side, never from the client's, so Tx is "down"
	// for clients and access ports and "up" on a WAN.
	TxBytes int64 `json:"txBytes" yaml:"txBytes"`

	// RxBytes is the total number of bytes the device took from its
	// clients: their upload.
	RxBytes int64 `json:"rxBytes" yaml:"rxBytes"`

	// TxRateBps is the current rate toward the clients (download) in bits
	// per second.
	TxRateBps int64 `json:"txRateBps" yaml:"txRateBps"`

	// RxRateBps is the current rate from the clients (upload) in bits per
	// second.
	RxRateBps int64 `json:"rxRateBps" yaml:"rxRateBps"`

	// Uplink describes the connection toward the gateway. Nil on the gateway
	// itself and when the controller does not report it.
	Uplink *Uplink `json:"uplink,omitempty" yaml:"uplink,omitempty"`

	// Ports lists the device's Ethernet and SFP ports.
	Ports []Port `json:"ports,omitempty" yaml:"ports,omitempty"`

	// Radios lists the device's wireless radios.
	Radios []Radio `json:"radios,omitempty" yaml:"radios,omitempty"`
}

// Uplink is a device's connection toward the gateway.
type Uplink struct {
	// DeviceMAC is the MAC address of the upstream device.
	DeviceMAC string `json:"deviceMac" yaml:"deviceMac"`

	// DeviceName is the display name of the upstream device.
	DeviceName string `json:"deviceName" yaml:"deviceName"`

	// PortIdx is the upstream device's port number, zero when wireless.
	PortIdx int `json:"portIdx" yaml:"portIdx"`

	// Wireless reports whether the uplink is a wireless mesh link.
	Wireless bool `json:"wireless" yaml:"wireless"`

	// SpeedMbps is the negotiated link speed.
	SpeedMbps int `json:"speedMbps" yaml:"speedMbps"`
}

// PoEMode is the Power over Ethernet setting of a port.
type PoEMode string

// The PoE modes a port can be set to.
const (
	PoEAuto        PoEMode = "auto"
	PoEOff         PoEMode = "off"
	PoEPassthrough PoEMode = "passthrough"
	PoE24V         PoEMode = "passv24"
)

// Port is one Ethernet or SFP port of a device.
type Port struct {
	// Idx is the port number as printed on the device, starting at 1.
	Idx int `json:"idx" yaml:"idx"`

	// Name is the port's configured name, "Port 5" when never renamed.
	Name string `json:"name" yaml:"name"`

	// Up reports whether the port has link.
	Up bool `json:"up" yaml:"up"`

	// Enabled reports whether the port is administratively enabled.
	Enabled bool `json:"enabled" yaml:"enabled"`

	// Connector is the physical connector, "RJ45" or "SFP+".
	Connector string `json:"connector" yaml:"connector"`

	// SpeedMbps is the negotiated link speed.
	SpeedMbps int `json:"speedMbps" yaml:"speedMbps"`

	// MaxSpeedMbps is the fastest speed the port supports.
	MaxSpeedMbps int `json:"maxSpeedMbps" yaml:"maxSpeedMbps"`

	// FullDuplex reports whether the link is full duplex.
	FullDuplex bool `json:"fullDuplex" yaml:"fullDuplex"`

	// PoECapable reports whether the port can supply power.
	PoECapable bool `json:"poeCapable" yaml:"poeCapable"`

	// PoEMode is the configured PoE mode.
	PoEMode PoEMode `json:"poeMode,omitempty" yaml:"poeMode,omitempty"`

	// PoEActive reports whether the port currently supplies power.
	PoEActive bool `json:"poeActive" yaml:"poeActive"`

	// PoEWatts is the power currently drawn from the port.
	PoEWatts float64 `json:"poeWatts" yaml:"poeWatts"`

	// Profile is the name of the port profile assigned to the port.
	Profile string `json:"profile,omitempty" yaml:"profile,omitempty"`

	// NativeNetwork is the name of the port's native network.
	NativeNetwork string `json:"nativeNetwork,omitempty" yaml:"nativeNetwork,omitempty"`

	// Uplink reports whether the port is the device's uplink.
	Uplink bool `json:"uplink" yaml:"uplink"`

	// TxBytes is the total number of bytes the device sent out of the port,
	// toward whatever is plugged in: the download of a client on the port.
	// On the device's uplink port it is what goes up toward the gateway.
	TxBytes int64 `json:"txBytes" yaml:"txBytes"`

	// RxBytes is the total number of bytes the device received on the port.
	RxBytes int64 `json:"rxBytes" yaml:"rxBytes"`

	// TxRateBps is the current rate out of the port in bits per second.
	TxRateBps int64 `json:"txRateBps" yaml:"txRateBps"`

	// RxRateBps is the current rate into the port in bits per second.
	RxRateBps int64 `json:"rxRateBps" yaml:"rxRateBps"`

	// ConnectedTo names the client or device seen on the port, when known.
	ConnectedTo string `json:"connectedTo,omitempty" yaml:"connectedTo,omitempty"`
}

// PortPatch is a partial update of a port's configuration. Nil fields stay
// unchanged.
type PortPatch struct {
	// Name renames the port.
	Name *string `json:"name,omitempty" yaml:"name,omitempty"`

	// PoEMode switches the PoE mode.
	PoEMode *PoEMode `json:"poeMode,omitempty" yaml:"poeMode,omitempty"`

	// Enabled enables or disables the port.
	Enabled *bool `json:"enabled,omitempty" yaml:"enabled,omitempty"`

	// Profile assigns a port profile by name.
	Profile *string `json:"profile,omitempty" yaml:"profile,omitempty"`

	// NativeNetwork sets the native network by name.
	NativeNetwork *string `json:"nativeNetwork,omitempty" yaml:"nativeNetwork,omitempty"`
}

// Radio is one wireless radio of an access point.
type Radio struct {
	// Band is the frequency band: "2.4GHz", "5GHz" or "6GHz".
	Band string `json:"band" yaml:"band"`

	// Channel is the operating channel.
	Channel int `json:"channel" yaml:"channel"`

	// ChannelWidthMHz is the channel width.
	ChannelWidthMHz int `json:"channelWidthMHz" yaml:"channelWidthMHz"`

	// TxPowerDBm is the transmit power.
	TxPowerDBm int `json:"txPowerDbm" yaml:"txPowerDbm"`

	// Clients is the number of clients on the radio.
	Clients int `json:"clients" yaml:"clients"`

	// UtilizationPercent is the channel utilization from 0 to 100.
	UtilizationPercent float64 `json:"utilizationPercent" yaml:"utilizationPercent"`

	// InterferencePercent is the share of airtime lost to interference.
	InterferencePercent float64 `json:"interferencePercent" yaml:"interferencePercent"`

	// Satisfaction is the radio's client experience score from 0 to 100.
	Satisfaction int `json:"satisfaction" yaml:"satisfaction"`
}

// DeviceAction is an operation performed on a device.
type DeviceAction string

// The supported device actions.
const (
	DeviceActionRestart  DeviceAction = "restart"
	DeviceActionAdopt    DeviceAction = "adopt"
	DeviceActionForget   DeviceAction = "forget"
	DeviceActionUpgrade  DeviceAction = "upgrade"
	DeviceActionLocate   DeviceAction = "locate"
	DeviceActionUnlocate DeviceAction = "unlocate"
)
