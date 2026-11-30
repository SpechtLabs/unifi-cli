package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
)

// statusMFARequired is the status the sign-in answers with while the
// one-time code is missing.
const statusMFARequired = 499

// maxRequestBytes bounds the request bodies the server reads.
const maxRequestBytes = 1 << 20

// loginRequest is the body of a sign-in request.
type loginRequest struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Token    string `json:"token"`
}

// handleLogin serves POST /api/sso/v1/login for the demo account. A wrong
// password answers 401, a missing one-time code 499 with "required":"2fa",
// a wrong one-time code 401 with an MFA error code.
func (server *Server) handleLogin(writer http.ResponseWriter, request *http.Request) {
	login := loginRequest{}

	if decodeErr := json.NewDecoder(io.LimitReader(request.Body, maxRequestBytes)).Decode(&login); decodeErr != nil {
		writeError(writer, http.StatusBadRequest, "bad_request", "The request body is not valid JSON.")

		return
	}

	switch {
	case server.signInDisabled:
		writeError(writer, http.StatusForbidden, "SIGN_IN_DISABLED",
			"Sign-in is disabled on this demo server: it is reachable from other machines and has no credentials of its own. Use an API key.")
	case !sameSecret(login.User, server.credentials.Username) || !sameSecret(login.Password, server.credentials.Password):
		writeError(writer, http.StatusUnauthorized, "AUTHENTICATION_FAILED", "Invalid username or password.")
	case login.Token == "":
		writeJSON(writer, statusMFARequired, map[string]any{
			"required":       "2fa",
			"authenticators": []map[string]any{{"id": "demo-totp", "type": "totp"}},
		})
	case !sameSecret(login.Token, server.credentials.OneTimeCode):
		writeError(writer, http.StatusUnauthorized, "MFA_TOKEN_INVALID", "Invalid 2FA token.")
	default:
		http.SetCookie(writer, &http.Cookie{
			Name:     SessionCookieName,
			Value:    SessionToken(server.apiKey),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		writeJSON(writer, http.StatusOK, map[string]any{
			"uuid":       DemoAccountID,
			"email":      server.credentials.Username,
			"username":   "demo",
			"first_name": "Demo",
			"last_name":  "User",
		})
	}
}

// sameSecret compares two secrets without revealing through timing where
// they differ.
func sameSecret(given, expected string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(expected)) == 1
}

// sessionLabel separates the session token from other uses of the key.
const sessionLabel = "unifi-mock session cookie"

// SessionToken returns the value of the session cookie a fake cloud with
// this API key sets at sign-in and accepts afterwards. It is an HMAC of a
// fixed label under the key, so it is stable across restarts, different for
// every key, and cannot be computed without the key it would hand out.
func SessionToken(apiKey string) string {
	mac := hmac.New(sha256.New, []byte(apiKey))
	_, _ = mac.Write([]byte(sessionLabel))

	return hex.EncodeToString(mac.Sum(nil))
}

// validSession reports whether a cookie value is the server's session
// token, compared in constant time.
func (server *Server) validSession(value string) bool {
	return hmac.Equal([]byte(value), []byte(SessionToken(server.apiKey)))
}
