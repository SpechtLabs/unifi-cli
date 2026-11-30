package support

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The timing of the progress line.
const (
	// progressDelay is how long a command may take before it says what it
	// is doing. Most commands finish sooner and never show the line, so
	// nothing flickers.
	progressDelay = 300 * time.Millisecond

	// progressTick is how often the spinner turns.
	progressTick = 100 * time.Millisecond
)

// clearLine returns the cursor to the start of the line and erases it.
const clearLine = "\r\x1b[K"

// spinnerFrames returns the frames of the spinner for a glyph set.
func spinnerFrames(glyphs theme.Glyphs) []string {
	if glyphs.Set == theme.GlyphsASCII {
		return []string{"|", "/", "-", `\`}
	}

	return []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
}

// Progress is the handle of a progress line: one line on the diagnostics
// stream that says what a command is waiting for, as in "Listing clients…".
// The zero value and a nil handle do nothing, so callers never check.
type Progress struct {
	mu      sync.Mutex
	label   string
	stopped bool
	stop    context.CancelFunc
	done    chan struct{}
}

// Progress says what the command is doing while it waits. On a terminal,
// once the wait exceeds a third of a second, a single line with a spinner
// and the label appears on the diagnostics stream; it is erased before the
// command prints anything. Nothing is shown when the diagnostics stream is
// not a terminal, so pipes, logs and scripts stay clean, and the result
// stream is never written to.
//
// A scope has one progress line. Calling Progress again replaces the label
// of the running one, which is how a long command reports its steps
// ("Exporting 12 of 22 kinds…"). Stop the returned handle, usually with
// defer, when the wait is over; Emit, Print, Note and every question stop
// the line as well.
func (scope *Scope) Progress(label string) *Progress {
	scope.progressMu.Lock()
	defer scope.progressMu.Unlock()

	if running := scope.progress; running != nil && !running.finished() {
		running.Update(label)

		return running
	}

	started := &Progress{label: label}
	scope.progress = started

	// Without a terminal, and under a full-screen program, the handle is
	// live but draws nothing.
	if scope.progressOff || !isTerminalWriter(scope.Cmd.ErrOrStderr()) {
		return started
	}

	ctx, cancel := context.WithCancel(scope.Context())
	started.stop, started.done = cancel, make(chan struct{})

	go started.run(ctx, scope.Cmd.ErrOrStderr(), scope.Theme, scope.Width)

	return started
}

// Working is Progress for the usual case: a command names what it is about
// to wait for, without the ellipsis, in one line right after Begin:
//
//	defer scope.Working("Listing clients").Stop()
//
// The line covers connecting and fetching, and is gone when the command
// prints its result, asks a question or returns an error.
func (scope *Scope) Working(label string) *Progress {
	return scope.Progress(label + scope.Theme.Glyphs.Ellipsis)
}

// working reports whether a progress line is running.
func (scope *Scope) working() bool {
	scope.progressMu.Lock()
	defer scope.progressMu.Unlock()

	return scope.progress != nil && !scope.progress.finished()
}

// silenceProgress stops the progress line and keeps new ones from being
// drawn: a full-screen program owns the terminal from here on.
func (scope *Scope) silenceProgress() {
	scope.StopProgress()

	scope.progressMu.Lock()
	scope.progressOff = true
	scope.progressMu.Unlock()
}

// StopProgress erases the scope's progress line, if one is showing.
// Full-screen programs call it before they take over the terminal.
func (scope *Scope) StopProgress() {
	scope.progressMu.Lock()
	running := scope.progress
	scope.progressMu.Unlock()

	running.Stop()
}

// Update replaces what the progress line says.
func (progress *Progress) Update(label string) {
	if progress == nil {
		return
	}

	progress.mu.Lock()
	defer progress.mu.Unlock()

	progress.label = label
}

// Stop erases the progress line. It returns once the line is gone, so that
// what the command prints next starts on a clean line. Stopping twice is
// fine.
func (progress *Progress) Stop() {
	if progress == nil {
		return
	}

	progress.mu.Lock()
	already := progress.stopped
	progress.stopped = true
	progress.mu.Unlock()

	if already || progress.stop == nil {
		return
	}

	progress.stop()
	<-progress.done
}

// finished reports whether the line was stopped.
func (progress *Progress) finished() bool {
	progress.mu.Lock()
	defer progress.mu.Unlock()

	return progress.stopped
}

// current returns the label.
func (progress *Progress) current() string {
	progress.mu.Lock()
	defer progress.mu.Unlock()

	return progress.label
}

// run draws the line until the context ends: nothing during the delay, then
// one frame per tick. It erases the line when it leaves.
func (progress *Progress) run(ctx context.Context, writer io.Writer, lineTheme theme.Theme, width int) {
	defer close(progress.done)

	delay := time.NewTimer(progressDelay)
	defer delay.Stop()

	select {
	case <-ctx.Done():
		return
	case <-delay.C:
	}

	frames := spinnerFrames(lineTheme.Glyphs)
	ticker := time.NewTicker(progressTick)

	defer ticker.Stop()
	defer func() { _, _ = io.WriteString(writer, clearLine) }()

	for frame := 0; ; frame++ {
		line := lineTheme.Style(theme.TonePrimary).Render(frames[frame%len(frames)]) + " " +
			lineTheme.Style(theme.ToneMuted).Render(progress.current())

		if width > 0 {
			line = format.Truncate(line, width-1, lineTheme.Glyphs.Ellipsis)
		}

		_, _ = fmt.Fprint(writer, clearLine+line)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
