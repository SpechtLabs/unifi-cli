package manifest

import (
	"context"
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
)

// Result is the outcome of one executed step.
type Result struct {
	// Step is the step that was executed.
	Step Step `json:"step" yaml:"step"`

	// Error is why the step failed; nil when it succeeded.
	Error humane.Error `json:"-" yaml:"-"`

	// Message is the text of Error, for structured output.
	Message string `json:"error,omitempty" yaml:"error,omitempty"`
}

// Apply executes a plan step by step. It keeps going after a failed step so
// that one rejected object does not block the rest, and reports every
// outcome. The returned error summarizes the failures; nil means every step
// succeeded.
func Apply(ctx context.Context, client unifi.Client, plan Plan) ([]Result, humane.Error) {
	results := make([]Result, 0, len(plan.Steps))
	failed := 0

	for _, step := range plan.Steps {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return results, humane.Wrap(ctxErr, "Applying was canceled before every step ran.",
				"Run `unifi diff` to see what is still pending, then apply again.")
		}

		stepErr := execute(ctx, client, plan, step)
		result := Result{Step: step, Error: stepErr}

		if stepErr != nil {
			failed++
			result.Message = stepErr.Error()
		}

		results = append(results, result)
	}

	if failed > 0 {
		return results, humane.New(fmt.Sprintf("%d of %d changes could not be applied.", failed, plan.Count(ActionCreate)+plan.Count(ActionUpdate)+plan.Count(ActionDelete)),
			"Run `unifi diff -f <file>` to list the changes that are still pending.",
			"Fix the manifests and apply again; objects that were applied are left as they are.")
	}

	return results, nil
}

// execute runs one step against the controller.
func execute(ctx context.Context, client unifi.Client, plan Plan, step Step) humane.Error {
	switch step.Action {
	case ActionCreate:
		_, createErr := client.CreateResource(ctx, plan.Site, step.Descriptor, step.Manifest)
		return createErr
	case ActionUpdate:
		_, updateErr := client.UpdateResource(ctx, plan.Site, step.Descriptor, step.Manifest)
		return updateErr
	case ActionDelete:
		return client.DeleteResource(ctx, plan.Site, step.Descriptor, step.Manifest.Metadata.ID)
	case ActionUnchanged:
		return nil
	}

	return nil
}

// Summary counts the outcomes of applying.
type Summary struct {
	// Created is the number of objects that were created.
	Created int `json:"created" yaml:"created"`

	// Updated is the number of objects that were updated.
	Updated int `json:"updated" yaml:"updated"`

	// Deleted is the number of objects that were deleted.
	Deleted int `json:"deleted" yaml:"deleted"`

	// Unchanged is the number of objects that already matched.
	Unchanged int `json:"unchanged" yaml:"unchanged"`

	// Failed is the number of objects the controller rejected.
	Failed int `json:"failed" yaml:"failed"`
}

// Add returns the sum of two summaries.
func (summary Summary) Add(other Summary) Summary {
	return Summary{
		Created:   summary.Created + other.Created,
		Updated:   summary.Updated + other.Updated,
		Deleted:   summary.Deleted + other.Deleted,
		Unchanged: summary.Unchanged + other.Unchanged,
		Failed:    summary.Failed + other.Failed,
	}
}

// Changed returns the number of objects that were or would be changed.
func (summary Summary) Changed() int {
	return summary.Created + summary.Updated + summary.Deleted
}

// Total returns the number of objects counted.
func (summary Summary) Total() int {
	return summary.Changed() + summary.Unchanged + summary.Failed
}

// Summarize counts the outcomes of executed steps.
func Summarize(results []Result) Summary {
	summary := Summary{}

	for _, result := range results {
		if result.Error != nil {
			summary.Failed++
			continue
		}

		summary = summary.Add(countAction(result.Step.Action))
	}

	return summary
}

// Summary counts what applying the plan would do.
func (plan Plan) Summary() Summary {
	summary := Summary{}

	for _, step := range plan.Steps {
		summary = summary.Add(countAction(step.Action))
	}

	return summary
}

// countAction returns the summary of one successful step.
func countAction(action Action) Summary {
	switch action {
	case ActionCreate:
		return Summary{Created: 1}
	case ActionUpdate:
		return Summary{Updated: 1}
	case ActionDelete:
		return Summary{Deleted: 1}
	case ActionUnchanged:
		return Summary{Unchanged: 1}
	}

	return Summary{}
}
