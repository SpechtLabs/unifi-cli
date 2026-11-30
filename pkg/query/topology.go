package query

import (
	"cmp"
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// UplinkDepth returns how many devices lie between a device and the top of
// the network: zero for the gateway and for devices without a known uplink,
// one for what hangs directly on the gateway, and so on. site lists every
// device of the site, which the chain of uplinks is followed through.
func UplinkDepth(site []api.Device, device api.Device) int {
	byMAC := make(map[string]api.Device, len(site))
	for _, candidate := range site {
		byMAC[normalize(candidate.MAC)] = candidate
	}

	depth := 0
	current := device

	// A chain cannot be longer than the site has devices; the bound also
	// ends a loop in inconsistent data.
	for range site {
		if current.Uplink == nil || current.Uplink.DeviceMAC == "" {
			break
		}

		upstream, known := byMAC[normalize(current.Uplink.DeviceMAC)]
		if !known {
			break
		}

		depth++
		current = upstream
	}

	return depth
}

// SortLeafFirst orders devices so that work which reboots them can go
// through the list without cutting off a device that is still to come: the
// deepest devices first, the gateway last, and by name among devices of the
// same depth. site lists every device of the site.
func SortLeafFirst(devices, site []api.Device) {
	depths := make(map[string]int, len(devices))
	for _, device := range devices {
		depths[device.MAC] = UplinkDepth(site, device)
	}

	slices.SortStableFunc(devices, func(left, right api.Device) int {
		return cmp.Or(
			cmp.Compare(depths[right.MAC], depths[left.MAC]),
			cmp.Compare(typeRank(right.Type), typeRank(left.Type)),
			strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)),
		)
	})
}
