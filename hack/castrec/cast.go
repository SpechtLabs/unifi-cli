package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// castVersion is the asciicast format version written.
	castVersion = 2

	// maxIdle caps the gap between two events, so nobody watches a pause.
	maxIdle = 2 * time.Second

	// castFileMode is the permission of a written cast; casts are published.
	castFileMode = 0o644

	// The terminal colors written into every cast: the dark variant of the
	// default unifi-cli theme. Players use them for the background, for
	// unstyled text and for the 16 base colors, whatever the color scheme of
	// the page around them; the recorded programs set everything else as
	// 24-bit colors themselves.
	themeForeground = "#f4f5f6"
	themeBackground = "#0b0c0e"
	themePalette    = "#1c1e23:#f0383b:#39cc64:#f5a524:#4797ff:#a259ff:#38cccc:#9ea2ab:" +
		"#555963:#f0527a:#39cc64:#f5a524:#8fa2ff:#a259ff:#38cccc:#f4f5f6"
)

// event is one chunk of terminal output at a point in time.
type event struct {
	at   time.Duration
	data string
}

// cast is a recording in the making: the terminal size and the output
// events on a virtual clock.
type cast struct {
	title  string
	cols   int
	rows   int
	now    time.Duration
	events []event
}

// header is the first line of an asciicast v2 file.
type header struct {
	Version int               `json:"version"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	Title   string            `json:"title,omitempty"`
	Env     map[string]string `json:"env"`
	Theme   *palette          `json:"theme,omitempty"`
}

// palette is the terminal theme of an asciicast header.
type palette struct {
	Foreground string `json:"fg"`
	Background string `json:"bg"`
	Palette    string `json:"palette"`
}

// emit records output at the current time.
func (recording *cast) emit(data string) {
	recording.events = append(recording.events, event{at: recording.now, data: data})
}

// emitAt records output at an explicit time and moves the clock there.
func (recording *cast) emitAt(at time.Duration, data string) {
	if at < recording.now {
		at = recording.now
	}

	recording.now = at
	recording.emit(data)
}

// advance moves the clock forward.
func (recording *cast) advance(by time.Duration) {
	recording.now += by
}

// compact returns the events with every idle gap capped at maxIdle.
func (recording *cast) compact() []event {
	compacted := make([]event, 0, len(recording.events))

	var shift, previous time.Duration

	for _, current := range recording.events {
		if gap := current.at - previous; gap > maxIdle {
			shift += gap - maxIdle
		}

		previous = current.at
		compacted = append(compacted, event{at: current.at - shift, data: current.data})
	}

	return compacted
}

// write stores the recording as an asciicast v2 file.
func (recording *cast) write(path string) humane.Error {
	file, createErr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, castFileMode) //nolint:gosec // G302,G304: casts are public files at a developer-chosen path
	if createErr != nil {
		return humane.Wrap(createErr, fmt.Sprintf("The cast %q cannot be written.", path),
			"Check that the output directory exists and is writable.")
	}

	writer := bufio.NewWriter(file)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	encodeErr := encoder.Encode(header{
		Version: castVersion,
		Width:   recording.cols,
		Height:  recording.rows,
		Title:   recording.title,
		Env:     map[string]string{"TERM": termName, "SHELL": "/bin/sh"},
		Theme:   &palette{Foreground: themeForeground, Background: themeBackground, Palette: themePalette},
	})

	for _, current := range recording.compact() {
		if encodeErr != nil {
			break
		}

		encodeErr = encoder.Encode([]any{roundSeconds(current.at), "o", current.data})
	}

	if encodeErr == nil {
		encodeErr = writer.Flush()
	}

	closeErr := file.Close()

	if encodeErr != nil || closeErr != nil {
		return humane.New(fmt.Sprintf("The cast %q could not be written completely.", path),
			"Check the free disk space and run the recording again.")
	}

	return nil
}

// roundSeconds returns a duration as seconds with millisecond precision.
func roundSeconds(value time.Duration) float64 {
	return float64(value.Milliseconds()) / 1000 //nolint:mnd // milliseconds per second
}
