// Package filter implements the small filter language behind
// `unifi clients get --filter …`, `unifi devices get --filter …` and
// `unifi events get --filter …`.
//
// A filter works on generic records (map[string]any), not on a Go type, so
// every list command can share it. Record turns any JSON-serializable value
// into such a record; the field names of a filter are therefore the JSON
// field names users already see in `--output json`.
//
// # Grammar
//
//	expression = term { separator term }
//	separator  = "," | "&&"
//	term       = field operator value | free-text
//	field      = name { "." name }            (letters, digits, "_" and "-")
//	value      = bare text | "quoted" | 'quoted'
//	free-text  = bare text | "quoted" | 'quoted'
//
// All terms must match (logical AND); there is no OR. Space around terms,
// fields, operators and values is ignored. An empty expression matches every
// record.
//
// # Operators
//
//	=  ==   equal: case-insensitive for text, numeric when both sides are numbers
//	!=      not equal
//	~       contains (case-insensitive substring)
//	!~      does not contain
//	^=      starts with (case-insensitive prefix)
//	<  <=   less than, less than or equal
//	>  >=   greater than, greater than or equal
//
// # Values
//
// Quote a value with single or double quotes when it contains a separator,
// an operator character or leading and trailing space: name="Living Room, TV".
// There are no escape sequences; use the other kind of quote to embed one.
// A quote character only opens a quoted value at the start of a value, so an
// apostrophe inside bare text needs no care: name~Cedi's.
//
// Comparison operators and equality understand numbers with a unit:
//
//	plain numbers   42, -3.5, 1e6
//	decimal sizes   10K, 10M, 10G, 10T, 10KB, 10MB, 1.5GB, 2TB  (powers of 1000)
//	binary sizes    10KiB, 10MiB, 1.5GiB, 2TiB                  (powers of 1024)
//	rates           100bps, 100Kbps, 100Mbps, 1Gbps             (bits per second)
//	percent         95%
//	durations       90s, 5min, 2h, 1h30m, 7d, 2w
//
// Units are case-insensitive, except that duration units are lowercase.
// Every unit names what it measures, with one exception: a bare lowercase
// "m" after a single number (5m) is ambiguous. The field decides how it is
// read, never its spelling:
//
//   - on a field of plain numbers, such as a byte counter or a rate, 5m is
//     five million, like 5M;
//   - on a duration field (a time.Duration in the record, or text such as
//     "1h30m0s") 5m is five minutes, like 5min;
//   - on a field whose type nothing tells, Check rejects an ordering
//     comparison with 5m and asks for a spelling no field can misread:
//     5MB, 5Mbps, 5M or 5min.
//
// Inside a compound duration the "m" is not ambiguous: 1h30m is ninety
// minutes. Units that measure different things never compare: a duration
// field does not order against a size or rate, and Check rejects a duration
// compared with a field of plain numbers (rxBytes>2h) and the reverse
// (uptime>5MB).
//
// A duration field has to be a time.Duration in the record for all of this
// to hold. Record converts through JSON, where a duration is a plain number
// of nanoseconds; callers put the time.Duration back under the field's name
// (see Check). Against such a plain number a duration value still compares
// in nanoseconds, so uptime>2h works either way, but a bare 5m reads as
// five million. A record value that is text, such as "1h30m0s" or "10MB",
// is parsed like a value of the filter language before it is compared.
//
// Ordering operators compare IP addresses by value when both sides are
// addresses: ip>=192.168.1.10 keeps 192.168.1.100 and drops 192.168.1.9,
// which a comparison as text would get wrong. IPv4 sorts before IPv6, and an
// IPv4-mapped IPv6 address compares as the IPv4 address it carries.
//
// Parse and Validate accept every well-formed term over known fields. Check
// goes further with a sample record and rejects terms that can never match
// what was meant: a bare empty value (`name=`, write `name=""`) and an
// ordering comparison of a numeric field with a word (`signalDbm<loud`).
//
// When neither side of a comparison is a number, the two are compared as
// case-insensitive text. RFC 3339 timestamps order correctly that way:
// connectedAt>=2026-11-30T08:00:00Z.
//
// # Fields
//
// Field lookup ignores case as well as "-" and "_", so rxBytes, rxbytes,
// rx_bytes and rx-bytes all name the same field. A dotted path descends into
// nested objects: uplink.deviceName=core-switch. When a path crosses a list,
// the term matches if any element matches; the negated operators (!=, !~)
// match if no element does. A field the record does not have behaves like an
// empty text: name= matches it, name!=x matches it, comparisons do not.
//
// # Free text
//
// A term without an operator is free text. It matches a record when any text
// field, at any depth, contains it (case-insensitive): `iphone` finds a
// client whose name, hostname or vendor mentions "iphone".
//
// # Examples
//
//	type=WIRELESS,ssid~guest
//	name^=ap- && uptime<1d
//	rxBytes>=1.5GB, vlan!=10
//	"living room"
//
// Use Validate to reject fields a command does not know before any record is
// matched; it suggests the closest known field for a typo.
package filter
