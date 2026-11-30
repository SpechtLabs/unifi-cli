// Package v1alpha1 holds the API definitions of unifi-cli: the typed resources
// the CLI reads from a UniFi Network controller (sites, devices, ports,
// clients, events, statistics) and the Kubernetes-style manifest envelope used
// by `unifi apply`, `unifi diff` and `unifi export`.
//
// The types are plain data contracts. They carry no behavior and import
// nothing from the rest of the module, so clients, views and commands can all
// share them.
//
//	manifest.go   the manifest envelope and its kinds
//	site.go       sites, consoles and controller information
//	device.go     devices, ports, radios and uplinks
//	client.go     network clients
//	event.go      events, alarms and audit entries
//	stats.go      site health, traffic series and ISP metrics
package v1alpha1
