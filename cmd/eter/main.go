package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pr0sp3ro/eter/internal/config"
	"github.com/pr0sp3ro/eter/internal/mpv"
	"github.com/pr0sp3ro/eter/internal/store"
	"github.com/pr0sp3ro/eter/internal/ui"
)

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "eter:", err)
		os.Exit(1)
	}
}

func run() error {
	err := checkPrograms()
	if err != nil {
		return err
	}

	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}

	cfg, err := config.Load(paths.Config)
	if err != nil {
		return err
	}

	stations, err := store.LoadStations(paths.Stations)
	if err != nil {
		return err
	}

	// State and history only make the start more convenient, so a broken
	// file is reported in the interface instead of blocking the start.
	var warnings []string

	state, err := store.LoadState(paths.State)
	if err != nil {
		warnings = append(warnings, err.Error())
	}

	history, err := store.LoadHistory(paths.History, ui.HistoryLimit)
	if err != nil {
		warnings = append(warnings, err.Error())
	}

	client, err := mpv.Connect(paths.Socket, cfg.MpvArgs, paths.MpvLog)
	if err != nil {
		return err
	}

	defer client.Close()

	model, err := ui.New(ui.Options{
		Config:   cfg,
		Paths:    paths,
		Client:   client,
		Stations: stations,
		State:    state,
		History:  history,
		Warning:  strings.Join(warnings, ". "),
	})
	if err != nil {
		return err
	}

	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil {
		return err
	}

	if model.Disconnected() {
		return errors.New("mpv exited, see " + paths.MpvLog)
	}

	return nil
}

// checkPrograms fails early with install hints instead of failing silently
// on the first station. yt-dlp needs a JavaScript runtime for YouTube since
// version 2025.11.12, and Deno is the one it uses by default.
func checkPrograms() error {
	var missing []string

	for _, program := range []string{"mpv", "yt-dlp", "deno"} {
		_, err := exec.LookPath(program)
		if err != nil {
			missing = append(missing, program)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	return fmt.Errorf(
		"missing programs: %s\n"+
			"eter plays through mpv, which reads YouTube with yt-dlp, and yt-dlp needs Deno to play YouTube.\n"+
			"On Arch Linux: sudo pacman -S mpv yt-dlp deno",
		strings.Join(missing, ", "),
	)
}
