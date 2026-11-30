//go:build unix

package background

import (
	"encoding/binary"
	"errors"
	"os"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// controllingTerminal is the device of the process's controlling terminal.
const controllingTerminal = "/dev/tty"

// tty is the controlling terminal in raw mode.
type tty struct {
	file     *os.File
	previous *term.State
}

var _ Terminal = (*tty)(nil)

// Open opens the controlling terminal and puts it into raw mode, so that
// the reply to a query is neither echoed nor held back until a line break.
// Close restores the mode.
func Open() (Terminal, humane.Error) {
	file, openErr := os.OpenFile(controllingTerminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if openErr != nil {
		return nil, humane.Wrap(openErr, "The process has no controlling terminal to ask for its background.",
			"Set the color scheme with `--color-scheme dark` or `--color-scheme light`.")
	}

	previous, rawErr := term.MakeRaw(int(file.Fd()))
	if rawErr != nil {
		_ = file.Close()

		return nil, humane.Wrap(rawErr, "The terminal could not be prepared for a query of its background.",
			"Set the color scheme with `--color-scheme dark` or `--color-scheme light`.")
	}

	return &tty{file: file, previous: previous}, nil
}

// Write implements io.Writer.
func (terminal *tty) Write(data []byte) (int, error) {
	return terminal.file.Write(data)
}

// Pending implements Terminal.
func (terminal *tty) Pending() bool {
	return terminal.readable(time.Time{})
}

// Next implements Terminal.
func (terminal *tty) Next(deadline time.Time) (byte, bool) {
	if time.Until(deadline) <= 0 || !terminal.readable(deadline) {
		return 0, false
	}

	buffer := make([]byte, 1)

	count, readErr := unix.Read(int(terminal.file.Fd()), buffer)
	if readErr != nil || count != 1 {
		return 0, false
	}

	return buffer[0], true
}

// readable waits until input is available or the deadline passed; a
// deadline in the past only looks. It uses select(2), which, unlike poll(2)
// and kqueue, works on /dev/tty on macOS.
func (terminal *tty) readable(deadline time.Time) bool {
	descriptor := int(terminal.file.Fd())

	for {
		readSet := unix.FdSet{}
		readSet.Set(descriptor)

		wait := unix.NsecToTimeval(max(time.Until(deadline), 0).Nanoseconds())

		ready, selectErr := unix.Select(descriptor+1, &readSet, nil, nil, &wait)
		if errors.Is(selectErr, unix.EINTR) && time.Until(deadline) > 0 {
			continue
		}

		return selectErr == nil && ready > 0
	}
}

// Unread implements Terminal with TIOCSTI, which puts a byte into the
// terminal's input queue as if it had been typed. Where the kernel does not
// allow that (Linux 6.2 and later by default) the input is lost; Query keeps
// that rare by not running at all when input is already waiting.
func (terminal *tty) Unread(input []byte) {
	// The ioctl reads one byte through a pointer to an int, which is only
	// that byte on a little-endian machine.
	if binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		return
	}

	for _, value := range input {
		if pushErr := unix.IoctlSetPointerInt(int(terminal.file.Fd()), unix.TIOCSTI, int(value)); pushErr != nil {
			return
		}
	}
}

// Close implements Terminal.
func (terminal *tty) Close() error {
	restoreErr := term.Restore(int(terminal.file.Fd()), terminal.previous)

	return errors.Join(restoreErr, terminal.file.Close())
}
