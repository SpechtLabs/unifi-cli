// Command castrec records the terminal casts of the documentation website.
//
// It reads scenario files, runs each one against a fresh mock controller on
// a pseudo-terminal, and writes an asciicast v2 file per scenario. There is
// no interactive shell in a recording: castrec draws a neutral prompt
// itself, "types" each command, and records what the command prints with
// the time it took. Interactive programs get their keys from the scenario.
//
// Every recording runs in a scratch directory with an environment built
// from nothing, and every cast is checked before the run succeeds: it must
// be well-formed and colored, leave the alternate screen, and contain no
// user name, host name, home directory or address of the build machine.
//
//	main.go      flags and the run loop
//	scenario.go  the scenario file format
//	recorder.go  the session: mock controller, pseudo-terminal, typing
//	cast.go      the asciicast writer
//	check.go     the checks every cast must pass
//
// Run it through `mise run docs:casts`.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// castExtension is the file extension of the written casts.
const castExtension = ".cast"

// settings are the command-line settings.
type settings struct {
	binDir    string
	scenarios string
	out       string
	listen    string
	only      string
	checkOnly bool
}

func main() {
	os.Exit(run())
}

// run parses the flags, records and checks, and returns the exit code.
func run() int {
	parsed := settings{}

	flag.StringVar(&parsed.binDir, "bin", "bin", "directory that holds the unifi and unifi-mock binaries")
	flag.StringVar(&parsed.scenarios, "scenarios", "hack/casts", "directory that holds the scenario files")
	flag.StringVar(&parsed.out, "out", "docs/.vuepress/public/casts", "directory the casts are written to")
	flag.StringVar(&parsed.listen, "listen", "localhost:8443", "address the mock controller listens on; it shows in the recordings")
	flag.StringVar(&parsed.only, "only", "", "record only the scenario of this name")
	flag.BoolVar(&parsed.checkOnly, "check", false, "check the existing casts instead of recording")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if runErr := execute(ctx, os.Stdout, parsed); runErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "castrec: %s\n", runErr.Error())

		for _, advice := range runErr.Advice() {
			_, _ = fmt.Fprintf(os.Stderr, "  - %s\n", advice)
		}

		if cause := runErr.Cause(); cause != nil {
			_, _ = fmt.Fprintf(os.Stderr, "  caused by: %s\n", cause.Error())
		}

		return 1
	}

	return 0
}

// execute records and checks every selected scenario.
func execute(ctx context.Context, writer io.Writer, parsed settings) humane.Error {
	binDir, absErr := filepath.Abs(parsed.binDir)
	if absErr != nil {
		return humane.Wrap(absErr, fmt.Sprintf("The binary directory %q cannot be resolved.", parsed.binDir),
			"Pass an existing directory with `-bin`.")
	}

	scenarios, loadErr := loadScenarios(parsed.scenarios, parsed.only)
	if loadErr != nil {
		return loadErr
	}

	var total int64

	for _, current := range scenarios {
		path := filepath.Join(parsed.out, current.name+castExtension)
		scratch := ""

		if !parsed.checkOnly {
			recorded, recordErr := recordScenario(ctx, current, binDir, parsed.listen, path)
			if recordErr != nil {
				return recordErr
			}

			scratch = recorded

			// The port is free again a moment after the mock controller is
			// gone.
			sleep(ctx, mockProbe)
		}

		result, checkErr := checkCast(path, current.name, scratch)
		if checkErr != nil {
			return checkErr
		}

		total += result.bytes

		_, _ = fmt.Fprintf(writer, "%-12s %6.1f KiB  %5.1fs  %5d events  %dx%d\n",
			result.name, float64(result.bytes)/1024, result.duration.Seconds(), result.events, current.Cols, current.Rows) //nolint:mnd // bytes per KiB
	}

	_, _ = fmt.Fprintf(writer, "%-12s %6.1f KiB\n", "total", float64(total)/1024) //nolint:mnd // bytes per KiB

	return nil
}

// recordScenario records one scenario into a cast file and returns the
// scratch directory it ran in, which must not show in the cast.
func recordScenario(ctx context.Context, current scenario, binDir, listen, path string) (string, humane.Error) {
	recorder, sessionErr := newSession(current, binDir, listen)
	if sessionErr != nil {
		return "", sessionErr
	}

	defer recorder.close()

	if mockErr := recorder.startMock(ctx); mockErr != nil {
		return "", mockErr
	}

	if setupErr := recorder.setup(ctx); setupErr != nil {
		return "", setupErr
	}

	recording, recordErr := recorder.record(ctx)
	if recordErr != nil {
		return "", recordErr
	}

	return recorder.root, recording.write(path)
}
