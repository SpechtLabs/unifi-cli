package filter

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// The lengths of the duration units time.ParseDuration does not know.
const (
	day  = 24 * time.Hour
	week = 7 * day
)

// numberCharacters are the characters the numeric part of a quantity is made
// of.
const numberCharacters = "+-.0123456789"

// unitFactors maps the lowercase unit of a quantity to its multiplier.
// Sizes are in bytes and rates in bits per second, matching the *Bytes and
// *Bps fields of the API types.
var unitFactors = map[string]float64{
	"":     1,
	"%":    1,
	"b":    1,
	"k":    1e3,
	"m":    1e6,
	"g":    1e9,
	"t":    1e12,
	"kb":   1e3,
	"mb":   1e6,
	"gb":   1e9,
	"tb":   1e12,
	"kib":  1 << 10,
	"mib":  1 << 20,
	"gib":  1 << 30,
	"tib":  1 << 40,
	"bps":  1,
	"kbps": 1e3,
	"mbps": 1e6,
	"gbps": 1e9,
	"tbps": 1e12,
}

// parseQuantity reads a number, a duration, or a number with a size or rate
// unit. Durations are returned in nanoseconds.
func parseQuantity(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	if text == "" || !strings.ContainsAny(text[:1], numberCharacters) {
		return 0, false
	}

	if duration, isDuration := parseDuration(text); isDuration {
		return duration, true
	}

	digits := len(text) - len(strings.TrimLeft(text, numberCharacters+"eE"))
	if number, isNumber := parseFloat(text[:digits]); isNumber {
		return scale(number, text[digits:])
	}

	// An exponent marker was taken for part of the number, as in "5EB";
	// retry without it.
	digits = len(text) - len(strings.TrimLeft(text, numberCharacters))

	number, isNumber := parseFloat(text[:digits])
	if !isNumber {
		return 0, false
	}

	return scale(number, text[digits:])
}

// scale multiplies a number by the factor of its unit.
func scale(number float64, unit string) (float64, bool) {
	factor, known := unitFactors[strings.ToLower(strings.TrimSpace(unit))]
	if !known {
		return 0, false
	}

	return number * factor, true
}

// parseFloat reads a finite decimal number.
func parseFloat(text string) (float64, bool) {
	number, parseErr := strconv.ParseFloat(text, 64)
	if parseErr != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}

	return number, true
}

// parseDuration reads a duration such as "90s", "1h30m", "7d" or "2w" and
// returns it in nanoseconds. A bare number is not a duration.
func parseDuration(text string) (float64, bool) {
	if duration, parseErr := time.ParseDuration(text); parseErr == nil && text != "0" {
		return float64(duration), true
	}

	for suffix, unit := range map[string]time.Duration{"d": day, "w": week} {
		count, hasSuffix := strings.CutSuffix(text, suffix)
		if !hasSuffix {
			continue
		}

		if number, isNumber := parseFloat(count); isNumber {
			return number * float64(unit), true
		}
	}

	return 0, false
}

// numberOf returns a record value as a number: numeric JSON values directly,
// text when it reads as a quantity.
func numberOf(leaf any) (float64, bool) {
	switch typed := leaf.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case time.Duration:
		return float64(typed), true
	case json.Number:
		return parseFloat(typed.String())
	case string:
		return parseQuantity(typed)
	}

	return 0, false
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
