package support_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func TestSplitCommandLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		line    string
		want    []string
		wantErr bool
	}{
		{name: "one word", line: "vi", want: []string{"vi"}},
		{name: "arguments", line: "code --wait  --new-window", want: []string{"code", "--wait", "--new-window"}},
		{name: "double-quoted path with spaces", line: `"/Applications/My Editor/bin/edit" --wait`, want: []string{"/Applications/My Editor/bin/edit", "--wait"}},
		{name: "single-quoted path with spaces", line: `'/opt/my editor/edit' -w`, want: []string{"/opt/my editor/edit", "-w"}},
		{name: "escaped space", line: `/opt/my\ editor/edit -w`, want: []string{"/opt/my editor/edit", "-w"}},
		{name: "quotes inside a word", line: `emacs --eval="(setq x 1)"`, want: []string{"emacs", "--eval=(setq x 1)"}},
		{name: "escaped quote in double quotes", line: `edit "a \"b\" c"`, want: []string{"edit", `a "b" c`}},
		{name: "backslash is literal in single quotes", line: `edit 'C:\Tools\e.exe'`, want: []string{"edit", `C:\Tools\e.exe`}},
		{name: "empty argument", line: `edit "" x`, want: []string{"edit", "", "x"}},
		{name: "blank", line: "   ", want: nil},
		{name: "unterminated quote", line: `"code --wait`, wantErr: true},
		{name: "dangling escape", line: `code \`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			words, splitErr := support.SplitCommandLine(tc.line)
			if (splitErr != nil) != tc.wantErr {
				t.Fatalf("SplitCommandLine(%q) error = %v, want an error: %t", tc.line, splitErr, tc.wantErr)
			}

			if !slices.Equal(words, tc.want) {
				t.Errorf("SplitCommandLine(%q) = %q, want %q", tc.line, words, tc.want)
			}
		})
	}
}

func TestEditorCommandLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		environment map[string]string
		want        string
	}{
		{name: "VISUAL wins", environment: map[string]string{"VISUAL": "code --wait", "EDITOR": "nano"}, want: "code --wait"},
		{name: "EDITOR is next", environment: map[string]string{"EDITOR": " nano "}, want: "nano"},
		{name: "a blank setting is no setting", environment: map[string]string{"VISUAL": "  ", "EDITOR": "nano"}, want: "nano"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			application := app.New(app.WithEnvironment(func(key string) (string, bool) {
				value, set := tc.environment[key]
				return value, set
			}))

			if got := support.EditorCommandLine(application); got != tc.want {
				t.Errorf("EditorCommandLine = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReplaceFile(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		existing bool
	}{
		{name: "new file in a new directory"},
		{name: "existing file readable by others", existing: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "nested", "config.yaml")

			if tc.existing {
				if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o750); mkdirErr != nil {
					t.Fatal(mkdirErr)
				}

				if writeErr := os.WriteFile(path, []byte("old"), 0o644); writeErr != nil {
					t.Fatal(writeErr)
				}
			}

			if replaceErr := support.ReplaceFile(path, []byte("new")); replaceErr != nil {
				t.Fatal(replaceErr)
			}

			content, _ := os.ReadFile(path)
			info, _ := os.Stat(path)

			if string(content) != "new" || info.Mode().Perm() != 0o600 {
				t.Errorf("the file holds %q with mode %v, want \"new\" with 0600", content, info.Mode().Perm())
			}

			if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
				t.Errorf("temporary files were left behind: %v", entries)
			}
		})
	}
}
