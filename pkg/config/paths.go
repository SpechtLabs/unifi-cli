package config

import "path/filepath"

// The environment variables that relocate unifi-cli's files.
const (
	// EnvConfigFile overrides the path of config.yaml.
	EnvConfigFile = "UNIFI_CONFIG"

	// EnvConfigHome is the XDG base directory for configuration.
	EnvConfigHome = "XDG_CONFIG_HOME"

	// EnvStateHome is the XDG base directory for state.
	EnvStateHome = "XDG_STATE_HOME"

	// EnvNoCache turns the on-disk cache off when set to anything but "",
	// "0" or "false", like the --no-cache flag does for one command.
	EnvNoCache = "UNIFI_NO_CACHE"
)

// directoryName is the name of unifi-cli's directory below the base
// directories.
const directoryName = "unifi-cli"

// Paths tells where unifi-cli keeps its files.
type Paths struct {
	// ConfigDir is the configuration directory, ~/.config/unifi-cli.
	ConfigDir string

	// ConfigFile is the configuration file, <ConfigDir>/config.yaml.
	ConfigFile string

	// ThemesDir holds the user's theme files, <ConfigDir>/themes.
	ThemesDir string

	// CredentialsFile is the fallback secret store used when no OS keychain
	// is available, <ConfigDir>/credentials.yaml.
	CredentialsFile string

	// StateDir holds logs and history, ~/.local/state/unifi-cli.
	StateDir string

	// LogFile is the application log, <StateDir>/unifi.log.
	LogFile string

	// HistoryFile is the history of `unifi shell`, <StateDir>/history.
	HistoryFile string

	// CacheDir holds the on-disk cache, <StateDir>/cache. Nothing in it is
	// needed: deleting it only makes the next commands a little slower. An
	// empty value means there is no cache.
	CacheDir string
}

// ResolvePaths computes the paths from the user's home directory and the
// environment. The configuration lives under ~/.config on every platform, so
// dotfiles are portable between machines.
func ResolvePaths(home string, lookupEnv func(string) (string, bool)) Paths {
	configDir := filepath.Join(home, ".config", directoryName)
	if base, set := lookupEnv(EnvConfigHome); set && base != "" {
		configDir = filepath.Join(base, directoryName)
	}

	stateDir := filepath.Join(home, ".local", "state", directoryName)
	if base, set := lookupEnv(EnvStateHome); set && base != "" {
		stateDir = filepath.Join(base, directoryName)
	}

	configFile := filepath.Join(configDir, "config.yaml")
	if override, set := lookupEnv(EnvConfigFile); set && override != "" {
		configFile = override
		configDir = filepath.Dir(override)
	}

	return Paths{
		ConfigDir:       configDir,
		ConfigFile:      configFile,
		ThemesDir:       filepath.Join(configDir, "themes"),
		CredentialsFile: filepath.Join(configDir, "credentials.yaml"),
		StateDir:        stateDir,
		LogFile:         filepath.Join(stateDir, "unifi.log"),
		HistoryFile:     filepath.Join(stateDir, "history"),
		CacheDir:        filepath.Join(stateDir, "cache"),
	}
}
