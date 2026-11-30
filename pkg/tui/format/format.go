// Package format holds the pure formatting helpers every view and command
// shares: byte counts, link rates, durations, signal strengths, and the
// width-aware text helpers components lay out with.
//
//	format.go  numbers, units, durations and identifiers
//	text.go    width-aware truncation, padding and clamping of terminal text
package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Placeholder is the text shown instead of a value that is unknown.
const Placeholder = "-"

// byteBase is the base of byte units: decimal, like the UniFi console and
// like the rates, so that 1 GB is what 8 Gbit carry.
const byteBase = 1000

// rateBase is the base of link rate units.
const rateBase = 1000

// justNow is the age below which Since reports "just now".
const justNow = 10 * time.Second

// day is the length of a day.
const day = 24 * time.Hour

// Bytes formats a byte count the way the UniFi console does: in decimal
// units with the SI labels B, kB, MB, GB, TB and PB, as in "1.2 GB" for
// 1,200,000,000 bytes.
func Bytes(count int64) string {
	return scaled(count, byteBase, []string{"B", "kB", "MB", "GB", "TB", "PB"})
}

// Rate formats a rate in bits per second, as in "847 Mbps" or "1.2 Gbps".
func Rate(bitsPerSecond int64) string {
	return scaled(bitsPerSecond, rateBase, []string{"bps", "kbps", "Mbps", "Gbps", "Tbps"})
}

// scaled formats a count in the largest unit that keeps the number below
// base, with one decimal below 100 and none above.
func scaled(count int64, base float64, units []string) string {
	sign := ""
	value := float64(count)

	if count < 0 {
		sign = "-"
		value = -value
	}

	unit := 0
	for unit < len(units)-1 && rounded(value) >= base {
		value /= base
		unit++
	}

	if unit == 0 {
		return sign + strconv.FormatFloat(value, 'f', 0, 64) + " " + units[unit]
	}

	return sign + number(value) + " " + units[unit]
}

// rounded returns value as it will be displayed, so a value that rounds up
// to the next unit is promoted to it.
func rounded(value float64) float64 {
	if value >= 100 {
		return math.Round(value)
	}

	return math.Round(value*10) / 10
}

// number formats a value with one decimal below 100 and none above,
// dropping a trailing ".0".
func number(value float64) string {
	if value >= 100 {
		return strconv.FormatFloat(value, 'f', 0, 64)
	}

	return strings.TrimSuffix(strconv.FormatFloat(value, 'f', 1, 64), ".0")
}

// Duration formats a duration compactly with at most two units, as in
// "3d 4h", "4h 12m", "12m" or "45s". Negative durations format as "0s".
func Duration(duration time.Duration) string {
	if duration < time.Second {
		return "0s"
	}

	days := int64(duration / day)
	hours := int64(duration % day / time.Hour)
	minutes := int64(duration % time.Hour / time.Minute)
	seconds := int64(duration % time.Minute / time.Second)

	switch {
	case days > 0:
		return pair(days, "d", hours, "h")
	case hours > 0:
		return pair(hours, "h", minutes, "m")
	case minutes > 0:
		return strconv.FormatInt(minutes, 10) + "m"
	}

	return strconv.FormatInt(seconds, 10) + "s"
}

// pair joins a major and a minor unit, omitting a zero minor.
func pair(major int64, majorUnit string, minor int64, minorUnit string) string {
	if minor == 0 {
		return strconv.FormatInt(major, 10) + majorUnit
	}

	return strconv.FormatInt(major, 10) + majorUnit + " " + strconv.FormatInt(minor, 10) + minorUnit
}

// Since formats how long ago moment was, seen from now, in a single unit:
// "just now", "5m ago", "3h ago", "2d ago". The zero time formats as
// "never".
func Since(now, moment time.Time) string {
	if moment.IsZero() {
		return "never"
	}

	age := now.Sub(moment)

	switch {
	case age < justNow:
		return "just now"
	case age < time.Minute:
		return strconv.FormatInt(int64(age/time.Second), 10) + "s ago"
	case age < time.Hour:
		return strconv.FormatInt(int64(age/time.Minute), 10) + "m ago"
	case age < day:
		return strconv.FormatInt(int64(age/time.Hour), 10) + "h ago"
	}

	return strconv.FormatInt(int64(age/day), 10) + "d ago"
}

// Percent formats a percentage given as 0..100: whole numbers from 10 up,
// one decimal below, as in "42%" or "2.5%".
func Percent(percent float64) string {
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return Placeholder
	}

	if math.Abs(percent) >= 10 {
		return strconv.FormatFloat(percent, 'f', 0, 64) + "%"
	}

	return strings.TrimSuffix(strconv.FormatFloat(percent, 'f', 1, 64), ".0") + "%"
}

// Speed formats an Ethernet link speed given in Mbps the way port labels
// do: "100 FE", "1 GbE", "2.5 GbE", "10 GbE". Zero or less formats as the
// placeholder.
func Speed(mbps int) string {
	switch {
	case mbps <= 0:
		return Placeholder
	case mbps == 100:
		return "100 FE"
	case mbps < 1000:
		return strconv.Itoa(mbps) + " Mbps"
	}

	return strconv.FormatFloat(float64(mbps)/1000, 'f', -1, 64) + " GbE"
}

// Signal formats a received signal strength, as in "-54 dBm". Zero, which
// controllers report for wired clients, formats as the placeholder.
func Signal(dbm int) string {
	if dbm == 0 {
		return Placeholder
	}

	return strconv.Itoa(dbm) + " dBm"
}

// Bool formats a boolean as "yes" or "no".
func Bool(value bool) string {
	if value {
		return "yes"
	}

	return "no"
}

// Count formats an integer with thousands separators, as in "12,847".
func Count(count int64) string {
	digits := strconv.FormatInt(count, 10)
	sign := ""

	if count < 0 {
		sign, digits = "-", digits[1:]
	}

	var grouped strings.Builder

	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			grouped.WriteByte(',')
		}

		grouped.WriteRune(digit)
	}

	return sign + grouped.String()
}

// MAC normalizes a MAC address to lower-case, colon-separated form
// ("aa:bb:cc:dd:ee:ff"). It accepts colons, dashes, dots or no separators.
// Text that is not a MAC address is returned trimmed but otherwise
// unchanged.
func MAC(address string) string {
	trimmed := strings.TrimSpace(address)
	digits := make([]byte, 0, 12)

	for index := range len(trimmed) {
		char := trimmed[index]

		switch {
		case char == ':' || char == '-' || char == '.':
			continue
		case isHex(char):
			digits = append(digits, lower(char))
		default:
			return trimmed
		}
	}

	if len(digits) != 12 {
		return trimmed
	}

	return fmt.Sprintf("%s:%s:%s:%s:%s:%s", digits[0:2], digits[2:4], digits[4:6], digits[6:8], digits[8:10], digits[10:12])
}

// isHex reports whether char is a hexadecimal digit.
func isHex(char byte) bool {
	return (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')
}

// lower returns the lower-case form of an ASCII letter.
func lower(char byte) byte {
	if char >= 'A' && char <= 'Z' {
		return char + ('a' - 'A')
	}

	return char
}

// timestampLayout is how Timestamp writes a point in time.
const timestampLayout = "2006-01-02 15:04:05"

// OrPlaceholder returns the value, or the placeholder for an empty one.
func OrPlaceholder(value string) string {
	if value == "" {
		return Placeholder
	}

	return value
}

// Plural counts things in words, as in "1 device" or "3 devices". English
// plurals are irregular, so the caller supplies both forms:
// Plural(2, "policy", "policies").
func Plural(count int, singular, plural string) string {
	if count == 1 || count == -1 {
		return strconv.Itoa(count) + " " + singular
	}

	return strconv.Itoa(count) + " " + plural
}

// Sentence upper-cases the first letter of a text and leaves the rest as it
// is, so that a phrase such as `port 5 "NAS"` can start a sentence.
func Sentence(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 || first == utf8.RuneError {
		return text
	}

	return string(unicode.ToUpper(first)) + text[size:]
}

// Timestamp writes a point in time as "2006-01-02 15:04:05" in the given
// location; a nil location keeps the time's own. The zero time formats as
// the placeholder.
func Timestamp(moment time.Time, location *time.Location) string {
	if moment.IsZero() {
		return Placeholder
	}

	if location != nil {
		moment = moment.In(location)
	}

	return moment.Format(timestampLayout)
}

// List joins names for a sentence: "A", "A and B", "A, B and C".
func List(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}

	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
