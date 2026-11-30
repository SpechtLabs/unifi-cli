// Package login implements `unifi login`, which signs in to a UniFi console
// and sets up everything a command needs to reach it: an account, a
// controller, a context, and the API key in the credential store.
//
// The command is a singleton; because the sign-in has three modes its logic
// is spread over more than the usual two files:
//
//	command.go  the cobra command and its flags
//	options.go  the collaborators
//	signin.go   the steps shared by every mode: the API key, the site, the questions
//	cloud.go    signing in through unifi.ui.com with a Site Manager API key
//	local.go    signing in to one controller on the local network
//	sso.go      the experimental sign-in with e-mail and password
//	save.go     writing the account, controller and context
package login

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	credentialenv "github.com/spechtlabs/unifi-cli/pkg/credential/env"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// The names of the command's flags.
const (
	flagKey          = "api-key"
	flagKeyStdin     = "api-key-stdin"
	flagName         = "name"
	flagConsole      = "console"
	flagAllConsoles  = "all-consoles"
	flagLocal        = "local"
	flagAddress      = "address"
	flagInsecure     = "insecure-skip-tls-verify"
	flagCAFile       = "ca-file"
	flagSSO          = "sso"
	flagUsername     = "username"
	flagPassStdin    = "password-stdin"
	flagOneTimeCode  = "one-time-code"
	flagKeyExpire    = "key-expiration"
	flagCloudAddress = "cloud-address"
	flagNoSwitch     = "no-switch"
	flagNoBrowser    = "no-browser"
	flagPin          = "pin-certificate"
	flagNoSession    = "no-store-session"
	flagReplaceKey   = "replace-key"
)

// flags holds the values of the command's flags.
type flags struct {
	apiKey        string
	apiKeyStdin   bool
	name          string
	console       string
	allConsoles   bool
	site          string
	local         bool
	address       string
	insecure      bool
	caFile        string
	sso           bool
	username      string
	passwordStdin bool
	oneTimeCode   string
	keyExpiration string
	cloudAddress  string
	noSwitch      bool
	noBrowser     bool
	pin           bool
	noSession     bool
	replaceKey    bool
}

// NewCommand returns the `unifi login` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	values := &flags{}

	cmd := &cobra.Command{
		Use:     "login",
		Short:   "Sign in to a UniFi console and create a context for it",
		GroupID: support.GroupCLI,
		Long: "Sign in to a UniFi console and create a context for it.\n\n" +
			"Run without flags on a terminal, `unifi login` walks you through it: it\n" +
			"explains how to create an API key, checks the key, lets you pick the console\n" +
			"and the default site, and stores the key in your OS keychain (or, on machines\n" +
			"without one, in a credentials file only you can read). The key is never\n" +
			"written to the configuration file.\n\n" +
			"There are three ways to sign in:\n\n" +
			"  Cloud (default)  A Site Manager API key, created at " + loginview.CloudURL + " under\n" +
			"                   Settings → API Keys. Reaches every console of your UI account\n" +
			"                   through the cloud, from anywhere.\n" +
			"  --local          An API key created on one console (Settings → Control Plane →\n" +
			"                   Integrations). Talks to the console directly on your network.\n" +
			"  --sso            EXPERIMENTAL. Your UI account's e-mail, password and one-time\n" +
			"                   code. Creates a Site Manager API key for you and continues as\n" +
			"                   the cloud sign-in. The key is named after this machine and\n" +
			"                   valid for --key-expiration (one year by default). Sign-in and\n" +
			"                   key creation both use undocumented endpoints of the UI account\n" +
			"                   service and may stop working. The password is never stored.\n" +
			"                   The session of the sign-in is stored next to the key, in the\n" +
			"                   credential store, so that `unifi logout` can revoke the key;\n" +
			"                   --no-store-session leaves it out, and logout then asks you to\n" +
			"                   sign in again.\n\n" +
			"A console with its factory certificate is not trusted by your machine. With\n" +
			"--local, `unifi login` then shows the certificate's SHA-256 fingerprint and\n" +
			"offers to pin it: the certificate is saved next to the configuration and\n" +
			"only that certificate is trusted for this controller from then on, so a\n" +
			"different one later is an error. Compare the fingerprint with the one the\n" +
			"console shows. Scripts pass --pin-certificate. Skipping verification with\n" +
			"--insecure-skip-tls-verify remains possible and is the weaker choice.\n\n" +
			"Scripts and agents sign in without a terminal by passing everything as flags.\n" +
			"The API key is read from --api-key-stdin, from the " + credentialenv.Variable + " environment\n" +
			"variable or from --api-key, in that order of preference. Avoid --api-key:\n" +
			"a command-line argument is visible to every user of the machine in the\n" +
			"process list and is written to your shell history.",
		Example: "  # Interactive sign-in through unifi.ui.com\n" +
			"  unifi login\n\n" +
			"  # A console on the local network with its factory certificate\n" +
			"  unifi login --local --address https://192.168.1.1 --pin-certificate\n\n" +
			"  # Non-interactive: key on standard input, console and site as flags\n" +
			"  unifi login --api-key-stdin --console \"Dream Machine\" --site Default --name home < key.txt\n\n" +
			"  # One context per console of the account\n" +
			"  " + credentialenv.Variable + "=... unifi login --all-consoles\n\n" +
			"  # Experimental: sign in with e-mail and password\n" +
			"  unifi login --sso --username me@example.com\n\n" +
			"  # Experimental, non-interactive, with a key that expires after three months\n" +
			"  unifi login --sso --username me@example.com --password-stdin \\\n" +
			"    --one-time-code 123456 --key-expiration 3m < password.txt",
		Args: noAddress,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg, values)
		},
	}

	register(cmd, values)

	return cmd
}

// noAddress rejects positional arguments. The one people try is the
// address of their console, so the error says how that is written.
func noAddress(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return humane.New(fmt.Sprintf("`%s` takes no arguments, so %q is not understood.", cmd.CommandPath(), args[0]),
		fmt.Sprintf("To sign in to the controller at that address, run `unifi login --%s --%s %s`.", flagLocal, flagAddress, args[0]),
		"To sign in through "+loginview.CloudURL+", run `unifi login` without an address.")
}

// register declares the flags and their completions.
func register(cmd *cobra.Command, values *flags) {
	flagSet := cmd.Flags()
	flagSet.StringVar(&values.apiKey, flagKey, "", "API key; it shows in the process list and the shell history, so prefer --api-key-stdin or "+credentialenv.Variable)
	flagSet.BoolVar(&values.apiKeyStdin, flagKeyStdin, false, "read the API key from standard input")
	flagSet.StringVar(&values.name, flagName, "", "name of the context to create or replace (default: derived from the console)")
	flagSet.StringVar(&values.console, flagConsole, "", "console to sign in to, by name or ID")
	flagSet.BoolVar(&values.allConsoles, flagAllConsoles, false, "create one context for every console of the account")
	flagSet.StringVarP(&values.site, support.FlagSite, "s", "", "default site of the new context; without it, a terminal sign-in asks when the console has several")
	flagSet.BoolVar(&values.local, flagLocal, false, "sign in to one controller on the local network")
	flagSet.StringVar(&values.address, flagAddress, "", "address of the local controller, such as https://unifi.local")
	flagSet.BoolVar(&values.insecure, flagInsecure, false, "do not verify the TLS certificate of a controller that uses a self-signed one (not for unifi.ui.com)")
	flagSet.StringVar(&values.caFile, flagCAFile, "", "PEM file with the self-signed certificate of a controller, or its authority (not for unifi.ui.com)")
	flagSet.BoolVar(&values.sso, flagSSO, false, "EXPERIMENTAL: sign in with the UI account's e-mail and password")
	flagSet.StringVar(&values.username, flagUsername, "", "e-mail address of the UI account, for --sso")
	flagSet.BoolVar(&values.passwordStdin, flagPassStdin, false, "read the UI account's password from standard input, for --sso")
	flagSet.StringVar(&values.oneTimeCode, flagOneTimeCode, "", "current code of the authenticator app, for --sso")
	flagSet.StringVar(&values.keyExpiration, flagKeyExpire, string(sso.DefaultKeyExpiration),
		"how long the API key created by --sso stays valid: "+strings.Join(keyExpirations(), ", "))
	flagSet.StringVar(&values.cloudAddress, flagCloudAddress, "", "override the URL of the cloud services")
	flagSet.BoolVar(&values.noSwitch, flagNoSwitch, false, "keep the current context instead of switching to the new one")
	flagSet.BoolVar(&values.noBrowser, flagNoBrowser, false, "do not offer to open the API keys page in the browser")
	flagSet.BoolVar(&values.pin, flagPin, false, "trust exactly the certificate the local controller presents now, when it is not trusted otherwise")
	flagSet.BoolVar(&values.replaceKey, flagReplaceKey, false, "with --sso, delete the account's key of the same name instead of creating a numbered one")
	flagSet.BoolVar(&values.noSession, flagNoSession, false, "with --sso, do not keep the UI session that lets unifi logout revoke the created key")

	_ = flagSet.MarkHidden(flagCloudAddress)

	cmd.MarkFlagsMutuallyExclusive(flagKey, flagKeyStdin, flagPassStdin)
	cmd.MarkFlagsMutuallyExclusive(flagLocal, flagSSO)
	cmd.MarkFlagsMutuallyExclusive(flagPin, flagInsecure, flagCAFile)
	cmd.MarkFlagsMutuallyExclusive(flagConsole, flagAllConsoles)
	cmd.MarkFlagsMutuallyExclusive(flagName, flagAllConsoles)

	_ = cmd.RegisterFlagCompletionFunc(flagKeyExpire, completion.Fixed(keyExpirations()...))

	for _, name := range []string{flagKey, flagName, flagConsole, flagAddress, flagUsername, flagOneTimeCode, flagCloudAddress, support.FlagSite} {
		_ = cmd.RegisterFlagCompletionFunc(name, completion.None)
	}
}

// keyExpirations lists the values of --key-expiration.
func keyExpirations() []string {
	names := make([]string, 0, len(sso.KeyExpirations()))
	for _, expiration := range sso.KeyExpirations() {
		names = append(names, string(expiration))
	}

	return names
}

// conflict is a flag that was given in a sign-in mode it does not apply to.
type conflict struct {
	// flag is the flag's name.
	flag string

	// given reports whether the flag was given in the wrong mode.
	given bool

	// problem says why the flag does not apply; %s is the flag.
	problem string

	// advice tells what to do instead.
	advice string
}

// validate rejects flag combinations that contradict each other.
func (values *flags) validate() humane.Error {
	const (
		cloudOnly = "`--%s` selects a console of a UI account and cannot be combined with `--local`."
		ssoOnly   = "`--%s` only applies to the experimental sign-in with e-mail and password."
		localOnly = "`--%s` describes a controller on the local network and needs `--local`."

		cloudAdvice = "Drop the flag to sign in to the controller at `--address`, or drop `--local` to sign in through " + loginview.CloudURL + "."
		ssoAdvice   = "Add `--sso`, or drop the flag."
		localAdvice = "Add `--local`, for example `unifi login --local --address https://unifi.local`, or drop the flag."
	)

	conflicts := []conflict{
		{flag: flagConsole, given: values.local && values.console != "", problem: cloudOnly, advice: cloudAdvice},
		{flag: flagAllConsoles, given: values.local && values.allConsoles, problem: cloudOnly, advice: cloudAdvice},
		{flag: flagUsername, given: !values.sso && values.username != "", problem: ssoOnly, advice: ssoAdvice},
		{flag: flagPassStdin, given: !values.sso && values.passwordStdin, problem: ssoOnly, advice: ssoAdvice},
		{flag: flagOneTimeCode, given: !values.sso && values.oneTimeCode != "", problem: ssoOnly, advice: ssoAdvice},
		{flag: flagAddress, given: !values.local && values.address != "", problem: localOnly, advice: localAdvice},
		{flag: flagInsecure, given: !values.local && values.insecure && values.cloudAddress == "", problem: localOnly, advice: localAdvice},
		{flag: flagCAFile, given: !values.local && values.caFile != "" && values.cloudAddress == "", problem: localOnly, advice: localAdvice},
		{flag: flagPin, given: !values.local && values.pin, problem: localOnly, advice: localAdvice},
		{flag: flagNoSession, given: !values.sso && values.noSession, problem: ssoOnly, advice: ssoAdvice},
		{flag: flagReplaceKey, given: !values.sso && values.replaceKey, problem: ssoOnly, advice: ssoAdvice},
	}

	for _, found := range conflicts {
		if found.given {
			return humane.New(fmt.Sprintf(found.problem, found.flag), found.advice)
		}
	}

	return values.validateValues()
}

// validateValues rejects flag values that cannot be right.
func (values *flags) validateValues() humane.Error {
	if values.sso && !slices.Contains(keyExpirations(), values.keyExpiration) {
		return humane.New(fmt.Sprintf("%q is not a lifetime an API key can have.", values.keyExpiration),
			"Pass one of "+strings.Join(keyExpirations(), ", ")+" with `--"+flagKeyExpire+"`; without the flag the key is valid for one year.")
	}

	if strings.TrimSpace(values.name) != values.name || strings.ContainsAny(values.name, " \t/") {
		return humane.New("A context name cannot contain spaces or slashes.",
			"Pass a short name such as `--name home`.")
	}

	return nil
}
