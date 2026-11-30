// Package logging provides the application log of unifi-cli: JSON lines in
// a size-rotated file under the state directory, so that a failed command
// can be debugged after the fact.
//
// The log never holds secrets. Every record passes a RedactingHandler that
// blanks the values of attributes whose key looks secret.
//
//	logging.go   the Log and its options
//	level.go     parsing of the --log-level values
//	redact.go    the redacting slog.Handler
//	rotate.go    the size-rotated file
package logging

import (
	"fmt"
	"io"
	"log/slog"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// DefaultMaxSize is the size in bytes at which the log file is rotated.
	DefaultMaxSize int64 = 5 << 20

	// DefaultMaxFiles is the number of log files kept: the current one plus
	// the rotated ones.
	DefaultMaxFiles = 3
)

// options holds the settings of a Log.
type options struct {
	level    slog.Leveler
	mirror   io.Writer
	maxSize  int64
	maxFiles int
}

// Option configures a Log.
type Option func(*options)

// WithLevel sets the lowest level that is written. The default is
// slog.LevelInfo. Use ParseLevel to turn a flag value into a level.
func WithLevel(level slog.Level) Option {
	return func(options *options) { options.level = level }
}

// WithLeveler sets a level that can change while the log is open, such as a
// *slog.LevelVar that is adjusted once the configuration has been read.
func WithLeveler(leveler slog.Leveler) Option {
	return func(options *options) { options.level = leveler }
}

// WithMirror additionally writes every record as human-readable text to the
// given writer, for example stderr.
func WithMirror(mirror io.Writer) Option {
	return func(options *options) { options.mirror = mirror }
}

// WithMaxSize sets the size in bytes at which the log file is rotated.
// Values below one fall back to DefaultMaxSize.
func WithMaxSize(bytes int64) Option {
	return func(options *options) { options.maxSize = bytes }
}

// WithMaxFiles sets how many log files are kept, the current one included.
// Values below one fall back to DefaultMaxFiles.
func WithMaxFiles(count int) Option {
	return func(options *options) { options.maxFiles = count }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{level: slog.LevelInfo}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.level == nil {
		resolved.level = slog.LevelInfo
	}

	if resolved.maxSize < 1 {
		resolved.maxSize = DefaultMaxSize
	}

	if resolved.maxFiles < 1 {
		resolved.maxFiles = DefaultMaxFiles
	}

	return resolved
}

// Log is the application log: a logger and the file behind it.
type Log struct {
	logger *slog.Logger
	file   *rotatingFile
	err    humane.Error
}

// New opens the application log at path, creating the file and its
// directory when needed.
//
// New always returns a usable Log. When the file cannot be opened the logger
// discards its records (it still feeds the mirror, if one is configured) and
// Err explains why, so a broken log never stops a command from running.
func New(path string, options ...Option) *Log {
	resolved := resolveOptions(options)
	handlerOptions := &slog.HandlerOptions{Level: resolved.level}
	handlers := []slog.Handler{}

	file, openErr := openRotatingFile(path, resolved.maxSize, resolved.maxFiles)
	if openErr == nil {
		handlers = append(handlers, slog.NewJSONHandler(file, handlerOptions))
	}

	if resolved.mirror != nil {
		handlers = append(handlers, slog.NewTextHandler(resolved.mirror, handlerOptions))
	}

	return &Log{
		logger: slog.New(NewRedactingHandler(combine(handlers))),
		file:   file,
		err:    openErr,
	}
}

// combine merges handlers into one; no handlers means discarding.
func combine(handlers []slog.Handler) slog.Handler {
	switch len(handlers) {
	case 0:
		return slog.DiscardHandler
	case 1:
		return handlers[0]
	default:
		return slog.NewMultiHandler(handlers...)
	}
}

// Logger returns the logger. It is never nil.
func (log *Log) Logger() *slog.Logger {
	return log.logger
}

// Err reports why the log file could not be opened or, later, written.
// It is nil while the log works.
func (log *Log) Err() humane.Error {
	if log.err != nil {
		return log.err
	}

	if log.file == nil {
		return nil
	}

	return log.file.failure()
}

// Path returns the location of the current log file, or "" when the log
// file could not be opened.
func (log *Log) Path() string {
	if log.file == nil {
		return ""
	}

	return log.file.path
}

// Close flushes and closes the log file. Records logged afterwards are
// dropped. Closing twice is fine.
func (log *Log) Close() humane.Error {
	if log.file == nil {
		return nil
	}

	if closeErr := log.file.Close(); closeErr != nil {
		return humane.Wrap(
			closeErr,
			fmt.Sprintf("The log file %q could not be closed cleanly.", log.file.path),
			"The last log lines may be missing; check the free space of the disk the file is on.",
		)
	}

	return nil
}
