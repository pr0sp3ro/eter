package ui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pr0sp3ro/eter/internal/config"
	"github.com/pr0sp3ro/eter/internal/store"
)

func TestRefilterPutsFavoritesFirstAndKeepsCursor(t *testing.T) {
	m := &Model{stations: []store.Station{
		{Name: "Jazz Cafe", URL: "a", Kind: store.Live, Tags: []string{"jazz"}},
		{Name: "Lofi", URL: "b", Kind: store.Live, Favorite: true, Tags: []string{"lofi", "chill"}},
		{Name: "House Mix", URL: "c", Kind: store.VOD},
	}}

	m.refilter("c")

	if got := m.visibleURLs(); got != "bac" || m.cursor != 2 {
		t.Fatalf("order %q, cursor %d", got, m.cursor)
	}

	m.filter = "CHILL"
	m.refilter("")

	if got := m.visibleURLs(); got != "b" {
		t.Fatalf("tag filter: %q", got)
	}

	m.filter = "live jazz"
	m.refilter("")

	if got := m.visibleURLs(); got != "a" {
		t.Fatalf("kind and tag filter: %q", got)
	}
}

func TestParseTags(t *testing.T) {
	tags := parseTags(" lofi, jazz,,lofi , ambient ")

	if len(tags) != 3 || tags[0] != "lofi" || tags[1] != "jazz" || tags[2] != "ambient" {
		t.Fatalf("got %q", tags)
	}
}

func (m *Model) visibleURLs() string {
	urls := ""
	for _, index := range m.visible {
		urls += m.stations[index].URL
	}

	return urls
}

func TestGroupedRunesAreSeparateKeys(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}

	m := &Model{cfg: cfg, stations: []store.Station{
		{Name: "A", URL: "a", Kind: store.VOD},
		{Name: "B", URL: "b", Kind: store.VOD},
		{Name: "C", URL: "c", Kind: store.VOD},
	}}
	m.refilter("")

	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jj")})

	if m.cursor != 2 {
		t.Fatalf("cursor %d after \"jj\", want 2", m.cursor)
	}
}
