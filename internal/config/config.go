package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type Action string

const (
	Up          Action = "up"
	Down        Action = "down"
	Top         Action = "top"
	Bottom      Action = "bottom"
	Play        Action = "play"
	Pause       Action = "pause"
	Stop        Action = "stop"
	VolumeUp    Action = "volume_up"
	VolumeDown  Action = "volume_down"
	Mute        Action = "mute"
	SeekBack    Action = "seek_back"
	SeekForward Action = "seek_forward"
	JumpLive    Action = "jump_live"
	Prev        Action = "prev"
	Next        Action = "next"
	Repeat      Action = "repeat"
	Loop        Action = "loop"
	Shuffle     Action = "shuffle"
	Filter      Action = "filter"
	Add         Action = "add"
	Search      Action = "search"
	Rename      Action = "rename"
	Tags        Action = "tags"
	Favorite    Action = "favorite"
	Delete      Action = "delete"
	Check       Action = "check"
	History     Action = "history"
	Help        Action = "help"
	Quit        Action = "quit"
	QuitStop    Action = "quit_stop"
)

type ActionInfo struct {
	Action      Action
	Description string
	keys        []string
}

// Actions lists every bindable action in the order shown in the help screen.
var Actions = []ActionInfo{
	{Up, "Move up", []string{"k", "up"}},
	{Down, "Move down", []string{"j", "down"}},
	{Top, "First station", []string{"g", "home"}},
	{Bottom, "Last station", []string{"G", "end"}},
	{Play, "Play station", []string{"enter"}},
	{Pause, "Pause or resume", []string{"space", "p"}},
	{Stop, "Stop playback", []string{"x"}},
	{VolumeUp, "Volume up", []string{"+", "="}},
	{VolumeDown, "Volume down", []string{"-"}},
	{Mute, "Mute", []string{"m"}},
	{SeekBack, "Seek back", []string{"h", "left"}},
	{SeekForward, "Seek forward", []string{"l", "right"}},
	{JumpLive, "Jump to live", []string{"L"}},
	{Prev, "Previous track (vod)", []string{"<"}},
	{Next, "Next track (vod)", []string{">"}},
	{Repeat, "Repeat playlist (vod)", []string{"r"}},
	{Loop, "Loop track (vod)", []string{"y"}},
	{Shuffle, "Shuffle (vod)", []string{"z"}},
	{Filter, "Filter stations", []string{"/"}},
	{Add, "Add station from URL", []string{"a"}},
	{Search, "Search YouTube", []string{"s"}},
	{Rename, "Rename station", []string{"e"}},
	{Tags, "Edit tags", []string{"t"}},
	{Favorite, "Toggle favorite", []string{"f"}},
	{Delete, "Delete station", []string{"d"}},
	{Check, "Check all stations", []string{"c"}},
	{History, "Playback history", []string{"H"}},
	{Help, "Help", []string{"?"}},
	{Quit, "Quit, keep playing", []string{"q"}},
	{QuitStop, "Quit and stop mpv", []string{"Q"}},
}

type Config struct {
	YtdlFormat string              `toml:"ytdl_format"`
	BackBuffer string              `toml:"back_buffer"`
	SeekStep   int                 `toml:"seek_step"`
	VolumeStep int                 `toml:"volume_step"`
	MpvArgs    []string            `toml:"mpv_args"`
	Keys       map[string][]string `toml:"keys"`

	Keymap Keymap `toml:"-"`
}

type Keymap struct {
	byKey    map[string]Action
	byAction map[Action][]string
}

// Action returns the action bound to a key as reported by Bubble Tea, or "".
func (k Keymap) Action(key string) Action {
	return k.byKey[key]
}

// Keys returns the display names of the keys bound to an action.
func (k Keymap) Keys(action Action) []string {
	return k.byAction[action]
}

// Load reads the configuration file. A missing file means defaults: the
// application never creates or writes this file.
func Load(path string) (Config, error) {
	config := Config{
		YtdlFormat: "bestaudio/best",
		BackBuffer: "128MiB",
		SeekStep:   10,
		VolumeStep: 5,
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return config, err
	}

	if err == nil {
		decoder := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()

		err = decoder.Decode(&config)
		if err != nil {
			return config, fmt.Errorf("invalid configuration in %s: %w", path, err)
		}
	}

	err = config.validate()
	if err != nil {
		return config, fmt.Errorf("invalid configuration in %s: %w", path, err)
	}

	config.Keymap, err = buildKeymap(config.Keys)
	if err != nil {
		return config, fmt.Errorf("invalid configuration in %s: %w", path, err)
	}

	return config, nil
}

func (config Config) validate() error {
	if strings.TrimSpace(config.YtdlFormat) == "" {
		return errors.New("ytdl_format must not be empty")
	}

	if strings.TrimSpace(config.BackBuffer) == "" {
		return errors.New("back_buffer must not be empty")
	}

	if config.SeekStep <= 0 || config.VolumeStep <= 0 {
		return errors.New("seek_step and volume_step must be positive")
	}

	return nil
}

func buildKeymap(overrides map[string][]string) (Keymap, error) {
	keymap := Keymap{
		byKey:    map[string]Action{},
		byAction: map[Action][]string{},
	}

	known := map[Action]bool{}
	for _, info := range Actions {
		known[info.Action] = true
	}

	for name := range overrides {
		if !known[Action(name)] {
			return keymap, fmt.Errorf("unknown action %q in [keys]", name)
		}
	}

	for _, info := range Actions {
		keys, overridden := overrides[string(info.Action)]
		if !overridden {
			keys = info.keys
		}

		for _, name := range keys {
			key := teaKey(name)
			if key == "" {
				return keymap, fmt.Errorf("empty key for action %q", info.Action)
			}

			other, taken := keymap.byKey[key]
			if taken {
				return keymap, fmt.Errorf("key %q is bound to both %q and %q", name, other, info.Action)
			}

			keymap.byKey[key] = info.Action
			keymap.byAction[info.Action] = append(keymap.byAction[info.Action], name)
		}
	}

	return keymap, nil
}

// teaKey converts a configured key name to the string Bubble Tea reports for it.
func teaKey(name string) string {
	if name == "space" {
		return " "
	}

	return name
}
