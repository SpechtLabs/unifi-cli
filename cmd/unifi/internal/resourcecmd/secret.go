package resourcecmd

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
)

// SecretInput describes a secret of a kind that `create` and `set` take from
// standard input or a masked prompt, never from a flag's value: command
// lines are visible to other users of the machine and end up in shell
// history.
type SecretInput struct {
	// Name names the secret; the flag is --<name>-stdin.
	Name string

	// Path is the dotted spec path the secret is stored at.
	Path string

	// Label is what the prompt asks for, for example "WiFi passphrase".
	Label string

	// MinLength and MaxLength bound the secret's length in characters.
	MinLength int
	MaxLength int

	// Needed reports whether a spec cannot do without the secret, such as
	// a WiFi network with a personal security mode. A spec that needs it
	// and has none is refused unless the secret is supplied.
	Needed func(spec map[string]any) bool
}

// WithSecretInput lets `create` and `set` take a secret from standard input
// (--<name>-stdin) or, on a terminal, from a masked prompt.
func WithSecretInput(secret SecretInput) Option {
	return func(config *config) { config.secrets = append(config.secrets, secret) }
}

// flagName returns the name of the flag that reads the secret.
func (secret SecretInput) flagName() string {
	return secret.Name + "-stdin"
}

// addSecretFlags declares the --<name>-stdin flags of the kind.
func (config *config) addSecretFlags(cmd *cobra.Command) {
	for _, secret := range config.secrets {
		cmd.Flags().Bool(secret.flagName(), false,
			fmt.Sprintf("read the %s from standard input (%d to %d characters); it is never taken from the command line",
				secret.Label, secret.MinLength, secret.MaxLength))
	}
}

// applySecrets stores the kind's secrets in a spec: read from standard
// input when the flag is given, asked for on a terminal when the spec needs
// one and has none, and refused otherwise. before is the object as it was,
// nil for a new one. usesStdin tells that standard input is already spoken
// for, by `-f -`.
func (config *config) applySecrets(scope *support.Scope, before, spec map[string]any, usesStdin bool) humane.Error {
	for _, secret := range config.secrets {
		value, supplied, readErr := config.readSecret(scope, secret, before, spec, usesStdin)
		if readErr != nil {
			return readErr
		}

		if !supplied {
			continue
		}

		if lengthErr := secret.check(value); lengthErr != nil {
			return lengthErr
		}

		if setErr := setPath(spec, secret.Path, value); setErr != nil {
			return setErr
		}
	}

	return nil
}

// applySetStdin stores what `--set-stdin <path>` reads: one value from
// standard input or, on a terminal, from a masked prompt.
func (config *config) applySetStdin(scope *support.Scope, patch *patchConfig, spec map[string]any, usesStdin bool) humane.Error {
	path := strings.TrimSpace(patch.stdinPath)
	if path == "" {
		return nil
	}

	for _, secret := range config.secrets {
		if fromStdin, _ := scope.Cmd.Flags().GetBool(secret.flagName()); fromStdin {
			usesStdin = true
		}
	}

	if usesStdin {
		return humane.New(fmt.Sprintf("Standard input cannot carry the value of `--%s` and something else.", flagSetStdin),
			"Read one thing from standard input per command.",
			"Set the other value in a second command, or put both into a manifest for `unifi apply`.")
	}

	// An item of a list has no path to set it by, and the way around it,
	// replacing the whole list with `--set`, would put the value on the
	// command line after all.
	if throughList(spec, path) {
		return humane.New(fmt.Sprintf("`--%s` cannot set %q: the path goes through a list.", flagSetStdin, path),
			fmt.Sprintf("Set it in your editor with `%s edit`, or in a manifest with `unifi apply`.", config.path()))
	}

	value, readErr := readValue(scope, path)
	if readErr != nil {
		return readErr
	}

	// A secret the kind knows is held to the kind's rules whichever flag
	// brings it.
	for _, secret := range config.secrets {
		if secret.Path != path {
			continue
		}

		if lengthErr := secret.check(value); lengthErr != nil {
			return lengthErr
		}
	}

	return setPath(spec, path, value)
}

// readValue reads one value for a field: asked for, masked, on a terminal;
// read from standard input otherwise.
func readValue(scope *support.Scope, path string) (string, humane.Error) {
	if prompter := scope.Prompter(nil); prompter != nil {
		return prompter.Input(scope.Context(), support.InputRequest{Title: "Value for " + path, Secret: true})
	}

	content, readErr := io.ReadAll(scope.Cmd.InOrStdin())
	value := strings.TrimRight(string(content), "\r\n")

	if readErr != nil || value == "" {
		return "", humane.New(fmt.Sprintf("No value for %q arrived on standard input.", path),
			fmt.Sprintf("Pipe it in, for example `pass show unifi/secret | %s --%s %s`.", scope.Cmd.CommandPath(), flagSetStdin, path))
	}

	return value, nil
}

// readSecret returns the secret the user supplies, and whether they did.
func (config *config) readSecret(scope *support.Scope, secret SecretInput, before, spec map[string]any, usesStdin bool) (string, bool, humane.Error) {
	fromStdin, _ := scope.Cmd.Flags().GetBool(secret.flagName())

	if fromStdin {
		if usesStdin {
			return "", false, humane.New(
				fmt.Sprintf("Standard input cannot carry both the manifest and the %s.", secret.Label),
				"Read the manifest from a file with `-f <file>`, or put the secret into the manifest.")
		}

		line, readErr := bufio.NewReader(scope.Cmd.InOrStdin()).ReadString('\n')
		if readErr != nil && line == "" {
			return "", false, humane.New(fmt.Sprintf("No %s arrived on standard input.", secret.Label),
				fmt.Sprintf("Pipe it in, for example `pass show wifi/guest | %s --%s`.", scope.Cmd.CommandPath(), secret.flagName()))
		}

		return strings.TrimRight(line, "\r\n"), true, nil
	}

	current, _ := manifest.Lookup(spec, secret.Path)
	if secret.Needed == nil || !secret.Needed(spec) || (current != nil && current != "") {
		return "", false, nil
	}

	// An object that needed the secret before this command has one on the
	// controller, whether or not the controller hands it back on a read.
	if before != nil && secret.Needed(before) {
		return "", false, nil
	}

	prompter := scope.Prompter(nil)
	if prompter == nil {
		return "", false, humane.New(
			fmt.Sprintf("The %s needs a %s, and no terminal is attached to ask for it.", config.descriptor.Singular, secret.Label),
			fmt.Sprintf("Pipe it in and pass `--%s`.", secret.flagName()),
			"It is never taken from a flag's value: command lines are visible to others and kept in shell history.")
	}

	answer, askErr := prompter.Input(scope.Context(), support.InputRequest{
		Title:  secret.Label,
		Secret: true,
		Validate: func(answer string) string {
			if lengthErr := secret.check(answer); lengthErr != nil {
				return lengthErr.Error()
			}

			return ""
		},
	})
	if askErr != nil {
		return "", false, askErr
	}

	return answer, true, nil
}

// check refuses a secret of the wrong length.
func (secret SecretInput) check(value string) humane.Error {
	length := utf8.RuneCountInString(value)
	if length >= secret.MinLength && length <= secret.MaxLength {
		return nil
	}

	return humane.New(
		fmt.Sprintf("The %s has %d characters; it needs %d to %d.", secret.Label, length, secret.MinLength, secret.MaxLength),
		"Supply a longer or shorter one and run the command again.")
}
