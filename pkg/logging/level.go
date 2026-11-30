package logging

import (
	"fmt"
	"log/slog"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Levels returns the level names ParseLevel accepts, least severe first.
// Shell completion offers them.
func Levels() []string {
	return []string{"debug", "info", "warn", "error"}
}

// ParseLevel turns a level name into a slog.Level. Names are matched
// without regard to case; "warning" is accepted for "warn". On failure the
// returned level is slog.LevelInfo.
func ParseLevel(name string) (slog.Level, humane.Error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, humane.New(
			fmt.Sprintf("The log level %q is not known.", name),
			fmt.Sprintf("Use one of: %s.", strings.Join(Levels(), ", ")),
		)
	}
}
