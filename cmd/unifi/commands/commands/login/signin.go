package login

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	credentialenv "github.com/spechtlabs/unifi-cli/pkg/credential/env"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// validationTimeout bounds the calls that check an API key, a console and
// its sites.
const validationTimeout = 30 * time.Second

// maxAttempts is how often a rejected API key or one-time code may be typed
// again before the sign-in gives up.
const maxAttempts = 3

// maxSecretBytes bounds what is read from standard input as a secret.
const maxSecretBytes = 64 << 10

// The titles of the wizard's questions.
const (
	questionKey         = "API key"
	questionBrowser     = "Open the API keys page in your browser?"
	questionConsole     = "Which console do you want to manage?"
	questionSite        = "Which site should commands use by default?"
	questionAddress     = "Controller address"
	questionInsecure    = "Continue without verifying the certificate?"
	questionUsername    = support.QuestionUsername
	questionPass        = support.QuestionPass
	questionOneTimeCode = support.QuestionOneTimeCode
)

// keySource tells where an API key came from.
type keySource int

const (
	// keyGiven is a key from a flag, standard input or the environment: it
	// is used as it is, and a rejection is final.
	keyGiven keySource = iota

	// keyAsked is a key typed into the wizard: a rejected one is asked for
	// again.
	keyAsked
)

// signIn is one run of the command.
type signIn struct {
	scope    *support.Scope
	cfg      *config
	values   *flags
	prompter support.Prompter
	welcomed bool
}

// run signs in and reports the contexts that were created.
func run(cmd *cobra.Command, cfg *config, values *flags) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	if validateErr := values.validate(); validateErr != nil {
		return validateErr
	}

	session := &signIn{scope: scope, cfg: cfg, values: values, prompter: scope.Prompter(cfg.prompter)}

	ctx, cancel := context.WithCancel(scope.Context())
	defer cancel()

	var (
		result    loginview.Result
		signInErr humane.Error
	)

	if values.local {
		result, signInErr = session.local(ctx)
	} else {
		result, signInErr = session.cloud(ctx)
	}

	if signInErr != nil {
		return signInErr
	}

	return scope.Emit(result, func() string {
		return loginview.Success(scope.Theme, result, scope.Width)
	})
}

// interactive reports whether questions can be asked.
func (session *signIn) interactive() bool {
	return session.prompter != nil
}

// welcome shows the wizard's opening once, before its first question.
func (session *signIn) welcome(mode loginview.Mode) {
	if session.welcomed || !session.interactive() {
		return
	}

	session.welcomed = true
	session.scope.Note(loginview.Welcome(session.scope.Theme, mode, session.scope.Width) + "\n")
}

// progressf reports a completed step of the wizard. Scripts get no chatter.
func (session *signIn) progressf(format string, arguments ...any) {
	if !session.interactive() {
		return
	}

	session.scope.Note(notice.Success(session.scope.Theme, fmt.Sprintf(format, arguments...)).Render(session.scope.Width))
}

// warn shows a problem the wizard recovers from, with what the user can do
// about it.
func (session *signIn) warn(problem error) {
	message, advice, _ := support.Explain(problem)
	session.scope.Note(notice.Warning(session.scope.Theme, message, advice...).Render(session.scope.Width))
}

// apiKey finds the API key of a sign-in: the flag, standard input, the
// environment, and finally the wizard's question.
func (session *signIn) apiKey(ctx context.Context, mode loginview.Mode) (string, keySource, humane.Error) {
	if key := strings.TrimSpace(session.values.apiKey); key != "" {
		return key, keyGiven, nil
	}

	if session.values.apiKeyStdin {
		key, readErr := session.readSecret("API key", flagKeyStdin)

		return key, keyGiven, readErr
	}

	if key, set := session.cfg.application.LookupEnv(credentialenv.Variable); set && strings.TrimSpace(key) != "" {
		return strings.TrimSpace(key), keyGiven, nil
	}

	if !session.interactive() {
		return "", keyGiven, humane.New(
			"`unifi login` needs an API key, and no terminal is attached to ask for it.",
			"Pass the key on standard input with `--"+flagKeyStdin+"`, for example `unifi login --"+flagKeyStdin+" < key.txt`.",
			"Or set the "+credentialenv.Variable+" environment variable.",
			"Or pass `--"+flagKey+" <key>`; note that other users of this machine can see command-line arguments.",
			"Run `unifi login` on a terminal for the guided sign-in.")
	}

	key, askErr := session.askAPIKey(ctx, mode)

	return key, keyAsked, askErr
}

// askAPIKey shows the guidance for a mode and asks for the key.
func (session *signIn) askAPIKey(ctx context.Context, mode loginview.Mode) (string, humane.Error) {
	if !session.welcomed {
		session.welcome(mode)

		if mode == loginview.ModeCloud && !session.values.noBrowser {
			session.offerBrowser(ctx)
		}
	}

	description := "Paste the Site Manager API key. It is stored in your OS keychain, never in the configuration file."
	if mode == loginview.ModeLocal {
		description = "Paste the API key created on the console. It is stored in your OS keychain, never in the configuration file."
	}

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionKey,
		Description: []string{description},
		Secret:      true,
	})
}

// offerBrowser offers to open the API keys page. Failing to open it is not a
// reason to stop: the guidance shows the address.
func (session *signIn) offerBrowser(ctx context.Context) {
	open, askErr := session.prompter.Confirm(ctx, support.ConfirmRequest{Title: questionBrowser, Default: true})
	if askErr != nil || !open {
		return
	}

	if openErr := session.cfg.open(ctx, loginview.CloudKeysURL); openErr != nil {
		session.warn(openErr)
	}
}

// readSecret reads a secret from standard input.
func (session *signIn) readSecret(what, flag string) (string, humane.Error) {
	data, readErr := io.ReadAll(io.LimitReader(session.scope.Cmd.InOrStdin(), maxSecretBytes))
	if readErr != nil {
		return "", humane.Wrap(readErr, fmt.Sprintf("The %s could not be read from standard input.", what),
			fmt.Sprintf("Pipe it into the command, for example `unifi login --%s < secret.txt`.", flag))
	}

	secret := strings.TrimSpace(string(data))
	if secret == "" {
		return "", humane.New(fmt.Sprintf("`--%s` was given, but standard input is empty.", flag),
			fmt.Sprintf("Pipe the %s into the command, for example `unifi login --%s < secret.txt`.", what, flag))
	}

	return secret, nil
}

// connect builds a client for a connection and lists the controller's sites,
// which proves that the key works there.
func (session *signIn) sites(ctx context.Context, connection app.Connection) ([]api.Site, humane.Error) {
	callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
	defer cancel()

	return session.cfg.application.Client(connection).Sites(callCtx)
}

// pickSite chooses the default site of a context: the --site flag, the only
// site, the wizard's question, and finally the site named "Default". ask is
// false when several consoles are set up at once and a question per console
// would be a nuisance.
func (session *signIn) pickSite(ctx context.Context, sites []api.Site, target string, ask bool) (api.Site, humane.Error) {
	if session.values.site != "" {
		return app.PickSite(sites, session.values.site)
	}

	if len(sites) == 1 || !ask || !session.interactive() {
		return app.PickSite(sites, "")
	}

	fallback, _ := app.PickSite(sites, "")
	request := support.SelectRequest{
		Title:       questionSite,
		Description: []string{fmt.Sprintf("%s has %d sites. Change the default later with `unifi sites use`.", target, len(sites))},
	}

	for index, site := range sites {
		request.Choices = append(request.Choices, support.Choice{Label: site.Name, Detail: site.InternalReference})

		if site.ID == fallback.ID {
			request.Selected = index
		}
	}

	chosen, askErr := session.prompter.Select(ctx, request)
	if askErr != nil {
		return api.Site{}, askErr
	}

	return sites[chosen], nil
}

// rejected reports whether a failure means that the API key was not
// accepted, by the Site Manager API or by a controller.
func rejected(err error) bool {
	if cloudStatus, isCloud := errors.AsType[sitemanager.StatusError](err); isCloud {
		return cloudStatus.StatusCode == http.StatusUnauthorized
	}

	return transport.IsStatus(err, http.StatusUnauthorized)
}

// signInFailure wraps what went wrong during a sign-in with the sign-in's
// own advice, and with that advice only. The layers below advise to run
// `unifi login`, which is right for every command but this one, so their
// advice is replaced; what they say happened is kept as the chain of causes.
func signInFailure(cause error, message string, advice ...string) humane.Error {
	return humane.Wrap(readvise(cause, advice), message, advice...)
}

// readvise rebuilds a chain of humane failures with other advice. Failures
// that are not humane, among them the typed ones callers match on, are kept
// as they are.
func readvise(err error, advice []string) error {
	failure, isHumane := err.(humane.Error) //nolint:errorlint // only this layer is inspected; the chain is walked by recursion
	if !isHumane {
		return err
	}

	if cause := failure.Cause(); cause != nil {
		return humane.Wrap(readvise(cause, advice), failure.Error(), advice...)
	}

	return humane.New(failure.Error(), advice...)
}
