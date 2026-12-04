// Package config resolves application paths and loads the read-only configuration file.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

type Paths struct {
	Config   string
	Stations string
	State    string
	History  string
	MpvLog   string
	Socket   string
}

func ResolvePaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}

	configDir, err := xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err != nil {
		return Paths{}, err
	}

	dataDir, err := xdgDir("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	if err != nil {
		return Paths{}, err
	}

	stateDir, err := xdgDir("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	if err != nil {
		return Paths{}, err
	}

	stateDir = filepath.Join(stateDir, "eter")

	return Paths{
		Config:   filepath.Join(configDir, "eter", "config.toml"),
		Stations: filepath.Join(dataDir, "eter", "stations.toml"),
		State:    filepath.Join(stateDir, "state.toml"),
		History:  filepath.Join(stateDir, "history.tsv"),
		MpvLog:   filepath.Join(stateDir, "mpv.log"),
		Socket:   socketPath(),
	}, nil
}

func xdgDir(variable string, fallback string) (string, error) {
	dir := os.Getenv(variable)
	if dir == "" {
		return fallback, nil
	}

	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%s must be an absolute path", variable)
	}

	return dir, nil
}

func socketPath() string {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir != "" && filepath.IsAbs(runtimeDir) {
		return filepath.Join(runtimeDir, "eter.sock")
	}

	return filepath.Join(os.TempDir(), fmt.Sprintf("eter-%d.sock", os.Getuid()))
}
