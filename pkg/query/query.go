// Package query finds, filters and sorts the things users name on the command
// line: clients, devices and ports. Users refer to them by name, MAC address,
// IP address or ID, in any case and often abbreviated; this package resolves
// such a reference to exactly one object or explains why it cannot.
//
//	query.go    the shared matching rules and errors
//	clients.go  finding, filtering and sorting clients
//	devices.go  finding, filtering and sorting devices
//	ports.go    finding ports of a device
package query

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// maxListed caps how many candidates an error message lists.
const maxListed = 8

// kind describes a sort of object for the errors of resolve: what it is
// called and how its instances are told apart.
type kind struct {
	// noun and plural name the kind, as in "device" and "devices".
	noun   string
	plural string

	// listCommand is the command that lists the kind's objects.
	listCommand string

	// identifiers says what an object of the kind can be referred to by, as
	// in "name, MAC address, IP address or ID".
	identifiers string

	// distinct says what tells two objects with similar names apart, as in
	// "the full name or the MAC address".
	distinct string

	// missing, when set, words the message for a reference that matches
	// nothing.
	missing func(reference string) string
}

// candidate is one object a reference can resolve to.
type candidate struct {
	index int
	name  string
	keys  []string
}

// resolve picks the candidate a reference names. An exact match on any key
// wins; otherwise a unique prefix or substring of the name does.
func resolve(kind kind, reference string, candidates []candidate) (int, humane.Error) {
	wanted := normalize(reference)
	if wanted == "" {
		return -1, humane.New(fmt.Sprintf("No %s was named.", kind.noun),
			fmt.Sprintf("List the %s with `%s`.", kind.plural, kind.listCommand))
	}

	for _, matches := range [][]candidate{exactMatches(candidates, wanted), partialMatches(candidates, wanted)} {
		switch len(matches) {
		case 0:
		case 1:
			return matches[0].index, nil
		default:
			return -1, ambiguous(kind, reference, matches)
		}
	}

	message := fmt.Sprintf("No %s matches %q.", kind.noun, reference)
	if kind.missing != nil {
		message = kind.missing(reference)
	}

	return -1, humane.New(message,
		fmt.Sprintf("List the %s with `%s`.", kind.plural, kind.listCommand),
		fmt.Sprintf("Refer to it by %s.", kind.identifiers))
}

// exactMatches returns the candidates one of whose keys is the reference.
func exactMatches(candidates []candidate, wanted string) []candidate {
	matches := []candidate{}

	for _, item := range candidates {
		for _, key := range item.keys {
			if key != "" && normalize(key) == wanted {
				matches = append(matches, item)

				break
			}
		}
	}

	return matches
}

// partialMatches returns the candidates whose name contains the reference.
func partialMatches(candidates []candidate, wanted string) []candidate {
	matches := []candidate{}

	for _, item := range candidates {
		if strings.Contains(normalize(item.name), wanted) {
			matches = append(matches, item)
		}
	}

	return matches
}

// ambiguous explains that a reference matches several objects.
func ambiguous(kind kind, reference string, matches []candidate) humane.Error {
	names := make([]string, 0, maxListed)

	for index, match := range matches {
		if index == maxListed {
			names = append(names, fmt.Sprintf("and %d more", len(matches)-maxListed))
			break
		}

		names = append(names, match.name)
	}

	return humane.New(fmt.Sprintf("%q matches %d %s.", reference, len(matches), kind.plural),
		fmt.Sprintf("Use %s to pick one.", kind.distinct),
		fmt.Sprintf("Matches: %s.", strings.Join(names, ", ")))
}

// normalize prepares a name or address for comparison: lowercase and without
// surrounding space. A MAC address is brought into one notation, so that
// aa:bb:cc:dd:ee:ff, AA-BB-CC-DD-EE-FF, aabb.ccdd.eeff and aabbccddeeff all
// name the same device.
func normalize(value string) string {
	lowered := strings.ToLower(strings.TrimSpace(value))

	if mac, isMAC := canonicalMAC(lowered); isMAC {
		return mac
	}

	return lowered
}

// The shapes a MAC address is written in.
const (
	// macDigits is the number of hex digits of a MAC address.
	macDigits = 12

	// pairedLength is the length of aa:bb:cc:dd:ee:ff and aa-bb-cc-dd-ee-ff.
	pairedLength = 17

	// dottedLength is the length of Cisco's aabb.ccdd.eeff.
	dottedLength = 14

	hexDigits = "0123456789abcdef"
)

// canonicalMAC returns a lowercase MAC address in colon notation. It accepts
// pairs separated by colons or dashes, Cisco's three dotted groups of four,
// and twelve bare hex digits; the separators have to be all of one kind and
// in the right places.
func canonicalMAC(value string) (string, bool) {
	separator, group, shaped := macShape(value)
	if !shaped {
		return "", false
	}

	digits := make([]byte, 0, macDigits)

	for index := range len(value) {
		character := value[index]
		atSeparator := group > 0 && index%(group+1) == group

		switch {
		case atSeparator && character != separator:
			return "", false
		case atSeparator:
		case strings.IndexByte(hexDigits, character) < 0:
			return "", false
		default:
			digits = append(digits, character)
		}
	}

	if len(digits) != macDigits {
		return "", false
	}

	canonical := make([]byte, 0, pairedLength)

	for index, digit := range digits {
		if index > 0 && index%2 == 0 {
			canonical = append(canonical, ':')
		}

		canonical = append(canonical, digit)
	}

	return string(canonical), true
}

// macShape tells from the length of a value which notation of a MAC address
// it could be: the separator between its groups of hex digits and the size
// of a group. Bare digits have no groups.
func macShape(value string) (separator byte, group int, shaped bool) {
	switch len(value) {
	case macDigits:
		return 0, 0, true
	case pairedLength:
		if value[2] == ':' || value[2] == '-' {
			return value[2], 2, true
		}
	case dottedLength:
		return '.', 4, true
	}

	return 0, 0, false
}
