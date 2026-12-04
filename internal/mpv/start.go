package mpv

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const startTimeout = 10 * time.Second

// Connect attaches to the mpv instance listening on socket, or starts a new
// detached one that keeps playing after this process exits.
func Connect(socket string, extraArgs []string, logPath string) (*Client, error) {
	client, err := Dial(socket)
	if err == nil {
		return client, nil
	}

	err = removeStaleSocket(socket)
	if err != nil {
		return nil, err
	}

	exited, err := spawn(socket, extraArgs, logPath)
	if err != nil {
		return nil, err
	}

	deadline := time.Now().Add(startTimeout)

	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return nil, fmt.Errorf("mpv exited during startup: %s (log: %s)", lastLine(logPath), logPath)
		case <-time.After(50 * time.Millisecond):
		}

		client, err = Dial(socket)
		if err == nil {
			return client, nil
		}
	}

	return nil, fmt.Errorf("mpv did not open %s in time (log: %s)", socket, logPath)
}

func spawn(socket string, extraArgs []string, logPath string) (<-chan struct{}, error) {
	err := os.MkdirAll(filepath.Dir(logPath), 0o700)
	if err != nil {
		return nil, err
	}

	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}

	defer logFile.Close()

	// --quiet drops the status line, which mpv writes every second even
	// when the output is not a terminal.
	args := []string{
		"--idle=yes",
		"--no-video",
		"--quiet",
		"--input-ipc-server=" + socket,
	}

	cmd := exec.Command("mpv", append(args, extraArgs...)...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	// A new session keeps mpv alive when the terminal running eter closes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}

	exited := make(chan struct{})

	go func() {
		cmd.Wait()
		close(exited)
	}()

	return exited, nil
}

// removeStaleSocket deletes a socket file left behind by an mpv instance that
// is no longer running. Anything other than a socket is left untouched.
func removeStaleSocket(socket string) error {
	info, err := os.Lstat(socket)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s exists and is not a socket", socket)
	}

	return os.Remove(socket)
}

func lastLine(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}

	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) == 0 || len(lines[len(lines)-1]) == 0 {
		return "no output"
	}

	return string(lines[len(lines)-1])
}
