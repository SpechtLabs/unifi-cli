package resource

import (
	"strings"
	"unicode"
)

// spokenArticles lists the indefinite article of the initialisms and
// acronyms unifi-cli talks about, by how they are spoken. Spelled-out ones
// follow the name of their first letter ("an ACL", "an SSID", "a DNS", "a
// VPN"); ones spoken as a word follow the sound of that word ("a RADIUS
// profile", "a LAN", "a NAT rule"). Keys are lowercase.
var spokenArticles = map[string]string{ //nolint:gochecknoglobals // immutable lookup table
	// Spelled out, first letter name starts with a vowel sound.
	"acl": "an", "api": "an", "eap": "an", "ftp": "an", "ha": "an", "http": "an", "https": "an",
	"ids": "an", "ip": "an", "ips": "an", "isp": "an", "lte": "an", "mac": "an", "mfa": "an",
	"ntp": "an", "otp": "an", "sfp": "an", "ssh": "an", "ssid": "an", "sso": "an",

	// Spelled out, first letter name starts with a consonant sound.
	"dhcp": "a", "dns": "a", "ddns": "a", "tcp": "a", "tls": "a", "udp": "a", "ui": "a",
	"upnp": "a", "uri": "a", "url": "a", "usb": "a", "vpn": "a", "wpa": "a",

	// Spoken as a word.
	"lan": "a", "nat": "a", "poe": "a", "radius": "a", "vlan": "a", "wan": "a", "wifi": "a",
	"wlan": "a", "unifi": "a",
}

// vowelSoundLetters are the letters whose names start with a vowel sound. It
// decides for spelled-out initialisms that spokenArticles does not list.
const vowelSoundLetters = "AEFHILMNORSX"

// consonantSoundPrefixes are word beginnings that are written with a vowel
// but pronounced with a consonant: "a user", "a one-time code", "a European
// plug".
var consonantSoundPrefixes = []string{"uni", "use", "usa", "usu", "uti", "eu", "one", "once"} //nolint:gochecknoglobals // immutable lookup table

// vowelSoundPrefixes are word beginnings that are written with a consonant
// but pronounced with a vowel: "an hour", "an honest answer".
var vowelSoundPrefixes = []string{"hour", "honest", "honor", "heir"} //nolint:gochecknoglobals // immutable lookup table

// Article returns the indefinite article that goes in front of a noun phrase:
// "an" before a vowel sound, "a" otherwise. Only the first word matters. The
// initialisms and acronyms in spokenArticles get the article their spoken
// form needs; any other initialism is judged by the name of its first
// letter, and any other word by how it is written. An empty phrase gets "a".
func Article(phrase string) string {
	word, _, _ := strings.Cut(strings.TrimSpace(phrase), " ")
	if word == "" {
		return "a"
	}

	if article, listed := spokenArticle(word); listed {
		return article
	}

	if startsWithVowelSound(word) {
		return "an"
	}

	return "a"
}

// spokenArticle looks a word up in spokenArticles, ignoring case, anything
// after the leading letters and digits ("SFP+", "site-to-site"), a plural
// "s" ("ACLs") and what follows the initialism in a CamelCase kind name
// ("RADIUSProfile").
func spokenArticle(word string) (string, bool) {
	end := strings.IndexFunc(word, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) })
	if end >= 0 {
		word = word[:end]
	}

	lower := strings.ToLower(word)

	if article, listed := spokenArticles[lower]; listed {
		return article, true
	}

	if article, listed := spokenArticles[strings.TrimSuffix(lower, "s")]; listed {
		return article, true
	}

	article, listed := spokenArticles[strings.ToLower(leadingCapitals(word))]

	return article, listed
}

// leadingCapitals returns the initialism a CamelCase name starts with, such
// as "RADIUS" of the kind RADIUSProfile and "ACL" of ACLRule: the leading run
// of capitals without the one that starts the next word.
func leadingCapitals(word string) string {
	runes := []rune(word)
	end := 0

	for end < len(runes) && unicode.IsUpper(runes[end]) {
		end++
	}

	if end < len(runes) && end > 1 {
		end--
	}

	return string(runes[:end])
}

// Indefinite puts the indefinite article in front of a noun phrase, as in
// "an ACL rule" or "a network".
func Indefinite(phrase string) string {
	return Article(phrase) + " " + strings.TrimSpace(phrase)
}

// startsWithVowelSound reports whether a word is pronounced with a vowel
// sound at its start.
func startsWithVowelSound(word string) bool {
	if isInitialism(word) {
		return strings.ContainsRune(vowelSoundLetters, rune(word[0]))
	}

	lower := strings.ToLower(word)

	if hasAnyPrefix(lower, consonantSoundPrefixes) {
		return false
	}

	if hasAnyPrefix(lower, vowelSoundPrefixes) {
		return true
	}

	return strings.ContainsRune("aeiou", rune(lower[0]))
}

// isInitialism reports whether a word is spelled out letter by letter: it
// starts with two capital letters, as ACL, SSID and VPNs do, or is a single
// capital letter followed by something that is not a lowercase letter, as
// the X of X.509 is.
func isInitialism(word string) bool {
	runes := []rune(word)
	if !unicode.IsUpper(runes[0]) {
		return false
	}

	if len(runes) == 1 {
		return true
	}

	return unicode.IsUpper(runes[1]) || !unicode.IsLetter(runes[1])
}

// hasAnyPrefix reports whether text starts with one of the prefixes.
func hasAnyPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}

	return false
}
