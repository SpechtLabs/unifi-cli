package events_test

import (
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/events"
)

func now() time.Time {
	return time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)
}

func log() []api.Event {
	at := func(age time.Duration) time.Time { return now().Add(-age) }

	return []api.Event{
		{ID: "1", Time: at(3 * time.Second), Category: api.CategoryClient, Severity: api.SeverityInfo, Key: "EVT_WU_Connected", Message: "iPad Air connected to Nordlicht on AP Living Room (5 GHz).", Subject: "iPad Air"},
		{ID: "2", Time: at(11 * time.Minute), Category: api.CategorySecurity, Severity: api.SeverityCritical, Key: "EVT_IPS_IpsAlert", Message: "Blocked ET SCAN Suspicious inbound to MSSQL port 1433 from 198.51.100.77 to 203.0.113.42.", Subject: "Dream Machine Pro Max"},
		{ID: "3", Time: at(35 * time.Minute), Category: api.CategoryAdmin, Severity: api.SeverityInfo, Key: "EVT_AD_Login", Message: "admin signed in from 192.168.10.20.", Subject: "admin", Actor: "admin"},
		{ID: "4", Time: at(58 * time.Minute), Category: api.CategoryDevice, Severity: api.SeverityCritical, Key: "EVT_AP_Lost_Contact", Message: "AP Garden was disconnected.", Subject: "AP Garden"},
		{ID: "5", Time: at(59 * time.Minute), Category: api.CategoryDevice, Severity: api.SeverityWarning, Key: "EVT_SW_PoeDisconnect", Message: "Port 1 (AP Garden) of Garage Switch stopped supplying PoE.", Subject: "Garage Switch"},
		{ID: "6", Time: at(7 * time.Hour), Category: api.CategoryUpdate, Severity: api.SeverityInfo, Key: "EVT_SW_UpgradeAvailable", Message: "Firmware 2.1.8 is available for Office Switch.", Subject: "Office Switch"},
		{ID: "7", Time: at(10 * time.Hour), Category: api.CategorySystem, Severity: api.SeverityInfo, Key: "EVT_GW_BackupCompleted", Message: "The weekly configuration backup completed and was uploaded to the cloud."},
		{ID: "8", Time: at(50 * time.Hour), Category: api.CategoryAdmin, Severity: api.SeverityInfo, Key: "EVT_AD_ConfigChanged", Message: "admin updated firewall/policies \"Reject Cameras to Internet\".", Actor: "admin"},
	}
}

func audit() []api.Event {
	kept := []api.Event{}

	for _, event := range log() {
		if event.Category == api.CategoryAdmin {
			kept = append(kept, event)
		}
	}

	return kept
}

func variants() []struct {
	suffix string
	theme  theme.Theme
	width  int
} {
	return []struct {
		suffix string
		theme  theme.Theme
		width  int
	}{
		{suffix: "", theme: tuitest.Theme(), width: 140},
		{suffix: "-narrow", theme: tuitest.Theme(), width: 60},
		{suffix: "-ascii", theme: tuitest.ASCIITheme(), width: 140},
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		tuitest.Golden(t, "list"+variant.suffix, events.List(variant.theme, log(), variant.width, events.Options{Now: now()}))
		tuitest.Golden(t, "audit"+variant.suffix, events.List(variant.theme, audit(), variant.width, events.Options{Now: now(), Audit: true}))
	}

	tuitest.Golden(t, "list-wide", events.List(tuitest.Theme(), log(), 0, events.Options{Now: now(), Wide: true}))
	tuitest.Golden(t, "audit-wide", events.List(tuitest.Theme(), audit(), 0, events.Options{Now: now(), Wide: true, Audit: true}))
	tuitest.Golden(t, "list-empty", events.List(tuitest.Theme(), nil, 80, events.Options{Now: now()}))
}

func TestLine(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		lines := make([]string, 0, len(log()))
		for _, event := range log() {
			lines = append(lines, events.Line(variant.theme, event, variant.width, events.Options{Now: now()}))
		}

		tuitest.Golden(t, "lines"+variant.suffix, strings.Join(lines, "\n"))
	}

	tuitest.Golden(t, "line-audit", events.Line(tuitest.Theme(), audit()[0], 0, events.Options{Now: now(), Audit: true}))
}

func TestLineShowsLocalTime(t *testing.T) {
	t.Parallel()

	berlin := time.FixedZone("CET", 3600)
	line := tuitest.Strip(events.Line(tuitest.Theme(), log()[3], 0, events.Options{Now: now().In(berlin)}))

	if !strings.HasPrefix(line, "2026-03-14 20:32:00") {
		t.Errorf("Line() = %q, want the time in the zone of Now (20:32 CET)", line)
	}
}
