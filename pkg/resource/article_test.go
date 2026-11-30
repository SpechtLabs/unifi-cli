package resource_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestArticle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		phrase string
		want   string
	}{
		{name: "consonant", phrase: "network", want: "a"},
		{name: "vowel", phrase: "internet connection", want: "an"},
		{name: "capitalized vowel", phrase: "Internet connection", want: "an"},
		{name: "spelled out: ACL", phrase: "ACL rule", want: "an"},
		{name: "spelled out: SSID", phrase: "SSID", want: "an"},
		{name: "spelled out: MAC", phrase: "MAC address", want: "an"},
		{name: "spelled out: IP", phrase: "IP address", want: "an"},
		{name: "spelled out: API", phrase: "API key", want: "an"},
		{name: "spelled out: HTTP", phrase: "HTTP proxy", want: "an"},
		{name: "spelled out: SSH", phrase: "SSH key", want: "an"},
		{name: "spelled out: NTP", phrase: "NTP server", want: "an"},
		{name: "spelled out: LTE", phrase: "LTE failover", want: "an"},
		{name: "spelled out: SFP", phrase: "SFP module", want: "an"},
		{name: "spelled out: SFP+", phrase: "SFP+ port", want: "an"},
		{name: "spelled out: IDS", phrase: "IDS alert", want: "an"},
		{name: "spelled out: IPS", phrase: "IPS alert", want: "an"},
		{name: "spelled out: HA", phrase: "HA pair", want: "an"},
		{name: "spelled out: ISP", phrase: "ISP", want: "an"},
		{name: "spelled out: MFA", phrase: "MFA code", want: "an"},
		{name: "spelled out: DNS", phrase: "DNS policy", want: "a"},
		{name: "spelled out: dynamic DNS", phrase: "dynamic DNS entry", want: "a"},
		{name: "spelled out: DHCP", phrase: "DHCP lease", want: "a"},
		{name: "spelled out: VPN", phrase: "VPN server", want: "a"},
		{name: "spelled out: URL", phrase: "URL", want: "a"},
		{name: "spoken as a word: RADIUS", phrase: "RADIUS profile", want: "a"},
		{name: "spoken as a word: LAN", phrase: "LAN", want: "a"},
		{name: "spoken as a word: WAN", phrase: "WAN", want: "a"},
		{name: "spoken as a word: WLAN", phrase: "WLAN group", want: "a"},
		{name: "spoken as a word: VLAN", phrase: "VLAN", want: "a"},
		{name: "spoken as a word: NAT", phrase: "NAT rule", want: "a"},
		{name: "spoken as a word: PoE", phrase: "PoE port", want: "a"},
		{name: "spoken as a word: WiFi", phrase: "WiFi network", want: "a"},
		{name: "lowercase spelling of a listed word", phrase: "wifi broadcast", want: "a"},
		{name: "unlisted initialism with a vowel-sound letter", phrase: "RSTP bridge", want: "an"},
		{name: "unlisted initialism with a consonant-sound letter", phrase: "BGP peer", want: "a"},
		{name: "unlisted single letter", phrase: "X.509 certificate", want: "an"},
		{name: "kind name with a spelled-out initialism", phrase: "ACLRule", want: "an"},
		{name: "kind name with an acronym spoken as a word", phrase: "RADIUSProfile", want: "a"},
		{name: "kind name with a consonant-sound initialism", phrase: "VPNServer", want: "a"},
		{name: "kind name without an initialism", phrase: "InternetConnection", want: "an"},
		{name: "kind name starting with a consonant", phrase: "Network", want: "a"},
		{name: "plural initialism", phrase: "ACLs", want: "an"},
		{name: "word that only starts with a capital", phrase: "Site Manager key", want: "a"},
		{name: "u pronounced as you", phrase: "user", want: "a"},
		{name: "UniFi", phrase: "UniFi console", want: "a"},
		{name: "u pronounced as a vowel", phrase: "uplink", want: "an"},
		{name: "one", phrase: "one-time code", want: "a"},
		{name: "silent h", phrase: "hour", want: "an"},
		{name: "spoken h", phrase: "host", want: "a"},
		{name: "hyphenated first word", phrase: "site-to-site VPN", want: "a"},
		{name: "surrounding spaces", phrase: "  ACL rule ", want: "an"},
		{name: "empty", phrase: "", want: "a"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := resource.Article(tc.phrase); got != tc.want {
				t.Errorf("Article(%q) = %q, want %q", tc.phrase, got, tc.want)
			}
		})
	}
}

func TestIndefinite(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		phrase string
		want   string
	}{
		{name: "consonant", phrase: "firewall zone", want: "a firewall zone"},
		{name: "vowel", phrase: "internet connection", want: "an internet connection"},
		{name: "initialism", phrase: "ACL rule", want: "an ACL rule"},
		{name: "acronym spoken as a word", phrase: "RADIUS profile", want: "a RADIUS profile"},
		{name: "kind name", phrase: "ACLRule", want: "an ACLRule"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := resource.Indefinite(tc.phrase); got != tc.want {
				t.Errorf("Indefinite(%q) = %q, want %q", tc.phrase, got, tc.want)
			}
		})
	}
}
