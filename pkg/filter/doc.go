// Package filter implements the `--filter` flag of the list commands, such
// as `unifi clients get --filter …`, on top of filt-rs, the filter language
// of Sierra Softworks (https://github.com/SierraSoftworks/filters), run
// through github.com/spechtlabs/filtrs-go.
//
// A filter works on generic records (map[string]any), not on a Go type, so
// every list command can share it. Record turns any JSON-serializable value
// into such a record; the field names of a filter are therefore the JSON
// field names users already see in `--output json`.
//
// # Language
//
// A filter is one filt-rs expression, which a record matches when it
// evaluates to a truthy value:
//
//	type == "WIRELESS" && ssid contains "guest"
//	name startswith "ap-" && uptime < 1d
//	(vlan == 10 || vlan == 20) && !blocked
//	"IoT" in networks.name
//	name like "camera *"
//	connectedAt > ago(1h)
//
// Text comparisons ignore case. filt-rs's own documentation lists every
// operator and built-in function.
//
// # Fields
//
// Field lookup ignores case as well as "-" and "_", so rxBytes, rxbytes,
// rx_bytes and rx-bytes all name the same field. A dotted path descends into
// nested objects: uplink.deviceName == "core-switch". A path that crosses a
// list yields the tuple of the values below it, which `in`, `contains` and
// `like` search. A field the record does not have is null.
//
// Text in a record that is an RFC 3339 timestamp is a datetime, so it
// compares with now(), ago(…) and datetime(…). A time.Duration in a record
// is a duration and compares with 90s, 5m, 1h30m or 7d; Record converts
// through JSON, where a duration is a plain number, so callers put the
// time.Duration back under the field's name.
//
// # Helper functions
//
// unifi-cli adds three functions to filt-rs's built-in ones:
//
//	size("1.5GB")   bytes: B, K/KB, M/MB, G/GB, T/TB and KiB, MiB, GiB, TiB
//	rate("10Mbps")  bits per second: bps, Kbps, Mbps, Gbps, Tbps
//	ip("10.0.0.1")  an IP address that orders by address
//
// rxBytes > size("1.5GB") compares a byte counter with 1.5 billion bytes.
// ip(ip) >= ip("192.168.1.10") keeps 192.168.1.100 and drops 192.168.1.9,
// which a comparison as text gets wrong; use ip() on both sides.
//
// Use Validate to reject fields a command does not know before any record is
// matched; it suggests the closest known field for a typo.
package filter
