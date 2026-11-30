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
	questionCertificate = "The controller's certificate is not trusted. What do you want to do?"
	questionName        = "Name of the context"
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

	// pinned is the file of a certificate that was pinned during this
	// sign-in and is not yet part of a saved controller.
	pinned string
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

	// A person who typed the key on the command line can still change the
	// habit; a script cannot read the caution and gets none.
	if strings.TrimSpace(values.apiKey) != "" && session.interactive() {
		scope.Note(notice.Warning(scope.Theme,
			"The API key was passed on the command line, where the shell history and the process list show it.",
			"Next time pipe it in with `--"+flagKeyStdin+"` or set "+credentialenv.Variable+".").Render(scope.Width))
	}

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
			"`--"+flagKey+" <key>` works too, but shows the key in the process list and the shell history.",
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

	description := "Paste the Site Manager API key. It is stored in " + session.keyHome() + ", never in the configuration file."
	if mode == loginview.ModeLocal {
		description = "Paste the API key created on the console. It is stored in " + session.keyHome() + ", never in the configuration file."
	}

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionKey,
		Description: []string{description},
		Secret:      true,
	})
}

// keyHome names where the key is about to be stored, as far as that is
// known before storing it: the credentials file when it was chosen, the
// keychain when it was chosen, and otherwise the keychain with the file as
// the fallback on machines without one.
func (session *signIn) keyHome() string {
	application := session.cfg.application

	switch backend, _ := application.LookupEnv(app.EnvCredentialStore); backend {
	case app.CredentialStoreFile:
		return "the credentials file " + application.Paths().CredentialsFile
	case app.CredentialStoreKeyring:
		return "your OS keychain"
	}

	return "your OS keychain (or, on a machine without one, the credentials file)"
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

// contextName asks what to call the context of a local controller. A
// controller on the local network has no name of its own to offer: left to
// itself the context, its account and its controller would all be called
// after the host, "192.168.1.1". On the wizard the user names it, with the
// host as the suggestion; with --name, or without a terminal, nothing is
// asked.
func (session *signIn) contextName(ctx context.Context, suggestion string) (string, humane.Error) {
	if session.values.name != "" || !session.interactive() {
		return suggestion, nil
	}

	file, loadErr := session.cfg.application.Config(ctx)
	if loadErr != nil {
		return "", loadErr
	}

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionName,
		Description: []string{"Commands select this controller by it, as in `unifi clients get --context <name>`. The account and the controller are named after it."},
		Initial:     suggestion,
		Validate: func(answer string) string {
			switch _, taken := file.Context(answer); {
			case strings.ContainsAny(answer, " \t/"):
				return "A context name cannot contain spaces or slashes."
			case taken:
				return fmt.Sprintf("A context named %q exists already. Choose another name.", answer)
			}

			return ""
		},
	})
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
