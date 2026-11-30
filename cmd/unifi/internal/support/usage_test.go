package support_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// sample builds a subject with one verb that has flags of several kinds, a
// flag group of each sort and named arguments.
func sample(*app.App) []*cobra.Command {
	subject := support.Structural(&cobra.Command{Use: "things", Short: "Manage things"})

	get := &cobra.Command{
		Use:  "get [thing]",
		Args: support.RangeArgs(0, "thing"),
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	get.Flags().IntP("limit", "n", 0, "show at most this many things")
	get.Flags().Duration("since", 0, "only things newer than this")
	get.Flags().String("filter", "", "filter expression")
	get.Flags().Bool("enable", false, "enable it")
	get.Flags().Bool("disable", false, "disable it")
	get.Flags().String("secret-option", "", "not shown")
	_ = get.Flags().MarkHidden("secret-option")
	get.MarkFlagsMutuallyExclusive("enable", "disable")

	move := &cobra.Command{
		Use:  "move <thing> <place>",
		Args: support.ExactArgs("thing", "place"),
		RunE: func(*cobra.Command, []string) error { return nil },
	}

	link := &cobra.Command{
		Use:  "link <thing> [place] [note]",
		Args: support.RangeArgs(1, "thing", "place", "note"),
		RunE: func(*cobra.Command, []string) error { return nil },
	}

	plain := &cobra.Command{
		Use:  "plain",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	plain.Flags().String("dir", "", "target directory")
	_ = plain.MarkFlagRequired("dir")

	nested := support.Structural(&cobra.Command{Use: "group", Short: "Group of subjects"})
	inner := support.Structural(&cobra.Command{Use: "inner", Short: "Inner subject"})
	inner.AddCommand(&cobra.Command{Use: "get", Args: support.ExactArgs(), RunE: func(*cobra.Command, []string) error { return nil }})
	nested.AddCommand(inner)

	subject.AddCommand(get, move, link, plain)

	return []*cobra.Command{subject, nested}
}

func TestUsageMistakes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "an unknown flag close to a real one is suggested",
			args: []string{"things", "get", "--limt", "3"},
			want: []string{"✗ The flag `--limt` does not exist for `unifi things get`.", "• Did you mean `--limit`?", "• Run `unifi things get --help` to list its flags."},
		},
		{
			name: "a global flag is suggested too",
			args: []string{"things", "get", "--contxt", "home"},
			want: []string{"• Did you mean `--context`?"},
		},
		{
			name: "an unknown flag far from every real one gets no suggestion",
			args: []string{"things", "get", "--zzzzzz"},
			want: []string{"✗ The flag `--zzzzzz` does not exist for `unifi things get`.", "• Run `unifi things get --help` to list its flags."},
		},
		{
			name: "an unknown shorthand",
			args: []string{"things", "get", "-Z"},
			want: []string{"✗ The flag `-Z` does not exist for `unifi things get`."},
		},
		{
			name: "a flag without its value",
			args: []string{"things", "get", "--filter"},
			want: []string{"✗ The flag `--filter` needs a value.", "• Pass it as `--filter <value>`."},
		},
		{
			name: "a shorthand without its value is named by its long form",
			args: []string{"things", "get", "-n"},
			want: []string{"✗ The flag `--limit` needs a value."},
		},
		{
			name: "a word where a number belongs",
			args: []string{"things", "get", "--limit", "many"},
			want: []string{"✗ \"many\" is not a valid value for the flag `--limit`.", "• `--limit` takes a whole number: show at most this many things."},
		},
		{
			name: "a word where a duration belongs",
			args: []string{"things", "get", "--since", "yesterday"},
			want: []string{"✗ \"yesterday\" is not a valid value for the flag `--since`.", "• `--since` takes a duration such as 30s or 5m: only things newer than this."},
		},
		{
			name: "mutually exclusive flags",
			args: []string{"things", "get", "--enable", "--disable"},
			want: []string{"✗ The flags `--disable` and `--enable` cannot be used together.", "• Pass only one of them."},
		},
		{
			name: "a required flag",
			args: []string{"things", "plain"},
			want: []string{"✗ The flag `--dir` is required."},
		},
		{
			name: "an argument to a command that takes none",
			args: []string{"things", "plain", "--dir", "x", "please"},
			want: []string{"✗ `unifi things plain` takes no arguments, so \"please\" is not understood.", "• Run `unifi things plain --help` to see its usage and examples."},
		},
		{
			name: "one argument too many, singular",
			args: []string{"things", "get", "a", "b"},
			want: []string{"✗ `unifi things get` takes at most one argument: <thing>.", "• Run `unifi things get --help` for examples."},
		},
		{
			name: "exact arguments, plural",
			args: []string{"things", "move", "a"},
			want: []string{"✗ `unifi things move` takes two arguments: <thing> <place>."},
		},
		{
			name: "a range of arguments",
			args: []string{"things", "link"},
			want: []string{"✗ `unifi things link` takes one to three arguments: <thing> <place> <note>."},
		},
		{
			name: "no arguments",
			args: []string{"group", "inner", "get", "x"},
			want: []string{"✗ `unifi group inner get` takes no arguments."},
		},
		{
			name: "an unknown verb",
			args: []string{"things", "gte"},
			want: []string{"✗ \"gte\" is not a command of `unifi things`.", "• Did you mean `unifi things get`?"},
		},
		{
			name: "an unknown color scheme",
			args: []string{"things", "get", "--color-scheme", "sepia"},
			want: []string{"✗ \"sepia\" is not a color scheme.", "• Pass one of: auto, dark, light."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			build := sample
			if tc.args[len(tc.args)-1] == "sepia" {
				// Only a command that begins a scope validates the scheme.
				build = func(application *app.App) []*cobra.Command {
					subject := support.Structural(&cobra.Command{Use: "things"})
					subject.AddCommand(&cobra.Command{Use: "get", RunE: func(cmd *cobra.Command, _ []string) error {
						_, scopeErr := support.Begin(cmd, application)

						return scopeErr
					}})

					return []*cobra.Command{subject}
				}
			}

			result := clitest.New(t).RunCommands(t, build, tc.args...)
			if result.Code != support.ExitError {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, support.ExitError, result.Stderr)
			}

			for _, want := range tc.want {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			// No message starts with a lowercase letter.
			if first := strings.TrimPrefix(strings.SplitN(result.Stderr, "\n", 2)[0], "✗ "); first != "" && first[0] >= 'a' && first[0] <= 'z' {
				t.Errorf("the message starts in lower case: %q", first)
			}

			if strings.Contains(result.Stderr, "secret-option") {
				t.Errorf("a hidden flag was suggested:\n%s", result.Stderr)
			}
		})
	}
}

func TestStructuralUsage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		args   []string
		want   string
		reject string
	}{
		{name: "a subject is followed by a verb", args: []string{"things", "--help"}, want: "Usage:\n  unifi things <verb> [flags]\n", reject: "unifi things [flags]"},
		{name: "a parent of subjects is followed by a subject", args: []string{"group", "--help"}, want: "Usage:\n  unifi group <subject> [flags]\n", reject: "unifi group [flags]"},
		{name: "the root mixes both", args: []string{"--help"}, want: "Usage:\n  unifi <command> [flags]\n", reject: "unifi [flags]"},
		{name: "a verb keeps its own usage line", args: []string{"things", "move", "--help"}, want: "Usage:\n  unifi things move <thing> <place> [flags]\n", reject: "<verb>"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			build := sample
			if tc.args[0] == "--help" {
				build = func(application *app.App) []*cobra.Command {
					return append(sample(application), &cobra.Command{Use: "version", RunE: func(*cobra.Command, []string) error { return nil }})
				}
			}

			result := clitest.New(t).RunCommands(t, build, tc.args...)
			if result.Code != support.ExitOK {
				t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
			}

			if !strings.Contains(result.Stdout, tc.want) || strings.Contains(result.Stdout, tc.reject) {
				t.Errorf("help has the wrong usage line, want %q without %q:\n%s", tc.want, tc.reject, result.Stdout)
			}
		})
	}
}

func TestDisplayErrorHonorsThemeFlags(t *testing.T) {
	t.Parallel()

	failing := func(*app.App) []*cobra.Command {
		// Run without its argument, the command fails before it starts.
		return []*cobra.Command{{Use: "fail", Args: support.ExactArgs("thing"), RunE: func(*cobra.Command, []string) error { return nil }}}
	}

	render := func(t *testing.T, args ...string) string {
		t.Helper()

		env := clitest.New(t)
		env.Environment["COLORTERM"] = "truecolor"
		env.Environment["TERM"] = "xterm-256color"
		env.Environment["CLICOLOR_FORCE"] = "1"

		result := env.RunCommands(t, failing, append([]string{"fail"}, args...)...)
		if result.Code != support.ExitError {
			t.Fatalf("exit code %d, want %d", result.Code, support.ExitError)
		}

		return result.Stderr
	}

	base := render(t)
	if !strings.Contains(base, "\x1b[") {
		t.Skipf("the test environment renders no color: %q", base)
	}

	cases := []struct {
		name      string
		args      []string
		wantEqual bool
	}{
		{name: "the default scheme is the dark one of the test terminal", args: []string{"--color-scheme", "dark"}, wantEqual: true},
		{name: "--color-scheme changes the colors of the error", args: []string{"--color-scheme", "light"}},
		{name: "--theme changes the colors of the error", args: []string{"--theme", "nord"}},
		{name: "a theme that does not exist falls back to the default", args: []string{"--theme", "nope"}, wantEqual: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := render(t, tc.args...); (got == base) != tc.wantEqual {
				t.Errorf("rendering equal to the default = %t, want %t:\n%q\n%q", got == base, tc.wantEqual, got, base)
			}
		})
	}
}

func TestFieldList(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		fields []string
		want   string
	}{
		{name: "no fields", want: ""},
		{name: "one row", fields: []string{"id", "name"}, want: "  id    name"},
		{
			name:   "rows are aligned and never wider than 80 characters",
			fields: []string{"alpha", "b", "connectedSinceSeconds", "d", "e", "f", "g"},
			want: "  alpha                  b                      connectedSinceSeconds\n" +
				"  d                      e                      f\n" +
				"  g",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := support.FieldList(tc.fields)
			if got != tc.want {
				t.Errorf("FieldList =\n%s\nwant\n%s", got, tc.want)
			}

			for line := range strings.SplitSeq(got, "\n") {
				if len(line) > 80 || strings.HasSuffix(line, " ") {
					t.Errorf("line %q is too wide or padded", line)
				}
			}
		})
	}
}
