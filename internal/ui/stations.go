package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pr0sp3ro/eter/internal/config"
	"github.com/pr0sp3ro/eter/internal/store"
	"github.com/pr0sp3ro/eter/internal/ytdlp"
)

const (
	lookupTimeout    = 60 * time.Second
	checkTimeout     = 60 * time.Second
	checkConcurrency = 4
	searchResults    = 10
)

// refilter rebuilds the visible list, favorites first, and puts the cursor
// on the station with keepURL when it is visible.
func (m *Model) refilter(keepURL string) {
	terms := strings.Fields(strings.ToLower(m.filter))
	m.visible = m.visible[:0]

	for _, favorite := range []bool{true, false} {
		for i, station := range m.stations {
			if station.Favorite == favorite && matches(station, terms) {
				m.visible = append(m.visible, i)
			}
		}
	}

	m.cursor = min(m.cursor, max(len(m.visible)-1, 0))

	for position, index := range m.visible {
		if m.stations[index].URL == keepURL {
			m.cursor = position
		}
	}
}

// matches checks every filter term against the name, tags and kind.
func matches(station store.Station, terms []string) bool {
	text := strings.ToLower(station.Name + " " + strings.Join(station.Tags, " ") + " " + string(station.Kind))

	for _, term := range terms {
		if !strings.Contains(text, term) {
			return false
		}
	}

	return true
}

func (m *Model) move(delta int) {
	if len(m.visible) == 0 {
		return
	}

	m.cursor = min(max(m.cursor+delta, 0), len(m.visible)-1)
}

func (m *Model) selected() *store.Station {
	if len(m.visible) == 0 {
		return nil
	}

	return &m.stations[m.visible[m.cursor]]
}

func (m *Model) selectedURL() string {
	station := m.selected()
	if station == nil {
		return ""
	}

	return station.URL
}

func (m *Model) find(url string) *store.Station {
	if url == "" {
		return nil
	}

	for i := range m.stations {
		if m.stations[i].URL == url {
			return &m.stations[i]
		}
	}

	return nil
}

func (m *Model) saveStations() bool {
	err := store.SaveStations(m.paths.Stations, m.stations)
	if err != nil {
		m.setError("Save stations: " + err.Error())
		return false
	}

	return true
}

func (m *Model) startFilter() tea.Cmd {
	m.mode = modeFilter
	m.input.SetValue(m.filter)
	m.input.CursorEnd()

	return m.input.Focus()
}

func (m *Model) filterKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		m.mode = modeList
		m.input.Blur()

		return nil
	case "esc":
		m.mode = modeList
		m.input.Blur()
		m.filter = ""
		m.refilter(m.selectedURL())

		return nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)

	if m.input.Value() != m.filter {
		m.filter = m.input.Value()
		m.refilter(m.selectedURL())
	}

	return cmd
}

func (m *Model) startAdd() tea.Cmd {
	return m.ask("Add URL:", "", func(value string) tea.Cmd {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}

		return m.lookup(value)
	})
}

func (m *Model) startSearch() tea.Cmd {
	return m.ask("Search YouTube:", "", func(query string) tea.Cmd {
		query = strings.TrimSpace(query)
		if query == "" {
			return nil
		}

		m.op++
		op := m.op
		m.busy = "Searching " + query

		return tea.Batch(m.spinner.Tick, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
			defer cancel()

			results, err := ytdlp.Search(ctx, query, searchResults)

			return searchMsg{op: op, results: results, err: err}
		})
	})
}

func (m *Model) handleResults(results []ytdlp.Info, err error) tea.Cmd {
	if err != nil {
		m.setError("Search failed: " + err.Error())
		return nil
	}

	if len(results) == 0 {
		m.setInfo("No results")
		return nil
	}

	m.results = results
	m.resultCursor = 0
	m.mode = modeResults

	return nil
}

func (m *Model) resultsKey(key string) tea.Cmd {
	action := m.cfg.Keymap.Action(key)

	switch {
	case key == "esc" || action == config.Quit:
		m.mode = modeList
	case action == config.Up:
		m.resultCursor = max(m.resultCursor-1, 0)
	case action == config.Down:
		m.resultCursor = min(m.resultCursor+1, len(m.results)-1)
	case action == config.Top:
		m.resultCursor = 0
	case action == config.Bottom:
		m.resultCursor = len(m.results) - 1
	case key == "enter" || action == config.Play:
		m.mode = modeList
		result := m.results[m.resultCursor]

		target := result.URL
		if result.WebpageURL != "" {
			target = result.WebpageURL
		}

		return m.lookup(target)
	}

	return nil
}

// lookup reads a URL with yt-dlp and continues the add flow with the result.
func (m *Model) lookup(target string) tea.Cmd {
	m.op++
	op := m.op
	m.busy = "Reading " + target

	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()

		candidate, err := ytdlp.NewCandidate(ctx, target)

		return candidateMsg{op: op, candidate: candidate, err: err}
	})
}

func (m *Model) handleCandidate(candidate ytdlp.Candidate, err error) tea.Cmd {
	if err != nil {
		m.setError("Cannot add: " + err.Error())
		return nil
	}

	if candidate.LiveURL != "" {
		question := fmt.Sprintf("Live stream. Save the channel address %s, which survives stream restarts?", candidate.LiveURL)

		return m.confirm(question, true, func(yes bool) tea.Cmd {
			if yes {
				candidate.Station.URL = candidate.LiveURL
			}

			return m.askName(candidate.Station, "")
		})
	}

	note := ""

	switch {
	case candidate.OtherStream:
		note = ". Kept the stream URL: the channel /live plays another stream"
	case candidate.LiveCheckFailed:
		note = ". Kept the stream URL: could not check the channel /live address"
	}

	return m.askName(candidate.Station, note)
}

// askName asks for the station name and adds the station. note is appended
// to the confirmation.
func (m *Model) askName(station store.Station, note string) tea.Cmd {
	return m.ask("Name:", station.Name, func(name string) tea.Cmd {
		existing := m.find(station.URL)
		if existing != nil {
			m.setError(fmt.Sprintf("Already on the list as %q", existing.Name))
			m.refilter(station.URL)

			return nil
		}

		name = strings.TrimSpace(name)
		if name != "" {
			station.Name = name
		}

		if strings.TrimSpace(station.Name) == "" {
			station.Name = station.URL
		}

		m.stations = append(m.stations, station)
		m.filter = ""
		m.refilter(station.URL)

		if m.saveStations() {
			m.setInfo(fmt.Sprintf("Added %s (%s)%s", station.Name, station.Kind, note))
		}

		return nil
	})
}

func (m *Model) startRename() tea.Cmd {
	station := m.selected()
	if station == nil {
		return nil
	}

	url := station.URL

	return m.ask("Name:", station.Name, func(name string) tea.Cmd {
		name = strings.TrimSpace(name)
		target := m.find(url)

		if name == "" || target == nil {
			return nil
		}

		target.Name = name
		m.saveStations()

		return nil
	})
}

func (m *Model) startTags() tea.Cmd {
	station := m.selected()
	if station == nil {
		return nil
	}

	url := station.URL

	return m.ask("Tags, comma separated:", strings.Join(station.Tags, ", "), func(value string) tea.Cmd {
		target := m.find(url)
		if target == nil {
			return nil
		}

		target.Tags = parseTags(value)
		m.saveStations()
		m.refilter(url)

		return nil
	})
}

func parseTags(value string) []string {
	var tags []string

	for _, tag := range strings.Split(value, ",") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}

	return tags
}

func (m *Model) toggleFavorite() {
	station := m.selected()
	if station == nil {
		return
	}

	station.Favorite = !station.Favorite
	m.saveStations()
	m.refilter(station.URL)
}

func (m *Model) startDelete() tea.Cmd {
	station := m.selected()
	if station == nil {
		return nil
	}

	url := station.URL

	return m.confirm(fmt.Sprintf("Delete %q?", station.Name), false, func(yes bool) tea.Cmd {
		if !yes {
			return nil
		}

		m.stations = slices.DeleteFunc(m.stations, func(s store.Station) bool {
			return s.URL == url
		})
		m.saveStations()

		if _, checked := m.state.Health[url]; checked {
			delete(m.state.Health, url)
			m.saveState()
		}

		m.refilter("")

		return nil
	})
}

// startCheck runs yt-dlp --simulate for every station, a few at a time.
func (m *Model) startCheck() tea.Cmd {
	if m.checking > 0 {
		m.setError("A check is already running")
		return nil
	}

	if len(m.stations) == 0 {
		return nil
	}

	m.checking = len(m.stations)
	m.checked = 0
	m.unavailable = 0

	format := m.cfg.YtdlFormat
	slots := make(chan struct{}, checkConcurrency)
	cmds := []tea.Cmd{m.spinner.Tick}

	for _, station := range m.stations {
		url := station.URL

		cmds = append(cmds, func() tea.Msg {
			slots <- struct{}{}
			defer func() { <-slots }()

			ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
			defer cancel()

			return healthMsg{url: url, err: ytdlp.Check(ctx, url, format)}
		})
	}

	return tea.Batch(cmds...)
}

func (m *Model) handleHealth(url string, err error) {
	health := store.Health{OK: err == nil, Checked: time.Now()}

	if err != nil {
		health.Error = err.Error()
		m.unavailable++
	}

	if m.state.Health == nil {
		m.state.Health = map[string]store.Health{}
	}

	m.state.Health[url] = health
	m.checked++

	if m.checked < m.checking {
		return
	}

	m.checking = 0

	// Drop results of stations deleted while the check was running.
	for checkedURL := range m.state.Health {
		if m.find(checkedURL) == nil {
			delete(m.state.Health, checkedURL)
		}
	}

	if m.saveState() {
		m.setInfo(fmt.Sprintf("Checked %d stations, %d unavailable", m.checked, m.unavailable))
	}
}
