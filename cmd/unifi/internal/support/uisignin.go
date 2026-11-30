package support

import (
	"context"
	"errors"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
)

// The titles of the questions of a sign-in to the UI account. `unifi login
// --sso` and `unifi logout` ask the same ones.
const (
	QuestionUsername    = "E-mail address of your UI account"
	QuestionPass        = "Password"
	QuestionOneTimeCode = "One-time code"
)

// uiSignInTimeout bounds one sign-in attempt.
const uiSignInTimeout = 30 * time.Second

// uiSignInAttempts is how often a rejected one-time code may be typed again.
const uiSignInAttempts = 3

// UISignIn signs in to the UI account on the terminal: it asks for the
// e-mail address unless username names it, for the password, and for the
// one-time code when the account needs one, again when a code is rejected.
// warn shows a rejected code before the next question. The password is used
// for the sign-in and never stored.
func UISignIn(ctx context.Context, prompter Prompter, client sso.Client, username string, warn func(problem humane.Error)) (sso.Session, humane.Error) {
	if username == "" {
		answer, askErr := prompter.Input(ctx, InputRequest{Title: QuestionUsername, Placeholder: "you@example.com"})
		if askErr != nil {
			return sso.Session{}, askErr
		}

		username = answer
	}

	password, askErr := prompter.Input(ctx, InputRequest{
		Title:       QuestionPass,
		Description: []string{"Sent to Ubiquiti to sign in as " + username + ". It is never stored."},
		Secret:      true,
	})
	if askErr != nil {
		return sso.Session{}, askErr
	}

	credentials := sso.Credentials{Username: username, Password: password}

	for asked := 0; ; asked++ {
		callCtx, cancel := context.WithTimeout(ctx, uiSignInTimeout)
		signedIn, loginErr := client.Login(callCtx, credentials)

		cancel()

		if loginErr == nil {
			return signedIn, nil
		}

		_, needsCode := errors.AsType[sso.MFARequiredError](loginErr)
		if !needsCode || asked >= uiSignInAttempts {
			return sso.Session{}, humane.Wrap(loginErr, "The sign-in to the UI account failed.",
				"Check the e-mail address, the password and the one-time code, then try again.")
		}

		if credentials.OneTimeCode != "" && warn != nil {
			warn(humane.New("The one-time code was not accepted.", "Wait for the next code and type it again."))
		}

		code, codeErr := prompter.Input(ctx, InputRequest{
			Title:       QuestionOneTimeCode,
			Description: []string{"The current 6-digit code of your authenticator app."},
			Placeholder: "123456",
		})
		if codeErr != nil {
			return sso.Session{}, codeErr
		}

		credentials.OneTimeCode = code
	}
}
