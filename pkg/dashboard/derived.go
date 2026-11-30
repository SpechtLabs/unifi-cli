package dashboard

import (
	"strings"
	"sync"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// derived holds lookups computed from a snapshot's data. They are built on
// first use and then shared by every copy of the snapshot, so widgets that
// need the same lookup on every frame do not rebuild it.
type derived struct {
	clientsOnce     sync.Once
	clientsByUplink map[string][]api.Client
}

// Indexed returns the snapshot with fresh lookups: whatever was derived
// from the data so far is forgotten. Everything that changes the data of a
// snapshot (the loader, Merge) returns an indexed snapshot; call it after
// changing the devices or the clients of a snapshot by hand.
func (snapshot Snapshot) Indexed() Snapshot {
	snapshot.derived = &derived{}

	return snapshot
}

// ClientsOf returns the clients attached to the device with the given MAC
// address, in the order of Clients. The lookup is built once per indexed
// snapshot; a snapshot that was never indexed builds it on every call.
func (snapshot Snapshot) ClientsOf(deviceMAC string) []api.Client {
	key := strings.ToLower(strings.TrimSpace(deviceMAC))

	if snapshot.derived == nil {
		return groupClients(snapshot.Clients)[key]
	}

	snapshot.derived.clientsOnce.Do(func() {
		snapshot.derived.clientsByUplink = groupClients(snapshot.Clients)
	})

	return snapshot.derived.clientsByUplink[key]
}

// groupClients groups clients by the MAC address of the device they are
// attached to.
func groupClients(clients []api.Client) map[string][]api.Client {
	grouped := make(map[string][]api.Client)

	for _, client := range clients {
		key := strings.ToLower(strings.TrimSpace(client.UplinkDeviceMAC))
		if key == "" {
			continue
		}

		grouped[key] = append(grouped[key], client)
	}

	return grouped
}
