package store

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Entry struct {
	Time    time.Time
	Station string
	Title   string
}

// AppendHistory adds one line to the tab-separated history file.
func AppendHistory(path string, entry Entry) error {
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}

	_, writeErr := file.WriteString(formatEntry(entry))

	return errors.Join(writeErr, file.Close())
}

// LoadHistory returns the newest entries, oldest first. When the file holds
// more than twice the limit, it is rewritten with the returned entries only.
func LoadHistory(path string, limit int) ([]Entry, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var entries []Entry

	lines := 0
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		entry, ok := parseEntry(scanner.Text())
		if !ok {
			continue
		}

		lines++
		entries = append(entries, entry)

		if len(entries) > limit {
			entries = entries[1:]
		}
	}

	err = errors.Join(scanner.Err(), file.Close())
	if err != nil {
		return nil, fmt.Errorf("read history %s: %w", path, err)
	}

	if lines > 2*limit {
		var builder strings.Builder
		for _, entry := range entries {
			builder.WriteString(formatEntry(entry))
		}

		err = writeFileAtomic(path, []byte(builder.String()))
		if err != nil {
			return entries, fmt.Errorf("trim history %s: %w", path, err)
		}
	}

	return entries, nil
}

func formatEntry(entry Entry) string {
	return entry.Time.Format(time.RFC3339) + "\t" + clean(entry.Station) + "\t" + clean(entry.Title) + "\n"
}

func parseEntry(line string) (Entry, bool) {
	fields := strings.SplitN(line, "\t", 3)
	if len(fields) != 3 {
		return Entry{}, false
	}

	at, err := time.Parse(time.RFC3339, fields[0])
	if err != nil {
		return Entry{}, false
	}

	return Entry{Time: at, Station: fields[1], Title: fields[2]}, true
}

func clean(value string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(value)
}
