package sso

import (
	"encoding/json"
	"net/http"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
)

// statusMFARequired is the non-standard HTTP status the sign-in service
// answers with while a one-time code is missing.
const statusMFARequired = 499

// loginRequest is the JSON body of the sign-in call.
type loginRequest struct {
	User       string `json:"user"`
	Password   string `json:"password"`
	Token      string `json:"token"`
	RememberMe bool   `json:"rememberMe"`
}

// sessionFrom builds the session from a successful sign-in reply.
//
// Assumption: the account is the top-level JSON object, or nested under
// "user" or "data". The identifier is "uuid" or "id"; the display name is
// built from "first_name" and "last_name" and falls back to "username" and
// the e-mail address.
func sessionFrom(reply reply) (sso.Session, humane.Error) {
	if reply.cookie == "" {
		return sso.Session{}, humane.New("The sign-in service accepted the credentials but returned no session cookie.",
			"The undocumented sign-in flow may have changed; update unifi-cli.", adviceAPIKeyLogin,
		)
	}

	account := accountObject(reply.body)
	email := text(account, "email")
	name := strings.TrimSpace(text(account, "first_name", "firstName") + " " + text(account, "last_name", "lastName"))

	if name == "" {
		name = firstNonEmpty(text(account, "username", "name"), email)
	}

	return sso.Session{
		AccountID: text(account, "uuid", "id"),
		Email:     email,
		Name:      name,
		Cookie:    reply.cookie,
	}, nil
}

// accountObject finds the account object in a sign-in response body. A body
// that is not a JSON object yields an empty account rather than a failure,
// because the cookie is what makes the session usable.
func accountObject(body []byte) map[string]any {
	root := map[string]any{}
	if decodeErr := json.Unmarshal(body, &root); decodeErr != nil {
		return map[string]any{}
	}

	for _, key := range []string{"user", "data"} {
		if nested, isObject := root[key].(map[string]any); isObject {
			return nested
		}
	}

	return root
}

// loginFailure maps a sign-in reply that is not 200 to a humane error.
func loginFailure(reply reply, codeSupplied bool) humane.Error {
	switch {
	case needsOneTimeCode(reply):
		return mfaError(codeSupplied)
	case reply.status == http.StatusUnauthorized || reply.status == http.StatusForbidden:
		return humane.Wrap(statusCause(reply.status), "The UI account rejected the e-mail address or the password.",
			"Check the password; sign in at https://account.ui.com to confirm that it works.",
			"Wait a few minutes if the account was locked after several failed attempts.",
			adviceAPIKeyLogin,
		)
	case reply.status == http.StatusTooManyRequests:
		return humane.Wrap(statusCause(reply.status), "The sign-in service is rate limiting sign-in attempts.",
			"Wait "+retryAfterText(reply.retryAfter)+" before trying again.", adviceAPIKeyLogin,
		)
	case reply.status >= http.StatusInternalServerError:
		return humane.Wrap(statusCause(reply.status), "The sign-in service is having trouble answering right now.",
			"Wait a moment and retry; check https://status.ui.com for an ongoing incident.", adviceAPIKeyLogin,
		)
	default:
		return humane.Wrap(statusCause(reply.status), "The sign-in service refused the sign-in request.",
			"The undocumented sign-in flow may have changed; update unifi-cli.", adviceAPIKeyLogin,
		)
	}
}

// mfaError reports that a one-time code is missing or was rejected. Both
// carry sso.MFARequiredError as their cause so callers prompt (again).
func mfaError(codeSupplied bool) humane.Error {
	if codeSupplied {
		return humane.Wrap(sso.MFARequiredError{Rejected: true}, "The one-time code was not accepted.",
			"Enter the current code of the authenticator app; codes expire after 30 seconds.",
			"Check that the clock of the phone running the authenticator app is correct.",
			adviceAPIKeyLogin,
		)
	}

	return humane.Wrap(sso.MFARequiredError{}, "The UI account requires a one-time code to sign in.",
		"Enter the current code of the authenticator app when prompted.", adviceAPIKeyLogin,
	)
}

// needsOneTimeCode reports whether a failed sign-in asks for a second
// factor.
//
// Assumption: the service answers HTTP 499, or a 4xx whose JSON body has a
// "required" field naming the factor (for example "2fa") or whose error
// code or message mentions MFA, 2FA, TOTP or a one-time code.
func needsOneTimeCode(reply reply) bool {
	if reply.status == statusMFARequired {
		return true
	}

	if reply.status < http.StatusBadRequest || reply.status >= http.StatusInternalServerError {
		return false
	}

	body := map[string]any{}
	if decodeErr := json.Unmarshal(reply.body, &body); decodeErr != nil {
		return false
	}

	if text(body, "required") != "" && mentionsSecondFactor(text(body, "required")) {
		return true
	}

	for _, key := range []string{"code", "error", "message", "detail"} {
		if mentionsSecondFactor(text(body, key)) {
			return true
		}
	}

	return false
}

// mentionsSecondFactor reports whether a server-supplied text talks about a
// second factor.
func mentionsSecondFactor(value string) bool {
	value = strings.ToLower(value)

	for _, marker := range []string{"2fa", "mfa", "totp", "two-factor", "two factor", "one-time", "otp"} {
		if strings.Contains(value, marker) {
			return true
		}
	}

	return false
}

// text returns the first non-blank string stored under one of the keys.
func text(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, isString := object[key].(string); isString && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

// firstNonEmpty returns the first value that is not blank.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}
