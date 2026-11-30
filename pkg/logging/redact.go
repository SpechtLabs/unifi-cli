package logging

import (
	"context"
	"log/slog"

	"github.com/spechtlabs/unifi-cli/pkg/secret"
)

// Redacted replaces the value of every attribute whose key looks secret.
const Redacted = "[redacted]"

// RedactingHandler is a slog.Handler that blanks the values of attributes
// whose key looks secret before passing the record on.
//
// What looks secret is decided by pkg/secret, the classifier the cache and
// the manifests use as well: words such as password, passcode, pin, secret,
// token, cookie, authorization and community, UniFi's `x_` prefix, and keys
// ending in `key`. So `api_key`, `apiKey`, `X-API-KEY`, `Set-Cookie` and
// `sessionToken` are all redacted while `keyboard`, `publicKey` and `keyId`
// are not. A bare `key` is redacted as well.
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
// secret. It is secret.IsKey, the classifier all of unifi-cli shares, plus
// one rule of the log's own: a bare `key` is redacted too, because in a log
// line an attribute called `key` is more likely an API key than a lookup
// key, and redacting too much costs nothing here.
func IsSecretKey(attrName string) bool {
	if secret.IsKey(attrName) {
		return true
	}

	words := secret.Words(attrName)

	return len(words) == 1 && (words[0] == "key" || words[0] == "keys")
}
