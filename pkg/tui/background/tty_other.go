//go:build !unix

package background

import humane "github.com/sierrasoftworks/humane-errors-go"

// Open reports that this platform has no controlling terminal to ask. The
// caller then relies on the environment and the default.
func Open() (Terminal, humane.Error) {
	return nil, humane.New("The terminal's background cannot be asked for on this platform.",
		"Set the color scheme with `--color-scheme dark` or `--color-scheme light`.")
}
