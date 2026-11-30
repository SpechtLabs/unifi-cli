package filter

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// unitKind tells what the unit of a quantity measures.
type unitKind int

// The kinds of quantity the filter language tells apart.
const (
	// kindPlain is a number without a unit.
	kindPlain unitKind = iota

	// kindScaled is a number with a size, rate, percent or SI unit.
	kindScaled

	// kindDuration is a span of time, held in nanoseconds.
	kindDuration

	// kindAmbiguous is a number followed by a bare lowercase "m", which is
	// mega on a number and minutes on a duration.
	kindAmbiguous
)

// ambiguousUnit is the one unit whose meaning depends on the field.
const ambiguousUnit = "m"

// quantity is a parsed number with what its unit measures.
type quantity struct {
	// value is the number in base units: bytes, bits per second, a plain
	// count, or nanoseconds for a duration. For an ambiguous quantity it is
	// the reading as mega.
	value float64

	// minutes is the reading of an ambiguous quantity as minutes, in
	// nanoseconds.
	minutes float64

	// kind tells what the unit measures.
	kind unitKind
}

// scaleFactor returns the multiplier of a lowercase size, rate, percent or
// SI unit. Sizes are in bytes and rates in bits per second, matching the
// *Bytes and *Bps fields of the API types.
func scaleFactor(unit string) (float64, bool) {
	switch unit {
	case "%", "b", "bps":
		return 1, true
	case "k", "kb", "kbps":
		return 1e3, true
	case "m", "mb", "mbps":
		return 1e6, true
	case "g", "gb", "gbps":
		return 1e9, true
	case "t", "tb", "tbps":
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

// durationFactor returns the length of a duration unit in nanoseconds.
// Units are case-sensitive, like Go's; "min" is the spelling of minutes
// that cannot be mistaken for mega, and inMix admits the bare "m" of a
// compound such as 1h30m.
func durationFactor(unit string, inMix bool) (float64, bool) {
	switch unit {
	case "ns":
		return float64(time.Nanosecond), true
	case "us", "µs", "μs":
		return float64(time.Microsecond), true
	case "ms":
		return float64(time.Millisecond), true
	case "s":
		return float64(time.Second), true
	case "min":
		return float64(time.Minute), true
	case "h":
		return float64(time.Hour), true
	case "d":
		return float64(24 * time.Hour), true
	case "w":
		return float64(7 * 24 * time.Hour), true
	case ambiguousUnit:
		return float64(time.Minute), inMix
	}

	return 0, false
}

// parseQuantity reads a plain number, a number with a size or rate unit, or
// a duration such as "90s", "5min", "1h30m", "7d" or "2w". It reports false
// for everything else without allocating, because it runs on text values of
// records.
func parseQuantity(text string) (quantity, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return quantity{}, false
	}

	number, unit, rest, found := nextPart(text, true)
	if !found {
		return quantity{}, false
	}

	if rest == "" {
		return single(number, unit)
	}

	return compound(number, unit, rest)
}

// single builds the quantity of one number with one unit.
func single(number float64, unit string) (quantity, bool) {
	if unit == "" {
		return quantity{value: number, kind: kindPlain}, true
	}

	if unit == ambiguousUnit {
		return quantity{value: number * 1e6, minutes: number * float64(time.Minute), kind: kindAmbiguous}, true
	}

	if factor, known := durationFactor(unit, false); known {
		return quantity{value: number * factor, kind: kindDuration}, true
	}

	if factor, known := scaleFactorFold(unit); known {
		return quantity{value: number * factor, kind: kindScaled}, true
	}

	return quantity{}, false
}

// compound builds a duration written as several parts, such as 1h30m.
func compound(number float64, unit string, rest string) (quantity, bool) {
	total := 0.0

	for {
		factor, known := durationFactor(unit, true)
		if !known {
			return quantity{}, false
		}

		total += number * factor

		if rest == "" {
			return quantity{value: total, kind: kindDuration}, true
		}

		var found bool

		number, unit, rest, found = nextPart(rest, false)
		if !found {
			return quantity{}, false
		}
	}
}

// nextPart cuts a number and the unit that follows it off the front of the
// text. Only the first part of a quantity may carry a sign.
func nextPart(text string, signed bool) (number float64, unit string, rest string, found bool) {
	digits := numberLength(text, signed)
	if digits == 0 {
		return 0, "", "", false
	}

	number, parseErr := strconv.ParseFloat(text[:digits], 64)
	if parseErr != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, "", "", false
	}

	end := digits
	for end < len(text) && !startsNumber(text[end]) {
		end++
	}

	return number, strings.TrimSpace(text[digits:end]), text[end:], true
}

// startsNumber reports whether a byte can begin the next number of a
// compound quantity.
func startsNumber(character byte) bool {
	return character == '.' || character == '+' || character == '-' || isDigit(character)
}

// isDigit reports whether a byte is a decimal digit.
func isDigit(character byte) bool {
	return character >= '0' && character <= '9'
}

// numberLength returns how many leading bytes of the text form a decimal
// number with at least one digit: an optional sign, digits with an optional
// fraction, and an exponent when digits follow its marker.
func numberLength(text string, signed bool) int {
	position := 0
	if signed && position < len(text) && (text[position] == '+' || text[position] == '-') {
		position++
	}

	whole := digitRun(text, position)
	position += whole

	fraction := 0
	if position < len(text) && text[position] == '.' {
		fraction = digitRun(text, position+1)
		position += 1 + fraction
	}

	if whole+fraction == 0 {
		return 0
	}

	return position + exponentLength(text[position:])
}

// digitRun counts the decimal digits of the text from a position on.
func digitRun(text string, from int) int {
	position := from
	for position < len(text) && isDigit(text[position]) {
		position++
	}

	return position - from
}

// exponentLength returns the length of an exponent such as "e6" or "E-3" at
// the start of the text, and zero when the marker is not followed by digits.
func exponentLength(text string) int {
	if text == "" || (text[0] != 'e' && text[0] != 'E') {
		return 0
	}

	position := 1
	if position < len(text) && (text[position] == '+' || text[position] == '-') {
		position++
	}

	digits := digitRun(text, position)
	if digits == 0 {
		return 0
	}

	return position + digits
}

// maxUnitLength is the length of the longest size or rate unit, "kbps".
const maxUnitLength = 4

// scaleFactorFold is scaleFactor for a unit in any case. It lowercases into
// a buffer on the stack, so reading "10MB" allocates nothing.
func scaleFactorFold(unit string) (float64, bool) {
	if len(unit) > maxUnitLength {
		return 0, false
	}

	buffer := [maxUnitLength]byte{}
	for index := 0; index < len(unit); index++ {
		buffer[index] = lowerByte(unit[index])
	}

	return scaleFactor(string(buffer[:len(unit)]))
}

// quantityOf returns a record value as a quantity: a time.Duration is a
// duration, every other number is plain, and text is read like a value of
// the filter language.
func quantityOf(leaf any) (quantity, bool) {
	switch typed := leaf.(type) {
	case float64:
		return quantity{value: typed, kind: kindPlain}, true
	case time.Duration:
		return quantity{value: float64(typed), kind: kindDuration}, true
	case string:
		return parseQuantity(typed)
	case float32:
		return quantity{value: float64(typed), kind: kindPlain}, true
	case int:
		return quantity{value: float64(typed), kind: kindPlain}, true
	case int64:
		return quantity{value: float64(typed), kind: kindPlain}, true
	case json.Number:
		number, parseErr := typed.Float64()

		return quantity{value: number, kind: kindPlain}, parseErr == nil
	}

	return quantity{}, false
}

// comparable returns the two numbers to compare for a record value and a
// filter value, and false when their units do not measure the same thing.
//
// The record value decides how an ambiguous filter value is read: minutes
// against a duration, mega against everything else. A size or rate never
// compares with a duration. A duration compares with a plain number in
// nanoseconds, the JSON form of a time.Duration.
func comparable(leaf quantity, wanted quantity) (left float64, right float64, compatible bool) {
	switch leaf.kind {
	case kindDuration:
		if wanted.kind == kindScaled {
			return 0, 0, false
		}

		if wanted.kind == kindAmbiguous {
			return leaf.value, wanted.minutes, true
		}

		return leaf.value, wanted.value, true
	case kindAmbiguous:
		if wanted.kind == kindDuration {
			return leaf.minutes, wanted.value, true
		}

		return leaf.value, wanted.value, true
	case kindScaled:
		return leaf.value, wanted.value, wanted.kind != kindDuration
	case kindPlain:
	}

	return leaf.value, wanted.value, true
}

// textOf returns a record value as text for the text operators. A missing
// value is the empty text.
func textOf(leaf any) string {
	switch typed := leaf.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	}

	return fmt.Sprint(leaf)
}
