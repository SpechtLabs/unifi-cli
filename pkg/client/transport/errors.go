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

// Error implements error.
func (statusError *StatusError) Error() string {
	text := fmt.Sprintf("%s %s returned HTTP %d", statusError.Method, statusError.Path, statusError.StatusCode)
	if statusError.Message != "" {
		text += ": " + statusError.Message
	}

	return text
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

func truncate(text string) string {
	if strings.HasPrefix(text, "<") {
		return ""
	}

	if len(text) > maxMessageLength {
		return text[:maxMessageLength] + "…"
	}

	return text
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
		return humane.Wrap(statusError, fmt.Sprintf("The controller does not know %q.", statusError.Path),
			"Check that the object still exists; it may have been deleted in the meantime.",
			"Update the UniFi Network application: the official API needs Network 9.0 or newer, and newer endpoints need newer versions.",
			"Run `unifi ctx get` to check that the context points at the Network application of the right controller.")
	case statusError.StatusCode == http.StatusTooManyRequests:
		return humane.Wrap(statusError, "The controller is rate limiting requests.",
			"Wait a minute and try again.",
			"Reduce how often scripts call the CLI against this controller.")
	case statusError.StatusCode >= http.StatusInternalServerError:
		return humane.Wrap(statusError, fmt.Sprintf("The controller failed to handle the request (HTTP %d).", statusError.StatusCode),
			"Try again in a moment; the Network application may be restarting or updating.",
			"Check the controller's health in its web interface, and its server log if the problem persists.")
	default:
		return humane.Wrap(statusError, fmt.Sprintf("The controller rejected the request (HTTP %d).", statusError.StatusCode),
			"Read the controller's message above and correct the values you sent.",
			"Run the command with `--help` to check the expected arguments.")
	}
}

// transportProblem maps a failure to reach the server to a humane error.
func transportProblem(err error, baseURL string) humane.Error {
	var dnsError *net.DNSError

	switch {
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
