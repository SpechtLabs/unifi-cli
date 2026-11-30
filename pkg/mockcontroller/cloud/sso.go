package cloud

import (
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
	case login.User != DemoUsername || login.Password != DemoPassword:
		writeError(writer, http.StatusUnauthorized, "AUTHENTICATION_FAILED", "Invalid username or password.")
	case login.Token == "":
		writeJSON(writer, statusMFARequired, map[string]any{
			"required":       "2fa",
			"authenticators": []map[string]any{{"id": "demo-totp", "type": "totp"}},
		})
	case login.Token != DemoOneTimeCode:
		writeError(writer, http.StatusUnauthorized, "MFA_TOKEN_INVALID", "Invalid 2FA token.")
	default:
		http.SetCookie(writer, &http.Cookie{
			Name:     SessionCookieName,
			Value:    DemoSessionToken,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		writeJSON(writer, http.StatusOK, map[string]any{
			"uuid":       DemoAccountID,
			"email":      DemoUsername,
			"username":   "demo",
			"first_name": "Demo",
			"last_name":  "User",
		})
	}
}
