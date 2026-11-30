// Package secret decides whether a field holds a secret, judged by its key.
// It is the one classifier of unifi-cli: the application log redacts by it,
// the cache refuses to store by it, and manifests are redacted by it, so the
// three can never disagree about what is sensitive.
//
// The package is pure and depends on nothing but the standard library.
//
// # Rules
//
// A key is cut into lowercase words at every character that is neither a
// letter nor a digit and at camelCase boundaries (see Words), so api_key,
// apiKey, API-Key and APIKey are the same two words. Then, in this order:
//
//  1. A key that describes a secret instead of holding one is not secret:
//     one whose last word is a descriptor such as enabled, id, name, type,
//     length or expires (x_ssh_auth_password_enabled, keyId, keyName,
//     keyType, tokenType), one that ends in a timestamp such as "expires
//     at" (keyExpiresAt), one that ends in user or username
//     (x_ssh_username, radiusUser), and one that ends in a public or
//     structural key (publicKey, x_public_key, x_publickey, cacheKey).
//     These win over every rule below, the "x_" prefix included.
//  2. A key with UniFi's "x_" prefix is secret: the controller marks its
//     sensitive fields that way (x_passphrase, x_iapp_key).
//  3. A key with a secret word is secret: passphrase, password, passwd,
//     passcode, pin, secret, token, cookie, authorization, community (the
//     SNMP community string), psk, preshared, otp, and the run-together
//     spellings apikey, authkey, privatekey, sharedkey, presharedkey and
//     encryptionkey; plurals included.
//  4. A key whose last word is key or keys is secret (apiKey, authKey,
//     sharedKey, encryptionKey, private_key, pre_shared_key), unless the
//     word before it says the key is not a credential: publicKey, cacheKey,
//     sortKey, primaryKey and the like.
//
// A bare "key" is not secret on its own: it is far more often a lookup key
// than a credential. IsKeyIn takes the key of the enclosing object into
// account and treats a bare "key" as secret inside an object that holds
// credentials, such as "security" or "radius".
package secret

import (
	"slices"
	"strings"
	"unicode"
)

// unifiPrefix is how UniFi marks the sensitive fields of its objects.
const unifiPrefix = "x_"

// secretWords lists the words that make a key secret wherever they stand.
func secretWords() []string {
	return []string{
		"passphrase", "passphrases", "password", "passwords", "passwd",
		"passcode", "passcodes", "pin", "pins",
		"secret", "secrets", "token", "tokens", "cookie", "cookies",
		"authorization", "community", "psk", "psks", "preshared", "otp",
		"apikey", "apikeys", "authkey", "privatekey", "sharedkey",
		"presharedkey", "encryptionkey",
	}
}

// descriptors lists the last words of keys that describe a secret instead
// of holding one.
func descriptors() []string {
	return []string{
		"enabled", "enable", "disabled", "required",
		"id", "ids", "name", "names", "type", "kind", "mode", "policy",
		"length", "count", "ttl",
		"expires", "expiry", "expiration", "expired",
		"user", "users", "username", "usernames",
	}
}

// timestampVerbs lists the words that, followed by "at", end the key of a
// timestamp: expiresAt, createdAt, lastUsedAt.
func timestampVerbs() []string {
	return []string{"expires", "expired", "created", "updated", "used", "rotated", "issued", "changed", "set"}
}

// plainKeyQualifiers lists the words that, standing before a final "key",
// say that the key is not a credential.
func plainKeyQualifiers() []string {
	return []string{
		"public", "pub", "cache", "sort", "primary", "foreign", "partition",
		"group", "map", "lookup", "index", "idempotency", "storage", "registry",
	}
}

// credentialParents lists the fragments of an object's key that say the
// object holds credentials, so that a bare "key" inside it is one.
func credentialParents() []string {
	return []string{"security", "auth", "credential", "radius", "wpa", "ssh", "vpn", "wireguard", "ipsec"}
}

// IsKey reports whether a field with this key holds a secret. The rules are
// in the package documentation.
func IsKey(key string) bool {
	words := Words(key)
	if len(words) == 0 || describes(words) {
		return false
	}

	if strings.HasPrefix(strings.ToLower(key), unifiPrefix) {
		return true
	}

	known := secretWords()
	if slices.ContainsFunc(words, func(word string) bool { return slices.Contains(known, word) }) {
		return true
	}

	return credentialKeySuffix(words)
}

// IsKeyIn reports whether a field with this key holds a secret, given the
// key of the object it lives in. It agrees with IsKey and additionally
// takes a bare "key" for a secret inside an object whose own key says it
// holds credentials (security, auth, radius, wpa, ssh, vpn, wireguard,
// ipsec). An empty parent means the field is at the top level.
func IsKeyIn(key, parent string) bool {
	if IsKey(key) {
		return true
	}

	words := Words(key)
	if len(words) != 1 || !isKeyWord(words[0]) {
		return false
	}

	lowered := strings.ToLower(parent)

	return slices.ContainsFunc(credentialParents(), func(fragment string) bool {
		return strings.Contains(lowered, fragment)
	})
}

// describes reports whether the words end like the key of a field that
// holds no secret: a switch, an identifier, a name, a timestamp, a user, or
// a public or structural key. It is asked first, so it wins over the "x_"
// prefix: x_public_key is a WireGuard public key, not a secret.
func describes(words []string) bool {
	last := words[len(words)-1]
	if slices.Contains(descriptors(), last) || strings.HasSuffix(last, "username") {
		return true
	}

	if last == "publickey" || last == "publickeys" || last == "pubkey" {
		return true
	}

	if len(words) < 2 {
		return false
	}

	before := words[len(words)-2]
	if isKeyWord(last) && slices.Contains(plainKeyQualifiers(), before) {
		return true
	}

	return last == "at" && slices.Contains(timestampVerbs(), before)
}

// credentialKeySuffix reports whether the words end in "key" after another
// word. Public and structural keys never get here: describes rules them
// out first.
func credentialKeySuffix(words []string) bool {
	return len(words) >= 2 && isKeyWord(words[len(words)-1])
}

// isKeyWord reports whether a word is "key" or its plural.
func isKeyWord(word string) bool {
	return word == "key" || word == "keys"
}

// Words cuts an identifier into its lowercase words. A word ends at every
// character that is neither a letter nor a digit, before a capital that
// follows a lowercase letter or a digit ("apiKey"), and before the last
// capital of an acronym that a lowercase letter follows ("APIKey" is "api",
// "key"). Digits stay with the word they follow ("wpa2Key" is "wpa2",
// "key").
func Words(identifier string) []string {
	words := []string{}
	runes := []rune(identifier)
	start := -1

	flush := func(end int) {
		if start >= 0 {
			words = append(words, strings.ToLower(string(runes[start:end])))
			start = -1
		}
	}

	for index, char := range runes {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) {
			flush(index)

			continue
		}

		if wordStartsAt(runes, index) {
			flush(index)
		}

		if start < 0 {
			start = index
		}
	}

	flush(len(runes))

	return words
}

// wordStartsAt reports a camelCase boundary before runes[index].
func wordStartsAt(runes []rune, index int) bool {
	if index == 0 || !unicode.IsUpper(runes[index]) {
		return false
	}

	previous := runes[index-1]
	if unicode.IsLower(previous) || unicode.IsDigit(previous) {
		return true
	}

	return unicode.IsUpper(previous) && index+1 < len(runes) && unicode.IsLower(runes[index+1])
}
