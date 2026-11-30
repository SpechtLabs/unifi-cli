// Package prompt integrates unifi-cli with shell prompts, the way kubectl
// contexts show up in a prompt: it renders the prompt segment for the current
// context and ships ready-made snippets for starship, oh-my-posh and the
// plain prompts of zsh, bash, fish and PowerShell.
//
//	prompt.go   the segment and the snippet catalog
//	snippets/   the integration snippets, embedded
package prompt

import (
	"embed"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/config"
)

//go:embed snippets/*
var snippets embed.FS

// Target names a prompt manager or shell a snippet exists for.
type Target string

// The supported integration targets.
const (
	Starship   Target = "starship"
	OhMyPosh   Target = "oh-my-posh"
	Zsh        Target = "zsh"
	Bash       Target = "bash"
	Fish       Target = "fish"
	PowerShell Target = "powershell"
)

// Targets returns the supported targets in display order.
func Targets() []string {
	return []string{string(Starship), string(OhMyPosh), string(Zsh), string(Bash), string(Fish), string(PowerShell)}
}

// Segment renders the prompt segment for a resolved context. The format's
// placeholders {context}, {site}, {controller} and {account} are replaced;
// an empty format uses config.DefaultPromptFormat. Separators left dangling
// by an empty site are trimmed.
func Segment(format string, resolved config.Resolved) string {
	if format == "" {
		format = config.DefaultPromptFormat
	}

	replacer := strings.NewReplacer(
		"{context}", resolved.Context.Name,
		"{site}", resolved.Context.Site,
		"{controller}", resolved.Controller.Name,
		"{account}", resolved.Account.Name,
	)

	return strings.Trim(replacer.Replace(format), " /:@|·")
}

// Snippet returns the integration snippet for a target.
func Snippet(target string) (string, humane.Error) {
	normalized := strings.ToLower(strings.TrimSpace(target))
	if normalized == "omp" || normalized == "ohmyposh" {
		normalized = string(OhMyPosh)
	}

	if normalized == "pwsh" {
		normalized = string(PowerShell)
	}

	if !slices.Contains(Targets(), normalized) {
		return "", humane.New(fmt.Sprintf("There is no prompt integration for %q.", target),
			fmt.Sprintf("Use one of: %s.", strings.Join(Targets(), ", ")))
	}

	data, readErr := snippets.ReadFile("snippets/" + normalized + ".txt")
	if readErr != nil {
		return "", humane.Wrap(readErr, fmt.Sprintf("The %s snippet is missing from this build.", normalized),
			"Report this as a unifi-cli bug.")
	}

	return string(data), nil
}
