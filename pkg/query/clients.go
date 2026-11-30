package query

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// FindClient resolves a reference (name, hostname, MAC, IP or ID) to one
// client.
func FindClient(clients []api.Client, reference string) (api.Client, humane.Error) {
	candidates := make([]candidate, 0, len(clients))
	for index, client := range clients {
		candidates = append(candidates, candidate{
			index: index, name: client.Name,
			keys: []string{client.Name, client.Hostname, client.MAC, client.IP, client.ID},
		})
	}

	index, resolveErr := resolve(kind{
		noun: "client", plural: "clients", listCommand: "unifi clients get",
		identifiers: "name, hostname, MAC address, IP address or ID", distinct: "the full name or the MAC address",
	}, reference, candidates)
	if resolveErr != nil {
		return api.Client{}, resolveErr
	}

	return clients[index], nil
}

// ClientFields lists the field names a client filter may use.
func ClientFields() []string {
	return fieldsOf(api.Client{})
}

// FilterClients keeps the clients matching a filter expression. An empty
// expression keeps all.
func FilterClients(clients []api.Client, expression string) ([]api.Client, humane.Error) {
	if strings.TrimSpace(expression) == "" {
		return clients, nil
	}

	parsed, parseErr := parseFilterFor(expression, ClientFields(), "unifi clients get", "type=WIRELESS,signalDbm<-70", api.Client{})
	if parseErr != nil {
		return nil, parseErr
	}

	kept := make([]api.Client, 0, len(clients))

	for _, client := range clients {
		record, recordErr := filter.Record(client)
		if recordErr != nil {
			return nil, recordErr
		}

		if parsed.Match(record) {
			kept = append(kept, client)
		}
	}

	return kept, nil
}

// The sort keys that clients and devices share.
const (
	sortKeyName = "name"
	sortKeyType = "type"
	sortKeyIP   = "ip"
)

// ClientSortKeys lists the keys clients can be sorted by.
func ClientSortKeys() []string {
	return []string{sortKeyName, sortKeyIP, "network", sortKeyType, "experience", "signal", "down", "up", "usage", "connected"}
}

// SortClients orders clients by a key. Text keys sort ascending and numeric
// keys descending (busiest first); reverse flips the order. An empty key
// sorts by name.
func SortClients(clients []api.Client, key string, reverse bool) humane.Error {
	if key == "" {
		key = sortKeyName
	}

	compare, known := clientComparers()[strings.ToLower(key)]
	if !known {
		return humane.New(fmt.Sprintf("Clients cannot be sorted by %q.", key),
			fmt.Sprintf("Use one of: %s.", strings.Join(ClientSortKeys(), ", ")))
	}

	slices.SortStableFunc(clients, func(left, right api.Client) int {
		order := cmp.Or(compare(left, right), strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)))
		if reverse {
			return -order
		}

		return order
	})

	return nil
}

// clientComparers maps sort keys to comparison functions.
func clientComparers() map[string]func(left, right api.Client) int {
	return map[string]func(left, right api.Client) int{
		sortKeyName: func(left, right api.Client) int {
			return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
		},
		sortKeyIP:    func(left, right api.Client) int { return compareIP(left.IP, right.IP) },
		"network":    func(left, right api.Client) int { return strings.Compare(left.Network, right.Network) },
		sortKeyType:  func(left, right api.Client) int { return strings.Compare(string(left.Type), string(right.Type)) },
		"experience": func(left, right api.Client) int { return cmp.Compare(right.Experience, left.Experience) },
		"signal":     func(left, right api.Client) int { return cmp.Compare(signalRank(right), signalRank(left)) },
		"down":       func(left, right api.Client) int { return cmp.Compare(right.TxRateBps, left.TxRateBps) },
		"up":         func(left, right api.Client) int { return cmp.Compare(right.RxRateBps, left.RxRateBps) },
		"usage": func(left, right api.Client) int {
			return cmp.Compare(right.TxBytes+right.RxBytes, left.TxBytes+left.RxBytes)
		},
		"connected": func(left, right api.Client) int { return right.ConnectedAt.Compare(left.ConnectedAt) },
	}
}

// signalRank orders clients by signal strength, with clients that report no
// signal (wired, offline) below every real reading.
func signalRank(client api.Client) int {
	if client.SignalDBm == 0 {
		return -1000
	}

	return client.SignalDBm
}
