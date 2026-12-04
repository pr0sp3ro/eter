// Package store reads and writes the files the application owns: the station
// list, the playback state and the history.
package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type Kind string

const (
	Live Kind = "live"
	VOD  Kind = "vod"
)

type Station struct {
	Name     string   `toml:"name"`
	URL      string   `toml:"url"`
	Kind     Kind     `toml:"kind"`
	Tags     []string `toml:"tags,omitempty"`
	Favorite bool     `toml:"favorite,omitempty"`
}

type stationsFile struct {
	Stations []Station `toml:"stations"`
}

const stationsHeader = "# Written by eter. Manual edits are kept, comments and formatting are not.\n\n"

// LoadStations returns no stations when the file does not exist yet.
func LoadStations(path string) ([]Station, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var file stationsFile

	decoder := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()

	err = decoder.Decode(&file)
	if err != nil {
		return nil, fmt.Errorf("invalid stations file %s: %w", path, err)
	}

	err = validateStations(file.Stations)
	if err != nil {
		return nil, fmt.Errorf("invalid stations file %s: %w", path, err)
	}

	return file.Stations, nil
}

func SaveStations(path string, stations []Station) error {
	data, err := toml.Marshal(stationsFile{Stations: stations})
	if err != nil {
		return err
	}

	return writeFileAtomic(path, append([]byte(stationsHeader), data...))
}

func validateStations(stations []Station) error {
	seen := map[string]bool{}

	for i, station := range stations {
		if strings.TrimSpace(station.Name) == "" || strings.TrimSpace(station.URL) == "" {
			return fmt.Errorf("station %d needs a name and a url", i+1)
		}

		if station.Kind != Live && station.Kind != VOD {
			return fmt.Errorf("station %q: kind must be %q or %q", station.Name, Live, VOD)
		}

		if seen[station.URL] {
			return fmt.Errorf("station %q: url %s is listed twice", station.Name, station.URL)
		}

		seen[station.URL] = true
	}

	return nil
}
