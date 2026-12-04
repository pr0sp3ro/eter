package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/pr0sp3ro/eter/internal/config"
	"github.com/pr0sp3ro/eter/internal/store"
	"github.com/pr0sp3ro/eter/internal/ytdlp"
)

var (
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	liveStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	favoriteStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	selectedStyle = lipgloss.NewStyle().Reverse(true)
)

// footerLines is the height of everything below the list.
const footerLines = 6

func (m *Model) View() string {
	var body string

	switch m.mode {
	case modeResults:
		body = m.resultsView()
	case modeHistory:
		body = m.historyView()
	case modeHelp:
		body = m.helpView()
	default:
		body = m.listView()
	}

	lines := []string{
		m.header(),
		body,
		dimStyle.Render(strings.Repeat("─", m.width)),
		m.nowPlaying(),
		m.statusLine(),
		dimStyle.Render(m.fit(m.hints())),
	}

	return strings.Join(lines, "\n")
}

func (m *Model) header() string {
	title := accentStyle.Render("eter")
	count := dimStyle.Render("  " + plural(len(m.stations), "station"))

	if m.filter != "" {
		count = dimStyle.Render(fmt.Sprintf("  %d of %s  /%s", len(m.visible), plural(len(m.stations), "station"), m.filter))
	}

	return m.fit(title + count)
}

// bodyHeight is the number of rows between the header and the footer.
func (m *Model) bodyHeight() int {
	return max(m.height-footerLines-1, 1)
}

func (m *Model) listView() string {
	height := m.bodyHeight()

	if len(m.stations) == 0 {
		return m.pad([]string{dimStyle.Render("No stations yet. Press a to add a URL or s to search YouTube.")}, height)
	}

	if len(m.visible) == 0 {
		return m.pad([]string{dimStyle.Render("No station matches the filter. Esc clears it.")}, height)
	}

	m.offset = scrollOffset(m.offset, m.cursor, height, len(m.visible))
	nameWidth := max(m.width/2, 20)

	var rows []string

	for position := m.offset; position < min(m.offset+height, len(m.visible)); position++ {
		station := m.stations[m.visible[position]]
		rows = append(rows, m.stationRow(station, nameWidth, position == m.cursor))
	}

	return m.pad(rows, height)
}

func (m *Model) stationRow(station store.Station, nameWidth int, selected bool) string {
	marker := "  "
	if station.URL == m.player.station && !m.player.idle {
		marker = "▶ "
	}

	favorite := " "
	if station.Favorite {
		favorite = favoriteStyle.Render("★")
	}

	health := " "
	if checked, ok := m.state.Health[station.URL]; ok && !checked.OK {
		health = errorStyle.Render("✗")
	}

	name := padRight(ansi.Truncate(station.Name, nameWidth, "…"), nameWidth)
	if selected {
		name = selectedStyle.Render(name)
	}

	kind := padRight(string(station.Kind), 5)
	if station.Kind == store.Live {
		kind = liveStyle.Render(kind)
	}

	tags := dimStyle.Render(strings.Join(station.Tags, ", "))

	return m.fit(marker + favorite + health + " " + name + " " + kind + tags)
}

func (m *Model) resultsView() string {
	height := m.bodyHeight()
	rows := []string{accentStyle.Render("Search results") + dimStyle.Render("  enter adds, esc goes back")}
	offset := scrollOffset(0, m.resultCursor, height-1, len(m.results))
	titleWidth := max(m.width/2, 20)

	for i := offset; i < min(offset+height-1, len(m.results)); i++ {
		result := m.results[i]

		length := padRight(formatDuration(result.Duration), 9)
		if result.LiveStatus == "is_live" {
			length = liveStyle.Render(padRight("live", 9))
		}

		title := padRight(ansi.Truncate(result.Title, titleWidth, "…"), titleWidth)
		if i == m.resultCursor {
			title = selectedStyle.Render(title)
		}

		rows = append(rows, m.fit("  "+length+title+" "+dimStyle.Render(result.ChannelName())))
	}

	return m.pad(rows, height)
}

func (m *Model) historyView() string {
	height := m.bodyHeight()
	rows := []string{accentStyle.Render("History") + dimStyle.Render("  newest first, esc goes back")}

	if len(m.history) == 0 {
		rows = append(rows, dimStyle.Render("Nothing played yet."))
		return m.pad(rows, height)
	}

	offset := scrollOffset(0, m.historyCursor, height-1, len(m.history))

	for i := offset; i < min(offset+height-1, len(m.history)); i++ {
		entry := m.history[len(m.history)-1-i]
		line := entry.Time.Local().Format("01-02 15:04") + "  " + entry.Station + dimStyle.Render("  "+entry.Title)

		if i == m.historyCursor {
			line = selectedStyle.Render(ansi.Strip(line))
		}

		rows = append(rows, m.fit("  "+line))
	}

	return m.pad(rows, height)
}

func (m *Model) helpView() string {
	rows := []string{accentStyle.Render("Keys") + dimStyle.Render("  any key closes, esc cancels prompts and clears the filter")}

	for _, info := range config.Actions {
		keys := m.cfg.Keymap.Keys(info.Action)
		if len(keys) == 0 {
			continue
		}

		rows = append(rows, "  "+padRight(strings.Join(keys, " "), 14)+info.Description)
	}

	return m.pad(columns(rows, m.bodyHeight(), m.width), m.bodyHeight())
}

// columns splits help rows into side by side columns when they do not fit.
func columns(rows []string, height int, width int) []string {
	if len(rows) <= height || height < 2 {
		return rows
	}

	header := rows[0]
	items := rows[1:]
	perColumn := height - 1
	columnWidth := 40

	var lines []string

	for row := 0; row < perColumn; row++ {
		line := ""

		for start := row; start < len(items); start += perColumn {
			line += padRight(items[start], columnWidth)
		}

		lines = append(lines, ansi.Truncate(line, width, ""))
	}

	return append([]string{header}, lines...)
}

func (m *Model) nowPlaying() string {
	if m.player.idle {
		return m.fit("■ "+dimStyle.Render("Stopped")) + "\n\n"
	}

	icon := "▶"

	switch {
	case m.player.buffering:
		icon = "…"
	case m.player.paused:
		icon = "⏸"
	}

	name := m.player.station
	live := m.currentIsLive()

	if station := m.find(m.player.station); station != nil {
		name = station.Name
	}

	volume := fmt.Sprintf("vol %d%%", int(math.Round(m.player.volume)))
	if m.player.mute {
		volume = "muted"
	}

	left := icon + " " + accentStyle.Render(name) + "  " + m.position(live)
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(volume), 1)
	first := m.fit(left + strings.Repeat(" ", gap) + volume)

	title := m.player.title
	if live {
		title = ytdlp.CleanTitle(title)
	}

	second := m.fit("  " + title)

	if live {
		return first + "\n" + second + "\n"
	}

	modes := fmt.Sprintf("  repeat %s · loop %s · shuffle %s", onOffLabel(m.player.loopList), onOffLabel(m.player.loopFile), onOffLabel(m.player.shuffle))
	if m.player.count > 1 {
		modes += fmt.Sprintf(" · track %d/%d", m.player.index, m.player.count)
	}

	return first + "\n" + second + "\n" + m.fit(dimStyle.Render(modes))
}

// position shows the time for vod and the distance to the live edge for live.
func (m *Model) position(live bool) string {
	if !live {
		if m.player.duration > 0 {
			return dimStyle.Render(formatDuration(m.player.pos) + " / " + formatDuration(m.player.duration))
		}

		return dimStyle.Render(formatDuration(m.player.pos))
	}

	if m.player.syncing {
		return liveStyle.Render("LIVE") + dimStyle.Render(" syncing")
	}

	behind := m.player.cache.CacheEnd - m.player.pos
	if m.player.cache.CacheEnd <= 0 || behind < liveThreshold {
		return liveStyle.Render("LIVE")
	}

	return dimStyle.Render("-" + formatDuration(behind) + " behind live")
}

func (m *Model) statusLine() string {
	switch m.mode {
	case modePrompt:
		return m.fit(accentStyle.Render(m.prompt) + " " + m.input.View())
	case modeFilter:
		return m.fit(accentStyle.Render("/") + m.input.View())
	case modeConfirm:
		choice := "[y/N]"
		if m.defaultAnswer {
			choice = "[Y/n]"
		}

		question := ansi.Truncate(m.question, m.width-len(choice)-1, "…")

		return accentStyle.Render(question) + " " + choice
	}

	if m.busy != "" && !m.statusErr {
		return m.fit(m.spinner.View() + " " + m.busy + dimStyle.Render("  esc cancels"))
	}

	if m.checking > 0 {
		return m.fit(m.spinner.View() + fmt.Sprintf(" Checking stations %d/%d", m.checked, m.checking))
	}

	if m.status != "" {
		if m.statusErr {
			return m.fit(errorStyle.Render(m.status))
		}

		return m.fit(m.status)
	}

	station := m.selected()
	if m.mode == modeList && station != nil {
		if checked, ok := m.state.Health[station.URL]; ok && !checked.OK {
			return m.fit(errorStyle.Render("Unavailable: " + checked.Error))
		}

		return m.fit(dimStyle.Render(station.URL))
	}

	return ""
}

func (m *Model) hints() string {
	hints := []struct {
		action config.Action
		label  string
	}{
		{config.Play, "play"},
		{config.Pause, "pause"},
		{config.JumpLive, "live"},
		{config.Filter, "filter"},
		{config.Add, "add"},
		{config.Search, "search"},
		{config.Help, "help"},
		{config.Quit, "quit"},
	}

	var parts []string

	for _, hint := range hints {
		keys := m.cfg.Keymap.Keys(hint.action)
		if len(keys) > 0 {
			parts = append(parts, keys[0]+" "+hint.label)
		}
	}

	return strings.Join(parts, " · ")
}

func (m *Model) fit(line string) string {
	return ansi.Truncate(line, m.width, "")
}

func (m *Model) pad(rows []string, height int) string {
	for len(rows) < height {
		rows = append(rows, "")
	}

	return strings.Join(rows[:height], "\n")
}

// scrollOffset keeps the cursor inside a window of the given height.
func scrollOffset(offset int, cursor int, height int, total int) int {
	if height <= 0 {
		return cursor
	}

	if cursor < offset {
		offset = cursor
	}

	if cursor >= offset+height {
		offset = cursor - height + 1
	}

	return min(offset, max(total-height, 0))
}

func padRight(text string, width int) string {
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

func formatDuration(seconds float64) string {
	if seconds <= 0 {
		return "0:00"
	}

	total := int(seconds)
	hours := total / 3600
	minutes := total % 3600 / 60
	secs := total % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}

	return fmt.Sprintf("%d:%02d", minutes, secs)
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", count, noun)
}

func onOffLabel(on bool) string {
	if on {
		return "on"
	}

	return "off"
}
