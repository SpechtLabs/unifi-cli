package logging

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode"
)

// Redacted replaces the value of every attribute whose key looks secret.
const Redacted = "[redacted]"

// RedactingHandler is a slog.Handler that blanks the values of attributes
// whose key looks secret before passing the record on.
//
// A key looks secret when one of its words is `key`, `password`, `secret`,
// `token`, `cookie` or `authorization` (or a close variant). Words are
// separated by `_`, `-`, `.`, spaces or a camelCase boundary, and case is
// ignored, so `api_key`, `apiKey`, `X-API-KEY`, `Set-Cookie` and
// `sessionToken` are all redacted while `keyboard` and `monkey` are not.
// Attributes inside groups are checked too, and a group whose own key looks
// secret is redacted as a whole.
//
// Redaction looks at keys only. Never put a secret into a log message or
// into the value of an innocently named attribute.
type RedactingHandler struct {
	next slog.Handler
}

var _ slog.Handler = (*RedactingHandler)(nil)

// NewRedactingHandler wraps next with redaction. A nil next discards.
func NewRedactingHandler(next slog.Handler) *RedactingHandler {
	if next == nil {
		next = slog.DiscardHandler
	}

	return &RedactingHandler{next: next}
}

// Enabled implements slog.Handler.
func (handler *RedactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return handler.next.Enabled(ctx, level)
}

// Handle implements slog.Handler.
func (handler *RedactingHandler) Handle(ctx context.Context, record slog.Record) error {
	redacted := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)

	record.Attrs(func(attr slog.Attr) bool {
		redacted.AddAttrs(redactAttr(attr))

		return true
	})

	return handler.next.Handle(ctx, redacted)
}

// WithAttrs implements slog.Handler.
func (handler *RedactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &RedactingHandler{next: handler.next.WithAttrs(redactAttrs(attrs))}
}

// WithGroup implements slog.Handler.
func (handler *RedactingHandler) WithGroup(name string) slog.Handler {
	return &RedactingHandler{next: handler.next.WithGroup(name)}
}

// redactAttrs returns a redacted copy of attrs.
func redactAttrs(attrs []slog.Attr) []slog.Attr {
	redacted := make([]slog.Attr, 0, len(attrs))

	for _, attr := range attrs {
		redacted = append(redacted, redactAttr(attr))
	}

	return redacted
}

// redactAttr blanks attr when its key looks secret and descends into groups.
func redactAttr(attr slog.Attr) slog.Attr {
	if IsSecretKey(attr.Key) {
		return slog.String(attr.Key, Redacted)
	}

	value := attr.Value.Resolve()
	if value.Kind() != slog.KindGroup {
		return slog.Attr{Key: attr.Key, Value: value}
	}

	return slog.Attr{Key: attr.Key, Value: slog.GroupValue(redactAttrs(value.Group())...)}
}

// IsSecretKey reports whether an attribute key looks like it names a
// secret. See RedactingHandler for the rules.
func IsSecretKey(attrName string) bool {
	return slices.ContainsFunc(splitWords(attrName), secretWord)
}

// secretWord reports whether a lowercase word names a secret.
func secretWord(word string) bool {
	switch word {
	case "key", "keys", "apikey", "password", "passwd", "passphrase", "secret", "secrets",
		"token", "tokens", "cookie", "cookies", "authorization", "otp":
		return true
	default:
		return false
	}
}

// splitWords cuts an attribute name into lowercase words at separators and
// at camelCase boundaries.
func splitWords(attrName string) []string {
	words := []string{}
	current := strings.Builder{}
	runes := []rune(attrName)

	flush := func() {
		if current.Len() > 0 {
			words = append(words, strings.ToLower(current.String()))
			current.Reset()
		}
	}

	for index, char := range runes {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) {
			flush()

			continue
		}

		if wordStartsAt(runes, index) {
			flush()
		}

		current.WriteRune(char)
	}

	flush()

	return words
}

// wordStartsAt reports a camelCase boundary before runes[index]: a capital
// after a lowercase letter or digit ("apiKey"), or the last capital of an
// acronym that is followed by a lowercase letter ("APIKey").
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
