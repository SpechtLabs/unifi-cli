package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"
)

const (
	// scenarioExtension is the file extension of scenario files.
	scenarioExtension = ".yaml"

	// defaultCols and defaultRows size the terminal of a scenario that sets
	// none.
	defaultCols = 120
	defaultRows = 30

	// defaultPause is how long the recording rests after a command's output.
	defaultPause = 1500 * time.Millisecond
)

// scenario describes one recording: the terminal, what happens before the
// recording starts, and the steps that are recorded.
type scenario struct {
	// name is the file name without its extension; the cast is named after
	// it.
	name string

	// Title is a human description of the cast. It is written into the cast
	// header.
	Title string `yaml:"title"`

	// Cols and Rows size the terminal.
	Cols int `yaml:"cols"`
	Rows int `yaml:"rows"`

	// Deterministic freezes the mock controller's clock, for content that
	// must not change between recordings.
	Deterministic bool `yaml:"deterministic"`

	// Setup lists shell commands that run before the recording starts and
	// are not shown, such as signing in.
	Setup []string `yaml:"setup"`

	// Steps are the recorded steps, in order.
	Steps []step `yaml:"steps"`
}

// step is one recorded step. Exactly one of Run, Comment and Clear is set.
type step struct {
	// Run is a command line. It is typed at the prompt and then executed.
	Run string `yaml:"run"`

	// Comment is a line typed at the prompt and not executed, to tell the
	// viewer what comes next.
	Comment string `yaml:"comment"`

	// Clear clears the screen.
	Clear bool `yaml:"clear"`

	// Pause is how long the recording rests after the step, as a duration
	// such as "1.5s". Empty means the default.
	Pause string `yaml:"pause"`

	// rest is Pause, parsed.
	rest time.Duration

	// Keys is the input sent to the command while it runs, for interactive
	// programs.
	Keys []key `yaml:"keys"`
}

// key is one piece of input for an interactive program.
type key struct {
	// Expect waits until the program has printed this text since the
	// previous key, before After starts counting.
	Expect string `yaml:"expect"`

	// After is how long to wait before sending, as a duration such as
	// "500ms".
	After string `yaml:"after"`

	// wait is After, parsed.
	wait time.Duration

	// Send is sent at once, as for a single key press. YAML double-quoted
	// strings spell control characters: "\t", "\r", "\e".
	Send string `yaml:"send"`

	// Type is typed one character at a time, at a human pace.
	Type string `yaml:"type"`
}

// loadScenarios reads every scenario of a directory, sorted by name. With a
// non-empty only, just that scenario is returned.
func loadScenarios(directory, only string) ([]scenario, humane.Error) {
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		return nil, humane.Wrap(readErr, fmt.Sprintf("The scenario directory %q cannot be read.", directory),
			"Pass the directory that holds the scenario files with `-scenarios`.")
	}

	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != scenarioExtension {
			continue
		}

		names = append(names, strings.TrimSuffix(entry.Name(), scenarioExtension))
	}

	sort.Strings(names)

	scenarios := make([]scenario, 0, len(names))

	for _, name := range names {
		if only != "" && only != name {
			continue
		}

		loaded, loadErr := loadScenario(filepath.Join(directory, name+scenarioExtension), name)
		if loadErr != nil {
			return nil, loadErr
		}

		scenarios = append(scenarios, loaded)
	}

	if len(scenarios) == 0 {
		return nil, humane.New(fmt.Sprintf("No scenario was found in %q.", directory),
			"Check the `-scenarios` directory and the name given with `-only`.")
	}

	return scenarios, nil
}

// loadScenario reads and validates one scenario file.
func loadScenario(path, name string) (scenario, humane.Error) {
	data, readErr := os.ReadFile(path) //nolint:gosec // G304: the path comes from the developer's command line
	if readErr != nil {
		return scenario{}, humane.Wrap(readErr, fmt.Sprintf("The scenario %q cannot be read.", path),
			"Check that the file exists and is readable.")
	}

	loaded := scenario{name: name, Cols: defaultCols, Rows: defaultRows}

	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)

	if decodeErr := decoder.Decode(&loaded); decodeErr != nil {
		return scenario{}, humane.Wrap(decodeErr, fmt.Sprintf("The scenario %q is not valid.", path),
			"Compare it with the other files in hack/casts; unknown fields are rejected.")
	}

	if len(loaded.Steps) == 0 {
		return scenario{}, humane.New(fmt.Sprintf("The scenario %q has no steps.", path),
			"Add at least one step with `run`.")
	}

	for index := range loaded.Steps {
		if stepErr := loaded.Steps[index].resolve(); stepErr != nil {
			return scenario{}, humane.Wrap(stepErr, fmt.Sprintf("Step %d of the scenario %q is not valid.", index+1, path),
				"Compare the step with the other files in hack/casts.")
		}
	}

	return loaded, nil
}

// resolve validates a step and parses its durations.
func (current *step) resolve() humane.Error {
	set := 0

	for _, present := range []bool{current.Run != "", current.Comment != "", current.Clear} {
		if present {
			set++
		}
	}

	if set != 1 {
		return humane.New("A step must set exactly one of `run`, `comment` and `clear`.",
			"Split the step into several.")
	}

	rest, restErr := parseDuration(current.Pause, defaultPause)
	if restErr != nil {
		return restErr
	}

	current.rest = rest

	for index := range current.Keys {
		wait, waitErr := parseDuration(current.Keys[index].After, 0)
		if waitErr != nil {
			return waitErr
		}

		current.Keys[index].wait = wait
	}

	return nil
}

// parseDuration reads a duration such as "1.5s"; empty text yields the
// fallback.
func parseDuration(text string, fallback time.Duration) (time.Duration, humane.Error) {
	if text == "" {
		return fallback, nil
	}

	parsed, parseErr := time.ParseDuration(text)
	if parseErr != nil {
		return 0, humane.Wrap(parseErr, fmt.Sprintf("%q is not a duration.", text),
			"Write durations like 1.5s or 300ms.")
	}

	return parsed, nil
}
