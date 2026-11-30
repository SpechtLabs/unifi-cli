package login

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// expiryLayout is how the expiry of the created API key is shown.
const expiryLayout = "2 January 2006"

// identity is what the experimental sign-in learned about the UI account.
type identity struct {
	// apiKey is the Site Manager API key created for the account, empty
	// when it could not be created and has to be asked for.
	apiKey string

	// email is the account's e-mail address.
	email string

	// cookie is the session cookie of the sign-in.
	cookie string

	// key describes the created API key, without its secret: what
	// `unifi logout` needs to revoke it and `unifi ctx describe` shows.
	key sso.APIKey
}

// sso signs in to the UI account with e-mail, password and one-time code
// and creates a Site Manager API key, so that everything afterwards uses the
// official API. When the key cannot be created the wizard shows how to
// create one by hand and asks for it.
func (session *signIn) sso(ctx context.Context) (identity, humane.Error) {
	session.welcome(loginview.ModeSSO)

	username, usernameErr := session.username(ctx)
	if usernameErr != nil {
		return identity{}, usernameErr
	}

	password, passwordErr := session.password(ctx)
	if passwordErr != nil {
		return identity{}, passwordErr
	}

	client := session.cfg.application.SSO(session.cloudServices())

	signedIn, loginErr := session.ssoLogin(ctx, client, sso.Credentials{
		Username:    username,
		Password:    password,
		OneTimeCode: strings.TrimSpace(session.values.oneTimeCode),
	})
	if loginErr != nil {
		return identity{}, loginErr
	}

	email := signedIn.Email
	if email == "" {
		email = username
	}

	session.progressf("Signed in as %s.", email)

	name, nameErr := session.freeKeyName(ctx, client, signedIn)
	if nameErr != nil {
		return identity{}, nameErr
	}

	callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
	defer cancel()

	created, createErr := client.CreateAPIKey(callCtx, signedIn, sso.APIKeyRequest{
		Name:       name,
		Expiration: sso.KeyExpiration(session.values.keyExpiration),
	})
	if createErr == nil {
		session.progressf("Created the Site Manager API key %q, %s.", created.Name, validity(created.ExpiresAt))

		return identity{
			apiKey: created.Key,
			email:  email,
			cookie: signedIn.Cookie,
			key:    sso.APIKey{ID: created.ID, Name: created.Name, ExpiresAt: created.ExpiresAt},
		}, nil
	}

	if !session.interactive() {
		return identity{}, humane.Wrap(createErr, "The sign-in worked, but no API key could be created for the account.",
			"Create a key yourself at "+loginview.CloudKeysURL+" and sign in with `unifi login --"+flagKeyStdin+"`.")
	}

	session.warn(createErr)
	session.scope.Note(loginview.Guide(session.scope.Theme, loginview.ModeCloud, session.scope.Width) + "\n")

	return identity{email: email, cookie: signedIn.Cookie}, nil
}

// freeKeyName returns the name for the key that is about to be created, and
// deals with a key of that name the account already has. Every sign-in from
// this machine wants the same name, and without care each one would leave
// another identically named key behind.
//
// The secret of an existing key cannot be read back, so reusing it means
// replacing it: the old key is deleted and a new one created under its
// name. On the wizard the user decides; scripts replace with --replace-key.
// Otherwise the old key is kept and the new one gets a number, "unifi-cli
// (laptop) 2". A list of keys that cannot be read changes nothing: the key
// is created under the plain name, as before.
func (session *signIn) freeKeyName(ctx context.Context, client sso.Client, signedIn sso.Session) (string, humane.Error) {
	name := session.keyName()

	callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
	defer cancel()

	existing, listErr := client.ListAPIKeys(callCtx, signedIn)
	if listErr != nil {
		session.cfg.application.Logger().Debug("the account's API keys could not be listed", "error", listErr.Error())

		return name, nil
	}

	namesake := slices.IndexFunc(existing, func(key sso.APIKeyInfo) bool { return key.Name == name })
	if namesake < 0 {
		return name, nil
	}

	replace := session.values.replaceKey

	if !replace && session.interactive() {
		answer, askErr := session.prompter.Confirm(ctx, support.ConfirmRequest{
			Title: fmt.Sprintf("A key named %q already exists (%s). Replace it?", name, keyHistory(existing[namesake])),
			Description: []string{
				"Replacing deletes the old key at Ubiquiti: whatever still uses it stops working. Contexts of this account on this machine get the new key.",
				"Otherwise the old key stays and the new one is numbered.",
			},
			Default: true,
		})
		if askErr != nil {
			return "", askErr
		}

		replace = answer
	}

	if !replace {
		return numbered(name, existing), nil
	}

	if deleteErr := client.DeleteAPIKey(callCtx, signedIn, existing[namesake].ID); deleteErr != nil {
		return "", humane.Wrap(deleteErr, fmt.Sprintf("The existing API key %q could not be replaced.", name),
			"Delete it at "+loginview.CloudKeysURL+" and sign in again.",
			"Or sign in without `--"+flagReplaceKey+"` to keep it and create a numbered key.")
	}

	session.progressf("Deleted the old API key %q.", name)

	return name, nil
}

// keyHistory says when a key was created and last used.
func keyHistory(key sso.APIKeyInfo) string {
	created := "created at an unknown time"
	if !key.CreatedAt.IsZero() {
		created = "created " + key.CreatedAt.UTC().Format(expiryLayout)
	}

	if key.LastUsedAt.IsZero() {
		return created + ", never used"
	}

	return created + ", last used " + key.LastUsedAt.UTC().Format(expiryLayout)
}

// numbered returns name with the lowest number from 2 that no existing key
// has.
func numbered(name string, existing []sso.APIKeyInfo) string {
	return unique(name, func(candidate string) bool {
		return slices.ContainsFunc(existing, func(key sso.APIKeyInfo) bool { return key.Name == candidate })
	}, " ")
}

// keyName labels the API key after this machine, "unifi-cli (<short host
// name>)", so that the keys of several machines can be told apart in the UI
// account. Without a host name it is plain "unifi-cli".
func (session *signIn) keyName() string {
	hostname, lookupErr := session.cfg.hostname()
	if lookupErr != nil {
		return sso.DefaultKeyName
	}

	short, _, _ := strings.Cut(strings.TrimSpace(hostname), ".")
	if short == "" {
		return sso.DefaultKeyName
	}

	return sso.DefaultKeyName + " (" + short + ")"
}

// validity says until when a created API key works.
func validity(expiresAt time.Time) string {
	if expiresAt.IsZero() {
		return "valid until revoked"
	}

	return "valid until " + expiresAt.UTC().Format(expiryLayout)
}

// username returns the UI account's e-mail address from --username or the
// wizard.
func (session *signIn) username(ctx context.Context) (string, humane.Error) {
	if username := strings.TrimSpace(session.values.username); username != "" {
		return username, nil
	}

	if !session.interactive() {
		return "", humane.New("`unifi login --sso` needs the UI account's e-mail address, and no terminal is attached to ask for it.",
			"Pass `--"+flagUsername+" <e-mail>` together with `--"+flagPassStdin+"`.",
			"Or skip the experimental sign-in: create an API key at "+loginview.CloudKeysURL+" and use `unifi login --"+flagKeyStdin+"`.")
	}

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionUsername,
		Placeholder: "you@example.com",
	})
}

// password returns the UI account's password from standard input or the
// wizard. It is used for the sign-in and never stored.
func (session *signIn) password(ctx context.Context) (string, humane.Error) {
	if session.values.passwordStdin {
		return session.readSecret("password", flagPassStdin)
	}

	if !session.interactive() {
		return "", humane.New("`unifi login --sso` needs the UI account's password, and no terminal is attached to ask for it.",
			"Pass it on standard input with `--"+flagPassStdin+"`.",
			"Or skip the experimental sign-in: create an API key at "+loginview.CloudKeysURL+" and use `unifi login --"+flagKeyStdin+"`.")
	}

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionPass,
		Description: []string{"Sent to Ubiquiti to sign in. It is never stored."},
		Secret:      true,
	})
}

// ssoLogin signs in, asking for the one-time code when the account needs
// one and again when a typed code is rejected.
func (session *signIn) ssoLogin(ctx context.Context, client sso.Client, credentials sso.Credentials) (sso.Session, humane.Error) {
	asked := 0

	for {
		callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
		signedIn, loginErr := client.Login(callCtx, credentials)

		cancel()

		if loginErr == nil {
			return signedIn, nil
		}

		var codeRequired sso.MFARequiredError

		needsCode := errors.As(loginErr, &codeRequired)

		switch {
		case codeRequired.Rejected && !session.interactive():
			// The client says that the code was not accepted; the sign-in
			// adds how a script passes the next one, not the sentence again.
			// Its cause only says the same in other words and is left out.
			return sso.Session{}, humane.New(loginErr.Error(),
				"Codes are valid for about 30 seconds: pass the current one with `--"+flagOneTimeCode+" <code>`.")
		case needsCode && !session.interactive():
			return sso.Session{}, signInFailure(loginErr, "The UI account is protected by two-factor authentication and needs a one-time code.",
				"Pass the current code of your authenticator app with `--"+flagOneTimeCode+" <code>`.")
		case !needsCode && asked == 0, asked >= maxAttempts, !session.interactive():
			return sso.Session{}, signInFailure(loginErr, "The sign-in to the UI account failed.",
				"Check the e-mail address, the password and the one-time code.",
				"Or skip the experimental sign-in: create an API key at "+loginview.CloudKeysURL+" and run `unifi login`.")
		case codeRequired.Rejected:
			session.warn(humane.New("The one-time code was not accepted.", "Wait for the next code and type it again."))
		}

		code, askErr := session.prompter.Input(ctx, support.InputRequest{
			Title:       questionOneTimeCode,
			Description: []string{"The current 6-digit code of your authenticator app."},
			Placeholder: "123456",
		})
		if askErr != nil {
			return sso.Session{}, askErr
		}

		credentials.OneTimeCode = code
		asked++
	}
}
