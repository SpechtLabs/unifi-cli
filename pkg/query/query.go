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

// candidate is one object a reference can resolve to.
type candidate struct {
	index int
	name  string
	keys  []string
}

// resolve picks the candidate a reference names. An exact match on any key
// wins; otherwise a unique prefix or substring of the name does.
func resolve(kind, listCommand, reference string, candidates []candidate) (int, humane.Error) {
	wanted := normalize(reference)
	if wanted == "" {
		return -1, humane.New(fmt.Sprintf("No %s was named.", kind),
			fmt.Sprintf("List them with `%s`.", listCommand))
	}

	exact := []candidate{}

	for _, item := range candidates {
		for _, key := range item.keys {
			if key != "" && normalize(key) == wanted {
				exact = append(exact, item)
				break
			}
		}
	}

	if len(exact) == 1 {
		return exact[0].index, nil
	}

	if len(exact) > 1 {
		return -1, ambiguous(kind, reference, exact)
	}

	partial := []candidate{}

	for _, item := range candidates {
		if strings.Contains(normalize(item.name), wanted) {
			partial = append(partial, item)
		}
	}

	if len(partial) == 1 {
		return partial[0].index, nil
	}

	if len(partial) > 1 {
		return -1, ambiguous(kind, reference, partial)
	}

	return -1, humane.New(fmt.Sprintf("No %s matches %q.", kind, reference),
		fmt.Sprintf("List them with `%s`.", listCommand),
		"Refer to it by name, MAC address, IP address or ID.")
}

// ambiguous explains that a reference matches several objects.
func ambiguous(kind, reference string, matches []candidate) humane.Error {
	names := make([]string, 0, maxListed)

	for index, match := range matches {
		if index == maxListed {
			names = append(names, fmt.Sprintf("and %d more", len(matches)-maxListed))
			break
		}

		names = append(names, match.name)
	}

	return humane.New(fmt.Sprintf("%q matches %d %ss.", reference, len(matches), kind),
		"Use the full name or the MAC address to pick one.",
		fmt.Sprintf("Matches: %s.", strings.Join(names, ", ")))
}

// normalize prepares a name or address for comparison: lowercase, without
// surrounding space, and MAC addresses without separators' variations.
func normalize(value string) string {
	lowered := strings.ToLower(strings.TrimSpace(value))

	if isMAC(lowered) {
		return strings.NewReplacer("-", ":", ".", ":").Replace(lowered)
	}

	return lowered
}

// isMAC reports whether a value looks like a MAC address in colon or dash
// notation.
func isMAC(value string) bool {
	if len(value) != 17 {
		return false
	}

	for index, character := range value {
		separator := index%3 == 2

		switch {
		case separator && character != ':' && character != '-':
			return false
		case !separator && !strings.ContainsRune("0123456789abcdef", character):
			return false
		}
	}

	return true
}
