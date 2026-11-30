package logout

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// revokeTimeout bounds the call that deletes an API key at Ubiquiti.
const revokeTimeout = 30 * time.Second

// questionSignIn is the title of the question that precedes a new sign-in.
const questionSignIn = "Sign in to your UI account to revoke the key?"

// signOut is one run of the command.
type signOut struct {
	scope    *support.Scope
	cfg      *config
	values   *flags
	prompter support.Prompter
}

// revocableKey is an API key a sign-in created, whose account the sign-out
// is about to remove.
type revocableKey struct {
	// account is the account entry that records the key.
	account appconfig.Account

	// cloud tells how the UI account service of the account is reached.
	cloud app.Cloud
}

// revocation is what became of the keys of the removed accounts.
type revocation struct {
	// revoked names the keys that were revoked at Ubiquiti.
	revoked []string

	// kept names the keys that are still valid at Ubiquiti.
	kept []string

	// failure is set when --revoke-key was given and a key was kept.
	failure error
}

// hints tells the user what became of each key.
func (outcome revocation) hints() []string {
	hints := make([]string, 0, len(outcome.revoked)+len(outcome.kept))

	for _, name := range outcome.revoked {
		hints = append(hints, fmt.Sprintf("Revoked the API key %q at Ubiquiti.", name))
	}

	for _, name := range outcome.kept {
		hints = append(hints, fmt.Sprintf("The API key %q is still valid at Ubiquiti. Delete it at %s when it should stop working.", name, keysURL))
	}

	return hints
}

// confirm asks whether to sign out, unless --yes was given. On a terminal
// it asks like every other question of the command; without one it refuses
// like every confirmation does.
func (session *signOut) confirm(question string) humane.Error {
	yes, _ := session.scope.Cmd.Flags().GetBool(support.FlagYes)
	if yes || session.prompter == nil {
		return session.scope.Confirm(question)
	}

	confirmed, askErr := session.prompter.Confirm(session.scope.Context(), support.ConfirmRequest{Title: question})
	if askErr != nil {
		return askErr
	}

	if !confirmed {
		return humane.New("The sign-out was not confirmed, so nothing was changed.",
			"Run the command again and answer `y`, or pass `--yes`.")
	}

	return nil
}

// revocableKeys lists the keys created by a sign-in whose accounts no
// context will use once the named contexts are gone.
func revocableKeys(file appconfig.File, names []string) []revocableKey {
	remaining := file
	remaining.Accounts = slices.Clone(file.Accounts)
	remaining.Controllers = slices.Clone(file.Controllers)
	remaining.Contexts = slices.Clone(file.Contexts)

	keys := []revocableKey{}

	for _, name := range names {
		removed, _ := remaining.DeleteContext(name)

		for _, accountName := range removed {
			if account, _ := file.Account(accountName); account.KeyID != "" {
				keys = append(keys, revocableKey{account: account, cloud: cloudOf(file, accountName)})
			}
		}
	}

	return keys
}

// cloudOf tells how the UI account service of an account is reached: like
// the cloud of a controller the account is used with.
func cloudOf(file appconfig.File, accountName string) app.Cloud {
	for _, entry := range file.Contexts {
		if entry.Account != accountName {
			continue
		}

		if controller, found := file.Controller(entry.Controller); found {
			return app.CloudOf(controller)
		}
	}

	return app.Cloud{}
}

// revokeKeys decides for every key a sign-in created whether to revoke it,
// and does so. --keep-key and --revoke-key decide without a question; on a
// terminal the user is asked; otherwise, and with --yes, the key is kept and
// the user is told where to delete it.
func (session *signOut) revokeKeys(file appconfig.File, names []string) revocation {
	outcome := revocation{revoked: []string{}, kept: []string{}}

	for _, key := range revocableKeys(file, names) {
		name := key.account.KeyName
		if name == "" {
			name = key.account.KeyID
		}

		if !session.wantsRevocation(name) {
			outcome.kept = append(outcome.kept, name)

			continue
		}

		revoked, revokeErr := session.revoke(key)
		if revoked {
			outcome.revoked = append(outcome.revoked, name)

			continue
		}

		outcome.kept = append(outcome.kept, name)

		switch {
		case revokeErr == nil:
		case !session.values.revoke:
			session.warn(revokeErr)
		case outcome.failure == nil:
			// One error is displayed: the first tells the story, and the
			// hints list every key that was kept.
			outcome.failure = humane.Wrap(revokeErr,
				fmt.Sprintf("The sign-out went through, but the API key %q could not be revoked.", name),
				fmt.Sprintf("Delete the key at %s.", keysURL))
		}
	}

	return outcome
}

// wantsRevocation decides whether a key is to be revoked: by the flags, or
// by asking when there is a terminal and --yes did not rule questions out.
func (session *signOut) wantsRevocation(name string) bool {
	yes, _ := session.scope.Cmd.Flags().GetBool(support.FlagYes)

	if session.values.revoke || session.values.keep || yes || session.prompter == nil {
		return session.values.revoke
	}

	answer, askErr := session.prompter.Confirm(session.scope.Context(), support.ConfirmRequest{
		Title:       fmt.Sprintf("Also revoke the API key %q at Ubiquiti?", name),
		Description: []string{"`unifi login --sso` created this key for this machine. Once revoked it stops working everywhere."},
		Default:     true,
	})

	return askErr == nil && answer
}

// revoke deletes one key at Ubiquiti. It first uses the session saved at
// sign-in; that session expires, so when it is refused the user signs in
// again, if there is a terminal to ask on and they agree. It reports false
// without an error when the user declined.
func (session *signOut) revoke(key revocableKey) (bool, humane.Error) {
	ctx := session.scope.Context()
	client := session.cfg.application.SSO(key.cloud)

	saved := sso.Session{Email: key.account.Email}
	if secret, secretErr := session.cfg.application.Credentials().Get(ctx, key.account.Name); secretErr == nil {
		saved.Cookie = secret.Cookie
	}

	reason := "No UI session was saved at sign-in."

	if saved.Cookie != "" {
		deleteErr := session.deleteKey(ctx, client, saved, key.account.KeyID)

		switch status := statusOf(deleteErr); {
		case deleteErr == nil, status == http.StatusNotFound:
			// Deleted now, or already gone at Ubiquiti: revoked either way.
			return true, nil
		case status != http.StatusUnauthorized && status != http.StatusForbidden:
			// The session was not refused: the service could not be reached
			// or is failing. Signing in again would meet the same problem.
			// Its own message says which: it is reported as it is.
			return false, deleteErr
		}

		reason = "The UI session saved at sign-in has expired."
	}

	if session.prompter == nil {
		return false, humane.New(reason+" Revoking the key needs a new sign-in, and no terminal is attached to ask for the password.",
			"Run `unifi logout --revoke-key` on a terminal before signing out in scripts.",
			fmt.Sprintf("Or delete the key at %s.", keysURL))
	}

	again, askErr := session.prompter.Confirm(ctx, support.ConfirmRequest{
		Title:       questionSignIn,
		Description: []string{reason + " Your password is sent to Ubiquiti and never stored."},
		Default:     true,
	})
	if askErr != nil || !again {
		return false, nil
	}

	signedIn, signInErr := support.UISignIn(ctx, session.prompter, client, key.account.Email, func(problem humane.Error) { session.warn(problem) })
	if signInErr != nil {
		if errors.Is(signInErr, context.Canceled) {
			return false, nil
		}

		return false, signInErr
	}

	if deleteErr := session.deleteKey(ctx, client, signedIn, key.account.KeyID); deleteErr != nil {
		return false, deleteErr
	}

	return true, nil
}

// deleteKey deletes a key with a session of the UI account.
func (session *signOut) deleteKey(ctx context.Context, client sso.Client, signedIn sso.Session, id string) humane.Error {
	callCtx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()

	return client.DeleteAPIKey(callCtx, signedIn, id)
}

// warn shows a problem the sign-out carries on from.
func (session *signOut) warn(problem error) {
	message, advice, _ := support.Explain(problem)
	session.scope.Note(notice.Warning(session.scope.Theme, message, advice...).Render(session.scope.Width))
}

// statusOf returns the HTTP status behind a failure of the account service,
// or zero when the failure is not an answer of the service at all, such as
// a connection that could not be made.
func statusOf(err error) int {
	var answered interface{ StatusCode() int }
	if err == nil || !errors.As(err, &answered) {
		return 0
	}

	return answered.StatusCode()
}
