package unifi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// The frequency bands as the CLI names them.
const (
	band24 = "2.4GHz"
	band5  = "5GHz"
	band6  = "6GHz"
)

const bitsPerByte = 8

// normalizeMAC returns a MAC address in lowercase colon notation.
func normalizeMAC(mac string) string {
	cleaned := strings.ToLower(strings.TrimSpace(mac))
	cleaned = strings.NewReplacer("-", "", ":", "", ".", "").Replace(cleaned)

	if len(cleaned) != 12 {
		return strings.ToLower(strings.TrimSpace(mac))
	}

	parts := make([]string, 0, 6)
	for index := 0; index < len(cleaned); index += 2 {
		parts = append(parts, cleaned[index:index+2])
	}

	return strings.Join(parts, ":")
}

// bandOfRadio maps the internal API's radio code to a band.
func bandOfRadio(code string) string {
	switch code {
	case "ng":
		return band24
	case "na":
		return band5
	case "6e":
		return band6
	default:
		return ""
	}
}

// bandOfFrequency maps the official API's frequency to a band.
func bandOfFrequency(gigahertz float64) string {
	switch {
	case gigahertz < 3:
		return band24
	case gigahertz < 5.9:
		return band5
	default:
		return band6
	}
}

// deviceState maps the official API's state to the states the CLI knows.
func deviceState(state string) api.DeviceState {
	switch known := api.DeviceState(strings.ToUpper(state)); known {
	case api.DeviceOnline, api.DeviceOffline, api.DevicePendingAdoption, api.DeviceUpdating, api.DeviceAdopting:
		return known
	default:
		return api.DeviceUnknown
	}
}

// isGateway reports whether an internal type code names a gateway.
func isGateway(legacyType string) bool {
	return slices.Contains([]string{"ugw", "udm", "uxg", "ucg"}, legacyType)
}

// deviceType derives a device's role from the internal type code, falling
// back to the official feature list and the model name.
func deviceType(legacyType, model string, features []string) api.DeviceType {
	switch {
	case isGateway(legacyType):
		return api.DeviceGateway
	case legacyType == "usw":
		return api.DeviceSwitch
	case legacyType == "uap":
		return api.DeviceAccessPoint
	}

	upper := strings.ToUpper(model)
	for _, prefix := range []string{"UDM", "UDR", "UCG", "UXG", "USG", "UDW", "DREAM", "CLOUD GATEWAY", "GATEWAY", "EFG"} {
		if strings.HasPrefix(upper, prefix) {
			return api.DeviceGateway
		}
	}

	for _, feature := range features {
		if strings.EqualFold(feature, "gateway") {
			return api.DeviceGateway
		}
	}

	for _, feature := range features {
		if strings.EqualFold(feature, "accessPoint") {
			return api.DeviceAccessPoint
		}
	}

	for _, feature := range features {
		if strings.EqualFold(feature, "switching") {
			return api.DeviceSwitch
		}
	}

	return api.DeviceOther
}

// connectorOfMedia maps the internal API's port media to a connector.
func connectorOfMedia(media string) string {
	upper := strings.ToUpper(media)

	switch {
	case strings.HasPrefix(upper, "SFP"), strings.HasPrefix(upper, "QSFP"):
		return upper
	default:
		return "RJ45"
	}
}

// connectorOfOfficial maps the official API's connector names.
func connectorOfOfficial(connector string) string {
	if strings.EqualFold(connector, "SFPPLUS") {
		return "SFP+"
	}

	return strings.ToUpper(connector)
}

// maxSpeedOfMedia is the fastest speed a port of the given media supports.
func maxSpeedOfMedia(media string) int {
	switch strings.ToUpper(media) {
	case "FE":
		return 100
	case "2P5GE":
		return 2500
	case "5GE":
		return 5000
	case "10GE", "SFP+":
		return 10000
	case "SFP28":
		return 25000
	case "QSFP28":
		return 100000
	default:
		return 1000
	}
}

// bitsPerSecond converts the internal API's bytes per second.
func bitsPerSecond(bytesPerSecond number) int64 {
	return int64(math.Round(float64(bytesPerSecond) * bitsPerByte))
}

// document is one JSON object as the controller stores it.
type document = map[string]any

// decodeObject decodes a JSON object into maps and slices, with integral
// numbers as int64 and all other numbers as float64, so "10" stays 10 and
// does not become 10.0.
func decodeObject(raw []byte) (document, humane.Error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var decoded document
	if decodeErr := decoder.Decode(&decoded); decodeErr != nil {
		return nil, humane.Wrap(decodeErr, "The controller answered with something other than a JSON object.",
			"Check that the context's address points at the UniFi Network application.",
			"Update unifi-cli; the controller may be newer than this version understands.")
	}

	if decoded == nil {
		return document{}, nil
	}

	normalizeObject(decoded)

	return decoded, nil
}

// normalizeObject replaces every json.Number below an object in place.
func normalizeObject(object document) {
	for key, value := range object {
		switch typed := value.(type) {
		case json.Number:
			if integral, parseErr := typed.Int64(); parseErr == nil {
				object[key] = integral
			} else {
				object[key], _ = typed.Float64()
			}
		case map[string]any:
			normalizeObject(typed)
		case []any:
			normalizeList(typed)
		}
	}
}

// normalizeList replaces every json.Number below a list in place.
func normalizeList(list []any) {
	for index, value := range list {
		switch typed := value.(type) {
		case json.Number:
			if integral, parseErr := typed.Int64(); parseErr == nil {
				list[index] = integral
			} else {
				list[index], _ = typed.Float64()
			}
		case map[string]any:
			normalizeObject(typed)
		case []any:
			normalizeList(typed)
		}
	}
}

// fieldText renders a field of a decoded object for comparisons and names.
func fieldText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

// fieldInt reads a field of a decoded object as an integer.
func fieldInt(value any) int {
	switch typed := value.(type) {
	case int64:
		return int(typed)
	case int:
		return typed
	case float64:
		return int(typed)
	default:
		return 0
	}
}
