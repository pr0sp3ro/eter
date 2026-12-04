package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type State struct {
	LastStation string            `toml:"last_station,omitempty"`
	Playing     bool              `toml:"playing"`
	Volume      *float64          `toml:"volume,omitempty"`
	Health      map[string]Health `toml:"health,omitempty"`
}

// Health is the result of the last check of a station, keyed by station URL.
type Health struct {
	OK      bool      `toml:"ok"`
	Error   string    `toml:"error,omitempty"`
	Checked time.Time `toml:"checked"`
}

// LoadState returns an empty state when the file does not exist yet.
func LoadState(path string) (State, error) {
	var state State

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}

	if err != nil {
		return state, err
	}

	err = toml.NewDecoder(bytes.NewReader(data)).Decode(&state)
	if err != nil {
		// The next save would overwrite the broken file, so keep a copy.
		backup := path + ".bad"
		renameErr := os.Rename(path, backup)

		if renameErr != nil {
			return State{}, fmt.Errorf("invalid state file %s: %w", path, err)
		}

		return State{}, fmt.Errorf("invalid state file moved to %s: %w", backup, err)
	}

	return state, nil
}

func SaveState(path string, state State) error {
	data, err := toml.Marshal(state)
	if err != nil {
		return err
	}

	return writeFileAtomic(path, data)
}
