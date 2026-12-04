package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	config, err := Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}

	if config.YtdlFormat != "bestaudio/best" || config.SeekStep != 10 {
		t.Fatalf("unexpected defaults: %+v", config)
	}

	if config.Keymap.Action(" ") != Pause || config.Keymap.Action("q") != Quit {
		t.Fatal("default keys are not bound")
	}
}

func TestLoadOverridesKeys(t *testing.T) {
	path := writeConfig(t, `
seek_step = 30

[keys]
repeat = []
rename = ["r"]
pause = ["space"]
`)

	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if config.SeekStep != 30 {
		t.Fatalf("seek_step = %d", config.SeekStep)
	}

	if config.Keymap.Action("r") != Rename || config.Keymap.Action("e") != "" {
		t.Fatal("rename was not moved to r")
	}

	if config.Keymap.Action("p") != "" || config.Keymap.Action(" ") != Pause {
		t.Fatal("pause keys were not replaced")
	}
}

func TestLoadRejectsInvalidKeys(t *testing.T) {
	cases := map[string]string{
		"conflict":       "[keys]\nrename = [\"r\"]\n",
		"unknown action": "[keys]\nrewind = [\"w\"]\n",
		"unknown option": "volume = 50\n",
	}

	for name, content := range cases {
		_, err := Load(writeConfig(t, content))
		if err == nil || !strings.Contains(err.Error(), "invalid configuration") {
			t.Errorf("%s: expected configuration error, got %v", name, err)
		}
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}
