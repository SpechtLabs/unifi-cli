package resourcecmd

import (
	"fmt"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	resourcesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// target names an object the way every action result does: by its kind in
// words, its name and its identifier.
func (config *config) target(object api.Manifest) support.ActionTarget {
	return support.ActionTarget{Kind: config.descriptor.Singular, Name: object.Metadata.Name, ID: object.Metadata.ID}
}

// acted returns the structured result of an action on one object.
func (config *config) acted(status, action string, object api.Manifest, changes []manifest.Change, message string) support.ActionResult {
	return support.ActionResult{
		Status:  status,
		Action:  action,
		Target:  config.target(object),
		Changes: changeSentences(changes),
		Message: message,
	}
}

// wouldChange returns the structured result of a dry run: what the action
// would do, worded as intentions, with nothing done.
func (config *config) wouldChange(action string, object api.Manifest, changes []manifest.Change, message string) support.ActionResult {
	result := support.WouldChange(action, config.target(object), intentions(changes)...)
	result.Message = message

	return result
}

// intentions words field changes as what would happen, one sentence each.
func intentions(changes []manifest.Change) []string {
	sentences := changeSentences(changes)

	replacer := strings.NewReplacer("Changed ", "Would change ", "Set ", "Would set ", "Removed ", "Would remove ")

	for index, sentence := range sentences {
		// Only the verb that leads the sentence is reworded, not a value
		// that happens to hold the same word.
		verb, rest, _ := strings.Cut(sentence, " ")
		sentences[index] = replacer.Replace(verb+" ") + rest
	}

	return sentences
}

// changeSentences words field changes, one sentence each. The changes are
// expected to be redacted already; a changed secret is only said to have
// changed.
func changeSentences(changes []manifest.Change) []string {
	sentences := make([]string, 0, len(changes))

	for _, change := range changes {
		switch {
		case change.Secret:
			sentences = append(sentences, fmt.Sprintf("Changed %s.", change.Path))
		case change.Old == nil:
			sentences = append(sentences, fmt.Sprintf("Set %s to %s.", change.Path, valueWords(change.New)))
		case change.New == nil:
			sentences = append(sentences, fmt.Sprintf("Removed %s (was %s).", change.Path, valueWords(change.Old)))
		default:
			sentences = append(sentences, fmt.Sprintf("Changed %s from %s to %s.", change.Path, valueWords(change.Old), valueWords(change.New)))
		}
	}

	return sentences
}

// valueWords renders a value inside a sentence; an empty value is shown as
// a pair of quotes rather than as nothing.
func valueWords(value any) string {
	text := resourcesview.Compact(value)
	if text == "" {
		return `""`
	}

	return text
}
