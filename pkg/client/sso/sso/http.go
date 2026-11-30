package sso

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

// reply is what the client keeps of an HTTP response.
type reply struct {
	// status is the HTTP status code.
	status int

	// body is the response body.
	body []byte

	// cookie holds every cookie the response set, as a Cookie header value
	// ("name=value; other=value").
	cookie string

	// retryAfter is the Retry-After header.
	retryAfter string
}

// call describes one request to the UI account services.
type call struct {
	// method is the HTTP method.
	method string

	// target is the absolute URL.
	target string

	// cookie authenticates the request when it is not empty.
	cookie string

	// payload is sent as the JSON body when it is not nil.
	payload any

	// idempotent says that repeating the call is harmless, which allows
	// retries.
	idempotent bool

	// fromWebApp adds the Origin and Referer headers of the Site Manager
	// web app, whose backend the key endpoints are.
	fromWebApp bool
}

// send performs a call and returns the reply whatever its status. Only the
// path, the status and the duration are logged; bodies and headers hold
// secrets.
//
// A call that is not idempotent (the sign-in, the creation of a key) is
// sent exactly once: after a 5xx or a dropped connection nobody knows
// whether the service acted on it. An idempotent call is retried on 429,
// 502, 503, 504 and dropped connections.
func (client *Client) send(ctx context.Context, sent call) (reply, humane.Error) {
	exchange, buildErr := client.newExchange(sent)
	if buildErr != nil {
		return reply{}, buildErr
	}

	answer, sendErr := client.exchanger.Send(ctx, exchange)
	if sendErr != nil {
		return reply{}, sendErr
	}

	return reply{
		status:     answer.StatusCode,
		body:       answer.Body,
		cookie:     cookieHeader(answer.Cookies),
		retryAfter: answer.Header.Get("Retry-After"),
	}, nil
}

// newExchange builds the HTTP exchange of a call.
func (client *Client) newExchange(sent call) (transport.Exchange, humane.Error) {
	if _, parseErr := url.Parse(sent.target); parseErr != nil {
		// The cause is left out: it quotes the whole address.
		return transport.Exchange{}, humane.New(fmt.Sprintf("The address %q is not a valid URL.", redactURL(sent.target)),
			"Check the SSO and cloud URLs of the active context in the unifi-cli configuration.",
		)
	}

	exchange := transport.Exchange{
		Method:     sent.method,
		URL:        sent.target,
		Header:     http.Header{"Accept": []string{"application/json"}},
		Idempotent: sent.idempotent,
	}

	if sent.payload != nil {
		encoded, encodeErr := json.Marshal(sent.payload)
		if encodeErr != nil {
			return transport.Exchange{}, humane.Wrap(encodeErr, "The request could not be encoded as JSON.",
				"Report the problem at https://github.com/spechtlabs/unifi-cli/issues.",
			)
		}

		exchange.Body = encoded
	}

	if sent.cookie != "" {
		exchange.Header.Set("Cookie", sent.cookie)
	}

	if sent.fromWebApp {
		exchange.Header.Set("Origin", WebAppOrigin)
		exchange.Header.Set("Referer", WebAppOrigin+"/")
	}

	return exchange, nil
}

// cookieHeader joins the cookies a response set into a Cookie header value.
// Every cookie is kept whatever its domain or path: which ones carry the
// session is not documented, and the key service on another ui.com host
// needs the ones scoped to ui.com (UBIC_AUTH at the time of writing).
func cookieHeader(cookies []*http.Cookie) string {
	pairs := make([]string, 0, len(cookies))

	for _, cookie := range cookies {
		if cookie.Name == "" || cookie.Value == "" {
			continue
		}

		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}

	return strings.Join(pairs, "; ")
}

// statusCause is the cause recorded for an unexpected HTTP status.
type statusCause int

// Error implements error.
func (status statusCause) Error() string {
	return fmt.Sprintf("the service answered with HTTP status %d", int(status))
}

// StatusCode returns the HTTP status the service answered with. Callers that
// need to tell an expired session from an outage find it in an error's cause
// chain with errors.As and an interface that has this method.
func (status statusCause) StatusCode() int {
	return int(status)
}

// retryAfterText renders a Retry-After header for advice; a missing header
// becomes "a few minutes".
func retryAfterText(retryAfter string) string {
	if text := transport.RetryAfterText(retryAfter); text != "" {
		return text
	}

	return "a few minutes"
}

// redactURL drops everything but scheme, host and path from an address.
func redactURL(target string) string {
	parsed, parseErr := url.Parse(target)
	if parseErr != nil {
		return "(unparseable)"
	}

	return parsed.Scheme + "://" + parsed.Host + parsed.Path
}
