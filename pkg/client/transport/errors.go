package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// maxMessageLength caps the server message kept in a StatusError.
const maxMessageLength = 300

// StatusError is a response with a non-2xx status. It sits in the cause chain
// of the humane error Do returns, so callers branch on it with errors.As.
type StatusError struct {
	// StatusCode is the HTTP status code.
	StatusCode int

	// Method is the HTTP method of the failed request.
	Method string

	// Path is the request path below the client's base URL.
	Path string

	// Message is the server's own explanation, empty when it sent none.
	Message string
}

// Error implements error. The text is what a person reads below the
// problem, so it gives the controller's own explanation in plain words and
// leaves method, path and status code to the log and to the fields.
func (statusError *StatusError) Error() string {
	if explanation := PlainMessage(statusError.Message); explanation != "" {
		return "the controller says: " + explanation
	}

	return fmt.Sprintf("the controller answered with status %d (%s) and no explanation", statusError.StatusCode, http.StatusText(statusError.StatusCode))
}

// legacyCodePrefix starts the error codes of the controller's internal API.
const legacyCodePrefix = "api.err."

// plainCodes maps error codes of the controller's internal API to sentences.
var plainCodes = map[string]string{
	"NoPermission":        "this API key is read-only or may not do this",
	"LoginRequired":       "the API key or session is not accepted",
	"Invalid":             "the request is not valid",
	"InvalidObject":       "the object is not valid",
	"InvalidPayload":      "the request is not valid",
	"InvalidArgs":         "the request is not valid",
	"NotFound":            "the object does not exist",
	"ObjectNotFound":      "the object does not exist",
	"IdInvalid":           "the object does not exist",
	"NameDuplicated":      "the name is already in use",
	"NoSiteContext":       "the site does not exist or is not accessible",
	"InvalidSite":         "the site does not exist or is not accessible",
	"UnknownDevice":       "the device is not known",
	"UnknownUser":         "the client is not known",
	"UnknownStation":      "the client is not known",
	"InvalidPortIdx":      "the device has no such port",
	"PortPoeNotSupported": "the port does not supply PoE",
	"ObjectReferredBy":    "the object is still in use by another object",
	"CannotDeleteObject":  "the object is built in and cannot be deleted",
}

// PlainMessage turns a server message into words a person can read: an
// error code of the internal API such as "api.err.NoPermission" becomes a
// sentence, an unknown code is spelled out, and any other message is kept.
func PlainMessage(message string) string {
	code, isCode := strings.CutPrefix(strings.TrimSpace(message), legacyCodePrefix)
	if !isCode {
		return strings.TrimSpace(message)
	}

	if sentence, known := plainCodes[code]; known {
		return sentence
	}

	// "SomethingNew" reads as "something new".
	var words strings.Builder

	for index, letter := range code {
		if unicode.IsUpper(letter) && index > 0 {
			words.WriteByte(' ')
		}

		words.WriteRune(unicode.ToLower(letter))
	}

	return words.String()
}

// IsStatus reports whether err carries a StatusError with the given code.
func IsStatus(err error, statusCode int) bool {
	var statusError *StatusError
	if !errors.As(err, &statusError) {
		return false
	}

	return statusError.StatusCode == statusCode
}

// IsNotFound reports whether err carries a 404 StatusError.
func IsNotFound(err error) bool {
	return IsStatus(err, http.StatusNotFound)
}

// serverMessage extracts the explanation from an error response body. It
// understands the official API ({"message":…}), the internal API
// ({"meta":{"msg":…}}) and the cloud API ({"error":{"message":…}}).
func serverMessage(body []byte) string {
	var envelope struct {
		Message string `json:"message"`
		Meta    struct {
			Msg string `json:"msg"`
		} `json:"meta"`
		Error json.RawMessage `json:"error"`
	}

	if json.Unmarshal(body, &envelope) != nil {
		return truncate(strings.TrimSpace(string(body)))
	}

	if envelope.Message != "" {
		return truncate(envelope.Message)
	}

	if envelope.Meta.Msg != "" {
		return truncate(envelope.Meta.Msg)
	}

	return truncate(nestedErrorMessage(envelope.Error))
}

// nestedErrorMessage reads {"error":"…"} and {"error":{"message":"…"}}.
func nestedErrorMessage(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}

	var nested struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &nested) == nil {
		return nested.Message
	}

	return ""
}

// truncate shortens a server message to maxMessageLength bytes without
// cutting a character in half, and drops HTML pages altogether.
func truncate(text string) string {
	if strings.HasPrefix(text, "<") {
		return ""
	}

	if len(text) <= maxMessageLength {
		return text
	}

	cut := maxMessageLength
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut] + "…"
}

// RedirectError is a redirect that was not followed, because it leads to
// another origin (and would carry the credentials there) or because the
// server keeps redirecting.
type RedirectError struct {
	// From is the origin the request was sent to, as scheme://host:port.
	From string

	// To is the origin the server redirected to.
	To string

	// Loop reports that the redirect stayed on the origin but was one of
	// too many in a row.
	Loop bool
}

// Error implements error.
func (redirectError *RedirectError) Error() string {
	if redirectError.Loop {
		return "too many redirects on " + redirectError.From
	}

	return "refused the redirect from " + redirectError.From + " to another origin, " + redirectError.To
}

// TooLargeError is a response that exceeds what the client is willing to
// read into memory.
type TooLargeError struct {
	// Limit is the largest accepted response body in bytes.
	Limit int64
}

// Error implements error.
func (tooLarge *TooLargeError) Error() string {
	return fmt.Sprintf("the response is larger than %d MiB", tooLarge.Limit>>20)
}

// problem maps the failed response to a humane error.
func (statusError *StatusError) problem() humane.Error {
	switch {
	case statusError.StatusCode == http.StatusUnauthorized:
		return humane.Wrap(statusError, "The controller rejected the API key.",
			"Run `unifi login` to store a valid API key for this controller.",
			"Check in the UniFi Network application under Settings → Control Plane → Integrations that the key still exists and has not expired.")
	case statusError.StatusCode == http.StatusForbidden:
		return humane.Wrap(statusError, "The API key is not allowed to do this.",
			"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
			"Run `unifi login` to switch to a different API key.")
	case statusError.StatusCode == http.StatusNotFound:
		return humane.Wrap(statusError, "The controller does not know the requested object or endpoint.",
			"Check that the object still exists; it may have been deleted in the meantime.",
			"Update the UniFi Network application: the official API needs Network 9.0 or newer, and newer endpoints need newer versions.",
			"Run `unifi ctx get` to check that the context points at the Network application of the right controller.")
	case statusError.StatusCode == http.StatusTooManyRequests:
		return humane.Wrap(statusError, "The controller is rate limiting requests.",
			"Wait a minute and try again.",
			"Reduce how often scripts call the CLI against this controller.")
	case statusError.StatusCode >= http.StatusInternalServerError:
		return humane.Wrap(statusError, "The controller failed to handle the request.",
			"Try again in a moment; the Network application may be restarting or updating.",
			"Check the controller's health in its web interface, and its server log if the problem persists.")
	default:
		return humane.Wrap(statusError, "The controller rejected the request.",
			"Correct the values the controller did not accept and run the command again.",
			"Run the command with `--help` to check the expected arguments.")
	}
}

// transportProblem maps a failure to reach the server to a humane error.
func transportProblem(err error, baseURL string) humane.Error {
	var dnsError *net.DNSError

	var redirectError *RedirectError

	switch {
	case errors.As(err, &redirectError) && redirectError.Loop:
		return humane.Wrap(redirectError, fmt.Sprintf("The server at %q keeps redirecting.", redirectError.From),
			"Check the controller address with `unifi ctx get`; it may point at a login page instead of the API.")
	case errors.As(err, &redirectError):
		return humane.Wrap(redirectError, fmt.Sprintf("The server redirected the request to %q, and the API key is not sent to another address.", redirectError.To),
			"Check the controller address with `unifi ctx get`; if the controller moved, set the new address (scheme, host and port must match).",
			"If you are on a guest or hotel network, sign in to its captive portal first.",
			"If a proxy sits between you and the controller, check that it forwards to the controller instead of redirecting.")
	case errors.Is(err, context.Canceled):
		return humane.Wrap(err, "The request was canceled.",
			"Run the command again if you did not mean to interrupt it.")
	case isCertificateError(err):
		return humane.Wrap(err, fmt.Sprintf("The TLS certificate of %q is not trusted.", baseURL),
			"If the controller uses its factory self-signed certificate, set `insecureSkipTlsVerify: true` for it in the configuration or pass `--insecure-skip-tls-verify`.",
			"Better: export the controller's certificate and set it as `caFile` in the controller's configuration.",
			"Check that the address matches the names in the certificate; an IP address may not be covered when the certificate names a hostname.")
	case errors.As(err, &dnsError):
		return humane.Wrap(err, fmt.Sprintf("The controller's hostname in %q cannot be resolved.", baseURL),
			"Check the address for typos with `unifi ctx get`.",
			"Check your DNS and that you are connected to the network or VPN the controller lives in.")
	case isTimeout(err):
		return humane.Wrap(err, fmt.Sprintf("The controller at %q did not answer in time.", baseURL),
			"Check that the controller is powered on and reachable from this machine, for example with `ping`.",
			"Connect to the VPN if the controller is only reachable inside your network.",
			"Run `unifi ctx get` to check the address.")
	case errors.Is(err, syscall.ECONNREFUSED):
		return humane.Wrap(err, fmt.Sprintf("The controller at %q refused the connection.", baseURL),
			"Check the address and port with `unifi ctx get`; UniFi OS consoles listen on 443, self-hosted controllers on 8443.",
			"Check that the Network application is running.")
	default:
		return humane.Wrap(err, fmt.Sprintf("The controller at %q cannot be reached.", baseURL),
			"Check the address with `unifi ctx get`.",
			"Check your network connection and that a required VPN is connected.",
			"Try again; the connection may have dropped while the controller restarted.")
	}
}

func isCertificateError(err error) bool {
	var (
		unknownAuthority x509.UnknownAuthorityError
		hostname         x509.HostnameError
		invalid          x509.CertificateInvalidError
		verification     *tls.CertificateVerificationError
	)

	return errors.As(err, &unknownAuthority) || errors.As(err, &hostname) ||
		errors.As(err, &invalid) || errors.As(err, &verification)
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var netError net.Error

	return errors.As(err, &netError) && netError.Timeout()
}
