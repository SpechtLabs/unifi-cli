package support

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

// maxAdvice caps how many advice lines an error shows. A wrapped error
// collects advice at every layer; more than a handful reads as noise.
const maxAdvice = 4

// Explanation is an error prepared for a person to read.
type Explanation struct {
	// Message is the headline: the most specific failure that was put into
	// plain words. For a chain of wrapped errors that is the innermost one
	// with a message of its own, "The controller rejected the API key."
	// rather than "The clients could not be listed."
	Message string

	// Context says what the command was doing, in the words of the
	// outermost error. It is empty when the headline already is that.
	Context string

	// Advice tells what to do: the advice of the outermost error, which
	// knows what the user was after, then that of the innermost, which
	// knows what went wrong. The layers in between mostly rephrase one of
	// the two and are left out. Lines that say the same appear once, and
	// the list is capped.
	Advice []string

	// Cause is at most one technical line below the headline, such as
	// "connection refused". It is empty when the headline says it already,
	// and never names a request path or a status code.
	Cause string

	// Chain is every cause from the outside in, for the application log.
	Chain []string

	// Unexpected reports a failure that is worth looking into in the log: a
	// server that failed on its side, or an answer that could not be
	// understood. A mistyped name, a missing object or a key without
	// permission is not: the message says all there is.
	Unexpected bool
}

// Describe prepares an error for display. Errors that are not humane come
// from cobra's own validation; they are rewritten into full sentences with
// advice (see usage.go), so that nothing is ever printed as a lowercase
// fragment or without a next step.
func Describe(err error) Explanation {
	outermost, isHumane := errors.AsType[humane.Error](err)
	if !isHumane {
		message, advice := explainUsage(err.Error())

		return Explanation{Message: message, Advice: advice}
	}

	explained := Explanation{Message: outermost.Error(), Unexpected: unexpected(err)}
	innermost := outermost

	var leaf error

	for cause := outermost.Cause(); cause != nil; cause = errors.Unwrap(cause) {
		explained.Chain = appendCause(explained.Chain, cause.Error())

		if nested, isNested := cause.(humane.Error); isNested { //nolint:errorlint // each layer of the chain is looked at in turn
			innermost, leaf = nested, nil

			continue
		}

		leaf = cause
	}

	switch {
	case innermost.Error() == outermost.Error():
	case sameStatement(innermost.Error(), outermost.Error()):
		// Two layers that say the same thing about the same failure are one
		// line: the outer one, which names things the way the user did
		// ("the controller at https://host") and not the way the code
		// reached them ("https://host/proxy/network").
		explained.Message = outermost.Error()
	default:
		explained.Message, explained.Context = innermost.Error(), outermost.Error()
	}

	explained.Advice = appendDistinct(nil, outermost.Advice())
	explained.Advice = appendDistinct(explained.Advice, innermost.Advice())

	if len(explained.Advice) > maxAdvice {
		explained.Advice = explained.Advice[:maxAdvice]
	}

	explained.Cause = technicalCause(leaf, explained.Message)

	// What the controller said about a request it rejected is the one
	// thing only it knows: it is always shown, wherever in the chain the
	// answer sits.
	if said := controllerMessage(err, explained); said != "" {
		explained.Cause = said
	}

	return explained
}

// minStatementWords is how many words two messages must share before they
// count as the same statement; shorter ones ("It failed.") say too little
// to compare.
const minStatementWords = 3

// sameStatement reports whether two messages state the same failure of the
// same kind of thing, as "The TLS certificate of "https://host/proxy/network"
// is not trusted." and "The TLS certificate of the controller at
// "https://host" is not trusted." do. What is quoted is left out of the
// comparison, since each layer names the object in its own way; of what
// remains, the words of one message must all appear in the other.
func sameStatement(first, second string) bool {
	left, right := statementWords(first), statementWords(second)
	if len(left) > len(right) {
		left, right = right, left
	}

	if len(left) < minStatementWords {
		return false
	}

	for word := range left {
		if !right[word] {
			return false
		}
	}

	return true
}

// statementWords returns the words of a message outside of quotes and
// backticks, lowercased and without punctuation.
func statementWords(message string) map[string]bool {
	var plain strings.Builder

	quote := rune(0)

	for _, char := range message {
		switch {
		case quote != 0:
			if char == quote {
				quote = 0
			}
		case char == '"' || char == '`':
			quote = char

			plain.WriteRune(' ')
		default:
			plain.WriteRune(char)
		}
	}

	words := map[string]bool{}

	for word := range strings.FieldsSeq(strings.ToLower(plain.String())) {
		if word = strings.Trim(word, ".,:;()!?"); word != "" {
			words[word] = true
		}
	}

	return words
}

// Explain splits an error into its headline, its advice and at most one
// technical cause, for callers that render those themselves. See Describe.
func Explain(err error) (message string, advice []string, causes []string) {
	explained := Describe(err)
	if explained.Cause != "" {
		causes = []string{explained.Cause}
	}

	return explained.Message, explained.Advice, causes
}

// controllerMessage returns the controller's own explanation of a failed
// request as a cause line, "the controller says: …". It is "" when the
// controller gave none or only named the status, or when the headline or
// the context say it already.
func controllerMessage(err error, explained Explanation) string {
	status, isStatus := errors.AsType[*transport.StatusError](err)
	if !isStatus {
		return ""
	}

	// A body that only repeats the name of the status ("Unauthorized")
	// explains nothing the headline does not.
	said := strings.TrimRight(transport.PlainMessage(status.Message), ". ")
	if said == "" || strings.EqualFold(said, http.StatusText(status.StatusCode)) {
		return ""
	}

	shown := strings.ToLower(explained.Message + " " + explained.Context)
	if strings.Contains(shown, strings.ToLower(said)) {
		return ""
	}

	return status.Error()
}

// technicalCause reduces the innermost, not humane, cause to one line worth
// showing: the last link of the chain the standard library built by
// prefixing ("dial tcp 127.0.0.1:1: connect: connection refused" ends in
// "connection refused"). It shows nothing for the answer of a server, whose
// method, path and status belong in the log, and nothing the headline says
// already.
func technicalCause(leaf error, headline string) string {
	if leaf == nil {
		return ""
	}

	if _, isStatus := errors.AsType[*transport.StatusError](leaf); isStatus {
		return ""
	}

	last := leaf
	for next := errors.Unwrap(last); next != nil; next = errors.Unwrap(last) {
		last = next
	}

	text := strings.TrimSpace(last.Error())
	if text == "" || strings.Contains(strings.ToLower(headline), strings.ToLower(strings.TrimRight(text, "."))) {
		return ""
	}

	return text
}

// unexpected reports whether a failure is worth the log: a server that
// failed on its side, or an answer that could not be decoded. A controller
// that cannot be reached, a rejected key or a missing object is explained
// by its message; the log has nothing to add.
func unexpected(err error) bool {
	if status, isStatus := errors.AsType[*transport.StatusError](err); isStatus {
		return status.StatusCode >= http.StatusInternalServerError
	}

	_, isSyntax := errors.AsType[*json.SyntaxError](err)
	_, isType := errors.AsType[*json.UnmarshalTypeError](err)

	return isSyntax || isType
}

// appendCause adds the next cause of a chain, unless it only repeats the
// one before it. Layers of the standard library wrap each other by
// prefixing, so that a chain reads "dial tcp 127.0.0.1:1: connect:
// connection refused", "connect: connection refused", "connection refused":
// of two neighbors where one contains the other, the longer one says
// everything the shorter one does and is the one that is kept.
func appendCause(causes []string, text string) []string {
	if len(causes) == 0 {
		return append(causes, text)
	}

	last := causes[len(causes)-1]

	switch {
	case strings.Contains(last, text):
		return causes
	case strings.Contains(text, last):
		causes[len(causes)-1] = text

		return causes
	}

	return append(causes, text)
}

// appendDistinct appends the additions that say something items does not
// say yet. Two lines say the same when they only differ in case, spacing
// and punctuation. A layer's own pointer at the log is dropped: whether the
// log is worth a look is decided once, for the whole error.
func appendDistinct(items []string, additions []string) []string {
	seen := make(map[string]bool, len(items)+len(additions))
	for _, item := range items {
		seen[adviceKey(item)] = true
	}

	for _, addition := range additions {
		key := adviceKey(addition)
		if key == "" || seen[key] || strings.HasPrefix(addition, logHint) {
			continue
		}

		seen[key] = true

		items = append(items, addition)
	}

	return items
}
