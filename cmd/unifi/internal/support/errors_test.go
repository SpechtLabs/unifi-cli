package support_test

import (
	"errors"
	"slices"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

func TestExplain(t *testing.T) {
	t.Parallel()

	// The chain of a write that a read-only API key is not allowed to do:
	// transport, client and command each add their advice.
	transport := humane.Wrap(errors.New("POST /clients/block returned HTTP 403"),
		"The API key is not allowed to do this.",
		"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
		"Run `unifi login` to switch to a different API key.")
	client := humane.Wrap(transport, `The client "Printer" could not be blocked.`,
		"Check that the API key belongs to an administrator with write access.",
		"Run `unifi clients get` to check the client still exists.")
	command := humane.Wrap(client, `The client "Printer" could not be blocked.`,
		"Check that your API key may change the network; read-only keys cannot.",
		"run `unifi login` to switch to a different api key")

	many := humane.Wrap(humane.Wrap(errors.New("boom"), "Inner.", "Five.", "Six."), "Outer.", "One.", "Two.", "Three.", "Four.")

	cases := []struct {
		name        string
		err         error
		wantMessage string
		wantAdvice  []string
		wantCauses  []string
	}{
		{
			name:        "a plain error becomes a sentence with generic advice",
			err:         errors.New("the frobnicator is jammed"),
			wantMessage: "The frobnicator is jammed.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "a humane error without a cause keeps its advice",
			err:         humane.New("No context is selected.", "Run `unifi login`.", "Or pass `--context`."),
			wantMessage: "No context is selected.",
			wantAdvice:  []string{"Run `unifi login`.", "Or pass `--context`."},
		},
		{
			name:        "the same line twice is shown once",
			err:         humane.New("Broken.", "Try again.", "try again", "Try  again!"),
			wantMessage: "Broken.",
			wantAdvice:  []string{"Try again."},
		},
		{
			name:        "outermost advice, then the innermost; layers in between and repeats are left out",
			err:         command,
			wantMessage: `The client "Printer" could not be blocked.`,
			wantAdvice: []string{
				"Check that your API key may change the network; read-only keys cannot.",
				"run `unifi login` to switch to a different api key",
				"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
			},
			wantCauses: []string{
				`The client "Printer" could not be blocked.`,
				"The API key is not allowed to do this.",
				"POST /clients/block returned HTTP 403",
			},
		},
		{
			name:        "one humane cause contributes its advice",
			err:         client,
			wantMessage: `The client "Printer" could not be blocked.`,
			wantAdvice: []string{
				"Check that the API key belongs to an administrator with write access.",
				"Run `unifi clients get` to check the client still exists.",
				"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
				"Run `unifi login` to switch to a different API key.",
			},
			wantCauses: []string{"The API key is not allowed to do this.", "POST /clients/block returned HTTP 403"},
		},
		{
			name:        "the list is capped",
			err:         many,
			wantMessage: "Outer.",
			wantAdvice:  []string{"One.", "Two.", "Three.", "Four."},
			wantCauses:  []string{"Inner.", "boom"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			message, advice, causes := support.Explain(tc.err)

			if message != tc.wantMessage {
				t.Errorf("message = %q, want %q", message, tc.wantMessage)
			}

			if !slices.Equal(advice, tc.wantAdvice) {
				t.Errorf("advice:\n got %q\nwant %q", advice, tc.wantAdvice)
			}

			if !slices.Equal(causes, tc.wantCauses) {
				t.Errorf("causes:\n got %q\nwant %q", causes, tc.wantCauses)
			}
		})
	}
}

func TestExplainRewritesCobraMessages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		text        string
		wantMessage string
		wantAdvice  []string
	}{
		{
			name:        "mutually exclusive flags",
			text:        "if any flags in the group [enable disable] are set none of the others can be; [disable enable] were all set",
			wantMessage: "The flags `--disable` and `--enable` cannot be used together.",
			wantAdvice:  []string{"Pass only one of them.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "three mutually exclusive flags",
			text:        "if any flags in the group [a b c] are set none of the others can be; [a b c] were all set",
			wantMessage: "The flags `--a`, `--b` and `--c` cannot be used together.",
			wantAdvice:  []string{"Pass only one of them.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "flags required together",
			text:        "if any flags in the group [username password] are set they must all be set; missing [password]",
			wantMessage: "The flags `--username` and `--password` must be used together, and `--password` is missing.",
			wantAdvice:  []string{"Pass all of them, or none.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "one flag of a group required",
			text:        "at least one of the flags in the group [site account name] is required",
			wantMessage: "At least one of the flags `--site`, `--account` or `--name` is required.",
			wantAdvice:  []string{"Pass the flag for what you want to change.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "one required flag",
			text:        `required flag(s) "dir" not set`,
			wantMessage: "The flag `--dir` is required.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "several required flags",
			text:        `required flag(s) "dir", "format" not set`,
			wantMessage: "The flags `--dir` and `--format` are required.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "exact argument count",
			text:        "accepts 1 arg(s), received 3",
			wantMessage: "The command takes one argument, but got three.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "exact argument count, none given",
			text:        "accepts 2 arg(s), received 0",
			wantMessage: "The command takes two arguments, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "at most",
			text:        "accepts at most 1 arg(s), received 2",
			wantMessage: "The command takes at most one argument, but got two.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "at least",
			text:        "requires at least 1 arg(s), only received 0",
			wantMessage: "The command needs at least one argument, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "between",
			text:        "accepts between 1 and 12 arg(s), received 0",
			wantMessage: "The command takes one to 12 arguments, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "an argument to a command that takes none",
			text:        `unknown command "please" for "unifi version"`,
			wantMessage: "`unifi version` takes no arguments, so \"please\" is not understood.",
			wantAdvice:  []string{"Run `unifi version --help` to see its usage and examples."},
		},
		{
			name:        "an unknown flag without the flag error function",
			text:        "unknown flag: --nope",
			wantMessage: "The flag `--nope` does not exist for this command.",
			wantAdvice:  []string{"Run the command with `--help` to list its flags."},
		},
		{
			name:        "an unknown shorthand without the flag error function",
			text:        "unknown shorthand flag: 'Z' in -Z",
			wantMessage: "The flag `-Z` does not exist for this command.",
			wantAdvice:  []string{"Run the command with `--help` to list its flags."},
		},
		{
			name:        "anything else becomes a sentence",
			text:        "something odd happened",
			wantMessage: "Something odd happened.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "a sentence stays as it is",
			text:        "Already fine!",
			wantMessage: "Already fine!",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			message, advice, causes := support.Explain(errors.New(tc.text))
			if message != tc.wantMessage {
				t.Errorf("message = %q, want %q", message, tc.wantMessage)
			}

			if !slices.Equal(advice, tc.wantAdvice) {
				t.Errorf("advice = %q, want %q", advice, tc.wantAdvice)
			}

			if len(causes) != 0 {
				t.Errorf("causes = %q, want none", causes)
			}
		})
	}
}
