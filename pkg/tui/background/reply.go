package background

import (
	"bytes"
	"strconv"
	"strings"
)

// The pieces of the replies.
const (
	escape     = 0x1b
	bell       = 0x07
	colorStart = "\x1b]11;"
	attrStart  = "\x1b[?"
	attrEnd    = 'c'

	// maxReply bounds what is read while waiting for the replies, so that a
	// terminal that sends something else cannot make the query read on.
	maxReply = 256

	// darkBelow is the relative luminance below which a background is dark.
	darkBelow = 0.5
)

// reply collects what the terminal sends after the request.
type reply struct {
	data []byte
}

// add appends one byte of input.
func (received *reply) add(value byte) {
	received.data = append(received.data, value)
}

// complete reports whether nothing more is expected: the device attributes
// arrived, which every terminal sends last, or the input is not a reply.
func (received *reply) complete() bool {
	_, _, found := received.attributes()

	return found || len(received.data) >= maxReply
}

// attributes locates the device attributes reply, "ESC [ ? … c".
func (received *reply) attributes() (start, end int, found bool) {
	start = bytes.Index(received.data, []byte(attrStart))
	if start < 0 {
		return 0, 0, false
	}

	for index := start + len(attrStart); index < len(received.data); index++ {
		char := received.data[index]

		switch {
		case char == attrEnd:
			return start, index + 1, true
		case char != ';' && (char < '0' || char > '9'):
			return 0, 0, false
		}
	}

	return 0, 0, false
}

// color locates the background color reply, "ESC ] 11 ; <color>" ended by
// BEL or by ESC \, and returns the color.
func (received *reply) color() (start, end int, color string, found bool) {
	start = bytes.Index(received.data, []byte(colorStart))
	if start < 0 {
		return 0, 0, "", false
	}

	body := start + len(colorStart)

	for index := body; index < len(received.data); index++ {
		switch {
		case received.data[index] == bell:
			return start, index + 1, string(received.data[body:index]), true
		case received.data[index] == escape && index+1 < len(received.data) && received.data[index+1] == '\\':
			return start, index + 2, string(received.data[body:index]), true
		}
	}

	return 0, 0, "", false
}

// typed returns the input that is not part of a reply: what the user typed
// while the query was running. An unfinished reply is not typed input and is
// dropped.
func (received *reply) typed() []byte {
	rest := append([]byte(nil), received.data...)

	// Cut the later span first so that the earlier offsets stay valid.
	if start, end, found := received.attributes(); found {
		rest = append(rest[:start], rest[end:]...)
	}

	if start, end, _, found := (&reply{data: rest}).color(); found {
		rest = append(rest[:start], rest[end:]...)
	}

	if unfinished := bytes.IndexByte(rest, escape); unfinished >= 0 {
		rest = rest[:unfinished]
	}

	return rest
}

// dark reports whether the answered color is dark, and whether there was an
// answer with a color in it.
func (received *reply) dark() (dark, answered bool) {
	_, _, color, found := received.color()
	if !found {
		return false, false
	}

	luminance, parsed := luminance(color)
	if !parsed {
		return false, false
	}

	return luminance < darkBelow, true
}

// luminance computes the relative luminance (0 black, 1 white) of an X11
// color specification as terminals send it: "rgb:RRRR/GGGG/BBBB" with one to
// four hex digits per channel, or "rgba:…" with an alpha channel that is
// ignored.
func luminance(color string) (float64, bool) {
	_, channels, isRGB := strings.Cut(color, ":")
	if !isRGB || !strings.HasPrefix(color, "rgb") {
		return 0, false
	}

	parts := strings.Split(channels, "/")
	if len(parts) < 3 {
		return 0, false
	}

	weights := []float64{0.2126, 0.7152, 0.0722}
	sum := 0.0

	for index, weight := range weights {
		digits := parts[index]
		if len(digits) == 0 || len(digits) > 4 {
			return 0, false
		}

		value, parseErr := strconv.ParseUint(digits, 16, 16)
		if parseErr != nil {
			return 0, false
		}

		// A channel of n digits ranges from 0 to 16^n - 1.
		sum += weight * float64(value) / float64((uint64(1)<<(4*len(digits)))-1)
	}

	return sum, true
}
