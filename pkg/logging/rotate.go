package logging

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// logFileMode keeps the log private to its owner: it names hosts,
	// accounts and devices.
	logFileMode fs.FileMode = 0o600

	// logDirectoryMode is the permission of a directory the log creates.
	logDirectoryMode fs.FileMode = 0o700
)

// rotatingFile is an append-only file that rotates when it reaches a size
// limit: app.log becomes app.log.1, app.log.1 becomes app.log.2, and the
// oldest file beyond the retention count is removed.
type rotatingFile struct {
	path     string
	maxSize  int64
	maxFiles int

	mutex    sync.Mutex
	file     *os.File
	size     int64
	writeErr humane.Error
}

var _ io.WriteCloser = (*rotatingFile)(nil)

// openRotatingFile opens (or creates) the log file at path for appending.
func openRotatingFile(path string, maxSize int64, maxFiles int) (*rotatingFile, humane.Error) {
	if path == "" {
		return nil, humane.New(
			"The application log has no file path, so nothing is being logged.",
			"Set XDG_STATE_HOME to a directory your user can write; the log is kept in `unifi-cli/unifi.log` below it.",
			"Run `unifi config path` to see where unifi-cli expects its files.",
		)
	}

	rotating := &rotatingFile{path: path, maxSize: maxSize, maxFiles: maxFiles}

	if mkdirErr := os.MkdirAll(filepath.Dir(path), logDirectoryMode); mkdirErr != nil {
		return nil, rotating.unopenable(mkdirErr)
	}

	if openErr := rotating.open(); openErr != nil {
		return nil, openErr
	}

	return rotating, nil
}

// unopenable wraps a failure to open the log file.
func (rotating *rotatingFile) unopenable(cause error) humane.Error {
	return humane.Wrap(
		cause,
		fmt.Sprintf("The log file %q could not be opened, so nothing is being logged.", rotating.path),
		fmt.Sprintf("Check that the directory %q exists and is writable by your user.", filepath.Dir(rotating.path)),
		"Or set XDG_STATE_HOME to another directory to keep the log there; run `unifi config path` to check the result.",
	)
}

// open opens the current file for appending and records its size.
func (rotating *rotatingFile) open() humane.Error {
	file, openErr := os.OpenFile(rotating.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
	if openErr != nil {
		return rotating.unopenable(openErr)
	}

	info, statErr := file.Stat()
	if statErr != nil {
		_ = file.Close()

		return rotating.unopenable(statErr)
	}

	rotating.file = file
	rotating.size = info.Size()

	return nil
}

// Write implements io.Writer. slog hands over one complete record per call,
// so a record is never split across two files.
func (rotating *rotatingFile) Write(record []byte) (int, error) {
	rotating.mutex.Lock()
	defer rotating.mutex.Unlock()

	if rotating.file == nil {
		return 0, fs.ErrClosed
	}

	if rotating.size > 0 && rotating.size+int64(len(record)) > rotating.maxSize {
		if rotateErr := rotating.rotate(); rotateErr != nil {
			rotating.writeErr = rotateErr

			return 0, rotating.writeErr
		}
	}

	written, writeErr := rotating.file.Write(record)
	rotating.size += int64(written)

	if writeErr != nil {
		rotating.writeErr = humane.Wrap(
			writeErr,
			fmt.Sprintf("A record could not be appended to the log file %q.", rotating.path),
			"Check the free space of the disk the log file is on.",
		)

		return written, rotating.writeErr
	}

	return written, nil
}

// rotate shifts the files by one generation and starts a fresh one.
func (rotating *rotatingFile) rotate() humane.Error {
	closeErr := rotating.file.Close()
	rotating.file = nil

	if closeErr != nil {
		return humane.Wrap(
			closeErr,
			fmt.Sprintf("The full log file %q could not be closed before rotating it.", rotating.path),
			"Check the free space of the disk the log file is on; its last records could not be flushed.",
		)
	}

	if shiftErr := rotating.shift(); shiftErr != nil {
		// Keep logging into the full file rather than losing records.
		return humane.Wrap(
			errors.Join(shiftErr, rotating.open()),
			fmt.Sprintf("The log file %q could not be rotated.", rotating.path),
			fmt.Sprintf("Delete the rotated files %q by hand if they are no longer needed.", rotating.path+".*"),
		)
	}

	return rotating.open()
}

// shift renames app.log.N to app.log.N+1 from the oldest down, dropping
// whatever falls off the end.
func (rotating *rotatingFile) shift() humane.Error {
	oldest := rotating.maxFiles - 1
	if oldest < 1 {
		return removeIfPresent(rotating.path)
	}

	if removeErr := removeIfPresent(rotating.generation(oldest)); removeErr != nil {
		return removeErr
	}

	for index := oldest - 1; index >= 0; index-- {
		renameErr := os.Rename(rotating.generation(index), rotating.generation(index+1))
		if renameErr != nil && !errors.Is(renameErr, fs.ErrNotExist) {
			return humane.Wrap(
				renameErr,
				fmt.Sprintf("The log file %q could not be renamed to %q.", rotating.generation(index), rotating.generation(index+1)),
				fmt.Sprintf("Check that your user may rename files in the directory %q.", filepath.Dir(rotating.path)),
			)
		}
	}

	return nil
}

// generation returns the path of the index-th rotated file; zero is the
// current file.
func (rotating *rotatingFile) generation(index int) string {
	if index == 0 {
		return rotating.path
	}

	return fmt.Sprintf("%s.%d", rotating.path, index)
}

// removeIfPresent removes a file and ignores that it does not exist.
func removeIfPresent(path string) humane.Error {
	removeErr := os.Remove(path)
	if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return humane.Wrap(
			removeErr,
			fmt.Sprintf("The old log file %q could not be removed.", path),
			fmt.Sprintf("Check that your user may delete files in the directory %q.", filepath.Dir(path)),
		)
	}

	return nil
}

// Close implements io.Closer. Closing twice is fine.
func (rotating *rotatingFile) Close() error {
	rotating.mutex.Lock()
	defer rotating.mutex.Unlock()

	if rotating.file == nil {
		return nil
	}

	closeErr := rotating.file.Close()
	rotating.file = nil

	if closeErr != nil {
		return humane.Wrap(
			closeErr,
			fmt.Sprintf("The log file %q could not be flushed to disk.", rotating.path),
			"Check the free space of the disk the log file is on.",
		)
	}

	return nil
}

// failure reports the most recent write or rotation failure.
func (rotating *rotatingFile) failure() humane.Error {
	rotating.mutex.Lock()
	defer rotating.mutex.Unlock()

	if rotating.writeErr == nil {
		return nil
	}

	return humane.Wrap(
		rotating.writeErr,
		fmt.Sprintf("The log file %q could not be written, so log lines are missing.", rotating.path),
		fmt.Sprintf("Check the free space and the permissions of the directory %q.", filepath.Dir(rotating.path)),
		"Run the command again once the log is writable to capture its diagnostics.",
	)
}
