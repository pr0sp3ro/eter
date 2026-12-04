package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStationsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "eter", "stations.toml")
	stations := []Station{
		{Name: "Lofi", URL: "https://www.youtube.com/@example/live", Kind: Live, Tags: []string{"lofi"}, Favorite: true},
		{Name: "Mix", URL: "https://www.youtube.com/watch?v=abc", Kind: VOD},
	}

	err := SaveStations(path, stations)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadStations(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(loaded) != 2 || loaded[0].Name != "Lofi" || !loaded[0].Favorite || loaded[1].Kind != VOD {
		t.Fatalf("unexpected stations: %+v", loaded)
	}
}

func TestLoadStationsRejectsInvalidFile(t *testing.T) {
	cases := map[string]string{
		"kind":      "[[stations]]\nname = \"A\"\nurl = \"u\"\nkind = \"radio\"\n",
		"duplicate": "[[stations]]\nname = \"A\"\nurl = \"u\"\nkind = \"vod\"\n[[stations]]\nname = \"B\"\nurl = \"u\"\nkind = \"vod\"\n",
		"no name":   "[[stations]]\nurl = \"u\"\nkind = \"vod\"\n",
	}

	for name, content := range cases {
		path := filepath.Join(t.TempDir(), "stations.toml")

		err := os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		_, err = LoadStations(path)
		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestHistoryKeepsNewestAndTrimsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.tsv")
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	for i := range 7 {
		entry := Entry{
			Time:    start.Add(time.Duration(i) * time.Minute),
			Station: "Station",
			Title:   "Track\t" + string(rune('A'+i)),
		}

		err := AppendHistory(path, entry)
		if err != nil {
			t.Fatal(err)
		}
	}

	entries, err := LoadHistory(path, 3)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 3 || entries[0].Title != "Track E" || entries[2].Title != "Track G" {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if lines := strings.Count(string(data), "\n"); lines != 3 {
		t.Fatalf("history file has %d lines after trimming, want 3", lines)
	}
}
