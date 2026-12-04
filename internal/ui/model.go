// Package ui is the Bubble Tea interface. It is a client of mpv: playback
// state lives in mpv, the model only mirrors it.
package ui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/pr0sp3ro/eter/internal/config"
	"github.com/pr0sp3ro/eter/internal/mpv"
	"github.com/pr0sp3ro/eter/internal/store"
	"github.com/pr0sp3ro/eter/internal/ytdlp"
)

// HistoryLimit is the number of history entries kept in memory and shown.
const HistoryLimit = 500

type mode int

const (
	modeList mode = iota
	modeFilter
	modePrompt
	modeConfirm
	modeResults
	modeHistory
	modeHelp
)

type Options struct {
	Config   config.Config
	Paths    config.Paths
	Client   *mpv.Client
	Stations []store.Station
	State    store.State
	History  []store.Entry
	Warning  string
}

type Model struct {
	cfg   config.Config
	paths config.Paths
	mpv   *mpv.Client

	stations []store.Station
	state    store.State
	history  []store.Entry

	visible []int
	cursor  int
	offset  int
	filter  string

	mode          mode
	input         textinput.Model
	prompt        string
	submit        func(string) tea.Cmd
	question      string
	answer        func(bool) tea.Cmd
	defaultAnswer bool
	results       []ytdlp.Info
	resultCursor  int
	historyCursor int
	busy          string
	op            int
	spinner       spinner.Model
	checking      int
	checked       int
	unavailable   int
	status        string
	statusErr     bool
	quitting      bool
	disconnected  bool
	player        player
	width, height int
}

type (
	eventMsg     mpv.Event
	closedMsg    struct{}
	tickMsg      time.Time
	candidateMsg struct {
		op        int
		candidate ytdlp.Candidate
		err       error
	}
	searchMsg struct {
		op      int
		results []ytdlp.Info
		err     error
	}
	healthMsg struct {
		url string
		err error
	}
)

// New mirrors the state of mpv and, when mpv is idle, restores the last
// station and volume.
func New(options Options) (*Model, error) {
	input := textinput.New()
	input.Prompt = ""

	m := &Model{
		cfg:      options.Config,
		paths:    options.Paths,
		mpv:      options.Client,
		stations: options.Stations,
		state:    options.State,
		history:  options.History,
		input:    input,
		spinner:  spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		width:    80,
		height:   24,
	}

	err := m.connect()
	if err != nil {
		return nil, err
	}

	if options.Warning != "" {
		m.setError(options.Warning)
	}

	m.refilter(m.player.station)

	if m.player.station == "" {
		m.refilter(m.state.LastStation)
	}

	return m, nil
}

func (m *Model) connect() error {
	settings := []struct {
		name  string
		value string
		key   string
	}{
		{"ytdl-format", m.cfg.YtdlFormat, "ytdl_format"},
		{"demuxer-max-back-bytes", m.cfg.BackBuffer, "back_buffer"},
	}

	for _, setting := range settings {
		err := m.mpv.Set(setting.name, setting.value)
		if err != nil {
			return fmt.Errorf("apply %s %q: %w", setting.key, setting.value, err)
		}
	}

	for _, property := range observedProperties {
		err := m.mpv.Observe(property)
		if err != nil {
			return fmt.Errorf("observe %s: %w", property, err)
		}
	}

	var idle bool

	err := m.mpv.Get("idle-active", &idle)
	if err != nil {
		return err
	}

	// Unset until eter plays something in this mpv instance.
	m.mpv.Get("user-data/eter/station", &m.player.station)
	m.mpv.Get("user-data/eter/kind", &m.player.kind)

	m.player.idle = idle
	m.player.loaded = !idle

	if !idle {
		return nil
	}

	if m.state.Volume != nil {
		err = m.mpv.Set("volume", *m.state.Volume)
		if err != nil {
			return err
		}
	}

	station := m.find(m.state.LastStation)
	if m.state.Playing && station != nil {
		m.play(*station)
	}

	return nil
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.waitEvent(), tick())
}

func (m *Model) waitEvent() tea.Cmd {
	return func() tea.Msg {
		event, ok := m.mpv.NextEvent()
		if !ok {
			return closedMsg{}
		}

		return eventMsg(event)
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(at time.Time) tea.Msg {
		return tickMsg(at)
	})
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(msg.Width-30, 10)

		return m, nil

	case tea.KeyMsg:
		return m, m.handleKey(msg)

	case eventMsg:
		return m, tea.Batch(m.handleEvent(mpv.Event(msg)), m.waitEvent())

	case edgeMsg:
		m.handleEdge(msg)

		return m, nil

	case closedMsg:
		if m.quitting {
			return m, nil
		}

		m.disconnected = true

		return m, tea.Quit

	case tickMsg:
		return m, tea.Batch(tick(), m.poll())

	case positionMsg:
		m.handlePosition(msg)

		return m, nil

	case candidateMsg:
		if msg.op != m.op {
			return m, nil
		}

		m.busy = ""

		return m, m.handleCandidate(msg.candidate, msg.err)

	case searchMsg:
		if msg.op != m.op {
			return m, nil
		}

		m.busy = ""

		return m, m.handleResults(msg.results, msg.err)

	case healthMsg:
		m.handleHealth(msg.url, msg.err)

		return m, nil

	case spinner.TickMsg:
		if m.busy == "" && m.checking == 0 {
			return m, nil
		}

		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)

		return m, cmd
	}

	return m, nil
}

// Disconnected reports whether the interface stopped because mpv went away.
func (m *Model) Disconnected() bool {
	return m.disconnected
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()

	if key == "ctrl+c" {
		return m.quit(false)
	}

	// Bubble Tea v1 reports runes read together, for example from key
	// repeat, as one message. Outside text inputs each rune is a key press.
	typing := m.mode == modePrompt || m.mode == modeFilter
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Paste && !typing {
		var cmds []tea.Cmd

		for _, r := range msg.Runes {
			cmds = append(cmds, m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}))
		}

		return tea.Batch(cmds...)
	}

	switch m.mode {
	case modeFilter:
		return m.filterKey(msg)
	case modePrompt:
		return m.promptKey(msg)
	case modeConfirm:
		return m.confirmKey(key)
	case modeResults:
		return m.resultsKey(key)
	case modeHistory:
		return m.historyKey(key)
	case modeHelp:
		m.mode = modeList

		return nil
	}

	return m.listKey(key)
}

func (m *Model) listKey(key string) tea.Cmd {
	if key == "esc" {
		return m.cancel()
	}

	m.status = ""
	action := m.cfg.Keymap.Action(key)

	// A finished lookup opens its own prompt, which would replace one
	// opened in the meantime.
	if m.busy != "" && opensPrompt[action] {
		m.setError("Wait for the current lookup to finish, esc cancels it")
		return nil
	}

	switch action {
	case config.Up:
		m.move(-1)
	case config.Down:
		m.move(1)
	case config.Top:
		m.move(-len(m.visible))
	case config.Bottom:
		m.move(len(m.visible))
	case config.Play:
		if station := m.selected(); station != nil {
			m.play(*station)
		}
	case config.Pause:
		m.togglePause()
	case config.Stop:
		m.stop()
	case config.VolumeUp:
		m.run("add", "volume", m.cfg.VolumeStep)
	case config.VolumeDown:
		m.run("add", "volume", -m.cfg.VolumeStep)
	case config.Mute:
		m.run("cycle", "mute")
	case config.SeekBack:
		m.seek(-1)
	case config.SeekForward:
		m.seek(1)
	case config.JumpLive:
		m.jumpLive()
	case config.Prev:
		m.vodCommand("playlist-prev")
	case config.Next:
		m.vodCommand("playlist-next")
	case config.Repeat:
		m.toggleRepeat()
	case config.Loop:
		m.toggleLoop()
	case config.Shuffle:
		m.toggleShuffle()
	case config.Filter:
		return m.startFilter()
	case config.Add:
		return m.startAdd()
	case config.Search:
		return m.startSearch()
	case config.Rename:
		return m.startRename()
	case config.Tags:
		return m.startTags()
	case config.Favorite:
		m.toggleFavorite()
	case config.Delete:
		return m.startDelete()
	case config.Check:
		return m.startCheck()
	case config.History:
		m.mode = modeHistory
		m.historyCursor = 0
	case config.Help:
		m.mode = modeHelp
	case config.Quit:
		return m.quit(false)
	case config.QuitStop:
		return m.quit(true)
	}

	return nil
}

var opensPrompt = map[config.Action]bool{
	config.Filter: true,
	config.Add:    true,
	config.Search: true,
	config.Rename: true,
	config.Tags:   true,
	config.Delete: true,
}

// cancel aborts a running lookup, or clears the filter.
func (m *Model) cancel() tea.Cmd {
	if m.busy != "" {
		m.op++
		m.busy = ""
		m.setInfo("Cancelled")

		return nil
	}

	if m.filter != "" {
		m.filter = ""
		m.refilter(m.selectedURL())
	}

	return nil
}

func (m *Model) quit(stopMpv bool) tea.Cmd {
	m.quitting = true

	if stopMpv {
		m.mpv.Command("quit")
	}

	// Without the interface nothing would resume a live station that is
	// still waiting for its live edge.
	if !stopMpv && m.player.edgePending {
		m.mpv.Set("pause", false)
	}

	return tea.Quit
}

// ask opens a one-line text prompt. submit runs with the entered text.
func (m *Model) ask(prompt string, value string, submit func(string) tea.Cmd) tea.Cmd {
	m.mode = modePrompt
	m.prompt = prompt
	m.submit = submit
	m.input.SetValue(value)
	m.input.CursorEnd()

	return m.input.Focus()
}

func (m *Model) promptKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.input.Blur()

		return nil
	case "enter":
		m.mode = modeList
		m.input.Blur()

		return m.submit(m.input.Value())
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)

	return cmd
}

// confirm asks a yes or no question. Esc cancels without an answer.
func (m *Model) confirm(question string, defaultAnswer bool, answer func(bool) tea.Cmd) tea.Cmd {
	m.mode = modeConfirm
	m.question = question
	m.defaultAnswer = defaultAnswer
	m.answer = answer

	return nil
}

func (m *Model) confirmKey(key string) tea.Cmd {
	switch key {
	case "y", "Y":
		m.mode = modeList

		return m.answer(true)
	case "n", "N":
		m.mode = modeList

		return m.answer(false)
	case "enter":
		m.mode = modeList

		return m.answer(m.defaultAnswer)
	case "esc":
		m.mode = modeList
		m.setInfo("Cancelled")
	}

	return nil
}

func (m *Model) historyKey(key string) tea.Cmd {
	action := m.cfg.Keymap.Action(key)

	switch {
	case key == "esc" || action == config.History || action == config.Quit:
		m.mode = modeList
	case action == config.Up:
		m.historyCursor = max(m.historyCursor-1, 0)
	case action == config.Down:
		m.historyCursor = min(m.historyCursor+1, max(len(m.history)-1, 0))
	case action == config.Top:
		m.historyCursor = 0
	case action == config.Bottom:
		m.historyCursor = max(len(m.history)-1, 0)
	}

	return nil
}

func (m *Model) setError(text string) {
	m.status = text
	m.statusErr = true
}

func (m *Model) setInfo(text string) {
	m.status = text
	m.statusErr = false
}
