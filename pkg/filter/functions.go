package filter

import (
	"encoding/hex"
	"net/netip"
	"strconv"
	"strings"

	filtrs "github.com/spechtlabs/filtrs-go"
)

// The helper functions unifi-cli adds to filt-rs's built-in ones.
const (
	functionSize = "size"
	functionRate = "rate"
	functionIP   = "ip"
)

// functions returns the helpers unifi-cli adds to the filter language:
//
//	size("1.5GB")   a size in bytes: B, K/KB, M/MB, G/GB, T/TB (powers of
//	                1000) and KiB, MiB, GiB, TiB (powers of 1024)
//	rate("10Mbps")  a rate in bits per second: bps, Kbps, Mbps, Gbps, Tbps
//	ip("10.0.0.1")  an IP address in a form that orders by address
//
// Each returns null for an argument it cannot read, and a number passes
// size and rate unchanged.
func functions() []filtrs.Function {
	return []filtrs.Function{
		filtrs.NewFunction(functionSize, 1, func(args []any) any { return scaled(args[0], sizeFactor) }),
		filtrs.NewFunction(functionRate, 1, func(args []any) any { return scaled(args[0], rateFactor) }),
		filtrs.NewFunction(functionIP, 1, func(args []any) any { return addressKey(args[0]) }),
	}
}

// sizeFactor returns the number of bytes of a lowercase size unit.
func sizeFactor(unit string) (float64, bool) {
	switch unit {
	case "", "b":
		return 1, true
	case "k", "kb":
		return 1e3, true
	case "m", "mb":
		return 1e6, true
	case "g", "gb":
		return 1e9, true
	case "t", "tb":
		return 1e12, true
	case "kib":
		return 1 << 10, true
	case "mib":
		return 1 << 20, true
	case "gib":
		return 1 << 30, true
	case "tib":
		return 1 << 40, true
	}

	return 0, false
}

// rateFactor returns the bits per second of a lowercase rate unit.
func rateFactor(unit string) (float64, bool) {
	switch unit {
	case "", "bps":
		return 1, true
	case "k", "kbps":
		return 1e3, true
	case "m", "mbps":
		return 1e6, true
	case "g", "gbps":
		return 1e9, true
	case "t", "tbps":
		return 1e12, true
	}

	return 0, false
}

// scaled reads a number with a unit, such as "1.5GB", into the base unit
// the factor table measures in. A number is returned unchanged; anything
// else, and an unknown unit, is null.
func scaled(argument any, factor func(unit string) (float64, bool)) any {
	switch typed := argument.(type) {
	case float64:
		return typed
	case string:
		text := strings.TrimSpace(typed)
		digits := len(text) - len(strings.TrimLeft(text, "+-.0123456789"))

		number, parseErr := strconv.ParseFloat(text[:digits], 64)
		if parseErr != nil {
			return nil
		}

		multiplier, known := factor(strings.ToLower(strings.TrimSpace(text[digits:])))
		if !known {
			return nil
		}

		return number * multiplier
	}

	return nil
}

// addressKey returns an IP address as text that orders like the address:
// "4" and eight hex digits for IPv4, "6" and thirty-two for IPv6, so IPv4
// sorts before IPv6. An IPv4-mapped IPv6 address reads as the IPv4 address
// it carries. Anything that is not an address is null.
func addressKey(argument any) any {
	text, isText := argument.(string)
	if !isText {
		return nil
	}

	address, parseErr := netip.ParseAddr(strings.TrimSpace(text))
	if parseErr != nil {
		return nil
	}

	address = address.Unmap()
	if address.Is4() {
		octets := address.As4()

		return "4" + hex.EncodeToString(octets[:])
	}

	octets := address.As16()

	return "6" + hex.EncodeToString(octets[:])
}
