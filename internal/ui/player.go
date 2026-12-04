package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pr0sp3ro/eter/internal/hls"
	"github.com/pr0sp3ro/eter/internal/mpv"
	"github.com/pr0sp3ro/eter/internal/store"
	"github.com/pr0sp3ro/eter/internal/ytdlp"
)

const (
	// liveMargin keeps playback a few 5 second segments behind the live
	// edge. At the very edge the cache runs dry before every segment and
	// playback stutters.
	liveMargin = 15.0
	// liveThreshold is how far behind the live edge still counts as live.
	liveThreshold = 30.0
	// The download has reached the live edge when the cache grows at about
	// real time. Slower growth means a network stall, not the edge.
	syncRateMin = 0.5
	syncRateMax = 1.5
	syncWindow  = 5 * time.Second
	syncTimeout = 5 * time.Minute
	edgeTimeout = 15 * time.Second
)

const loadingPrefix = "Loading "

var observedProperties = []string{
	"media-title",
	"pause",
	"volume",
	"mute",
	"idle-active",
	"loop-file",
	"loop-playlist",
	"playlist-pos-1",
	"playlist-count",
	"duration",
	"paused-for-cache",
	"user-data/eter/station",
	"user-data/eter/kind",
}

type player struct {
	station   string
	kind      store.Kind
	title     string
	idle      bool
	paused    bool
	buffering bool
	mute      bool
	volume    float64
	loopFile  bool
	loopList  bool
	shuffle   bool
	index     int
	count     int
	duration  float64
	pos       float64
	cache     mpv.CacheState
	// loaded is true between file-loaded and the end of the file, while
	// media-title holds the real title.
	loaded bool

	// mpv starts HLS live streams, such as YouTube, at the beginning of the
	// DVR window, up to an hour back. A live station is loaded paused, eter
	// reads the window length from the HLS playlist, seeks to its end and
	// resumes. edgeOp tells the lookup of the current load from older ones.
	edgePending bool
	edgeOp      int

	// When the window cannot be read, syncing waits for the download, which
	// runs faster than real time, to reach the live edge and jumps once.
	syncing   bool
	syncSince time.Time
	sampleAt  time.Time
	sampleEnd float64
}

type edgeMsg struct {
	op     int
	window float64
	err    error
}

type positionMsg struct {
	pos   float64
	cache mpv.CacheState
}

func (m *Model) handleEvent(event mpv.Event) tea.Cmd {
	switch event.Event {
	case "property-change":
		m.handleProperty(event.Name, event.Data)
	case "start-file":
		m.player.loaded = false
		m.player.syncing = false
		m.player.cache = mpv.CacheState{}
	case "file-loaded":
		return m.fileLoaded()
	case "end-file":
		m.player.loaded = false

		if event.Reason == "error" {
			m.setError("Playback failed: " + event.FileError)
		}
	}

	return nil
}

func (m *Model) handleProperty(name string, data json.RawMessage) {
	switch name {
	case "media-title":
		m.player.title = decode[string](data)

		if m.player.loaded {
			m.record(m.player.title)
		}
	case "pause":
		m.player.paused = decode[bool](data)
	case "volume":
		m.player.volume = decode[float64](data)

		if len(data) > 0 {
			volume := m.player.volume
			m.state.Volume = &volume
			m.saveState()
		}
	case "mute":
		m.player.mute = decode[bool](data)
	case "idle-active":
		m.player.idle = decode[bool](data)
	case "loop-file":
		m.player.loopFile = loopEnabled(data)
	case "loop-playlist":
		m.player.loopList = loopEnabled(data)
	case "playlist-pos-1":
		m.player.index = decode[int](data)
	case "playlist-count":
		m.player.count = decode[int](data)
	case "duration":
		m.player.duration = decode[float64](data)
	case "paused-for-cache":
		m.player.buffering = decode[bool](data)
	case "user-data/eter/station":
		m.player.station = decode[string](data)
	case "user-data/eter/kind":
		m.player.kind = store.Kind(decode[string](data))
	}
}

func (m *Model) fileLoaded() tea.Cmd {
	m.player.loaded = true

	if strings.HasPrefix(m.status, loadingPrefix) {
		m.status = ""
	}

	var title string

	err := m.mpv.Get("media-title", &title)
	if err == nil {
		m.player.title = title
		m.record(title)
	}

	if !m.currentIsLive() {
		return nil
	}

	m.startSync()

	if !m.player.edgePending {
		return nil
	}

	client := m.mpv
	op := m.player.edgeOp
	station := m.player.station

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), edgeTimeout)
		defer cancel()

		window, err := liveWindow(ctx, client, station)

		return edgeMsg{op: op, window: window, err: err}
	}
}

func (m *Model) startSync() {
	m.player.syncing = true
	m.player.syncSince = time.Now()
	m.player.sampleAt = time.Time{}
}

// liveWindow reads the DVR window of the loaded stream from its HLS
// playlist. The playlist address comes from the yt-dlp result that mpv's
// ytdl_hook keeps, checked against the station so a result left over from
// another station is never used.
func liveWindow(ctx context.Context, client *mpv.Client, station string) (float64, error) {
	var result struct {
		Stdout string `json:"stdout"`
	}

	err := client.Get("user-data/mpv/ytdl/json-subprocess-result", &result)
	if err != nil {
		return 0, err
	}

	var info struct {
		URL         string `json:"url"`
		Protocol    string `json:"protocol"`
		OriginalURL string `json:"original_url"`
	}

	err = json.Unmarshal([]byte(result.Stdout), &info)
	if err != nil {
		return 0, err
	}

	if info.OriginalURL != station || info.URL == "" || !strings.HasPrefix(info.Protocol, "m3u8") {
		return 0, errors.New("no HLS playlist for this station")
	}

	return hls.Window(ctx, info.URL)
}

// handleEdge seeks a freshly loaded live station to the end of its DVR
// window and resumes it. Without a window the catch-up sync takes over.
func (m *Model) handleEdge(msg edgeMsg) {
	if msg.op != m.player.edgeOp || !m.player.edgePending {
		return
	}

	m.player.edgePending = false

	defer m.run("set_property", "pause", false)

	if msg.err != nil || msg.window <= 2*liveMargin {
		m.startSync()
		return
	}

	pos, cache, ok := m.liveState()
	if !ok {
		m.startSync()
		return
	}

	// The cache starts at the first segment of the playlist mpv loaded.
	start := pos
	for _, r := range cache.Ranges {
		start = min(start, r.Start)
	}

	target := start + msg.window - liveMargin
	if target > pos {
		m.run("seek", target, "absolute")
	}

	m.player.syncing = false
}

// decode returns the zero value when the property is unavailable.
func decode[T any](data json.RawMessage) T {
	var value T
	json.Unmarshal(data, &value)

	return value
}

// loopEnabled reads loop-file and loop-playlist, which are false, "inf" or
// a number of repeats.
func loopEnabled(data json.RawMessage) bool {
	var flag bool
	if json.Unmarshal(data, &flag) == nil {
		return flag
	}

	return decode[string](data) != "no" && len(data) > 0
}

// poll reads the playback position, which changes too often to observe.
func (m *Model) poll() tea.Cmd {
	if m.player.idle {
		return nil
	}

	return func() tea.Msg {
		var msg positionMsg

		m.mpv.Get("time-pos", &msg.pos)
		m.mpv.Get("demuxer-cache-state", &msg.cache)

		return msg
	}
}

func (m *Model) handlePosition(msg positionMsg) {
	m.player.pos = msg.pos
	m.player.cache = msg.cache

	if !m.player.syncing || m.player.edgePending {
		return
	}

	now := time.Now()
	end := msg.cache.CacheEnd

	// A finite file without duration ends the sync without a jump.
	if now.Sub(m.player.syncSince) > syncTimeout || msg.cache.EOF {
		m.player.syncing = false
		return
	}

	// Streams without cache information cannot be synced.
	if end <= 0 {
		m.player.syncing = now.Sub(m.player.syncSince) < 2*syncWindow
		return
	}

	if m.player.sampleAt.IsZero() {
		m.player.sampleAt = now
		m.player.sampleEnd = end

		return
	}

	elapsed := now.Sub(m.player.sampleAt)
	if elapsed < syncWindow {
		return
	}

	rate := (end - m.player.sampleEnd) / elapsed.Seconds()
	m.player.sampleAt = now
	m.player.sampleEnd = end

	if rate < syncRateMin || rate > syncRateMax {
		return
	}

	m.player.syncing = false

	if end-msg.pos > liveThreshold {
		m.jumpLive()
	}
}

func (m *Model) play(station store.Station) {
	live := station.Kind == store.Live

	m.player.shuffle = false
	m.player.syncing = false
	m.player.edgePending = live
	m.player.edgeOp++
	m.player.station = station.URL
	m.player.kind = station.Kind

	// A live station stays paused until it is at the live edge, so the
	// start of the DVR window is never heard.
	err := m.do(
		[]any{"set_property", "user-data/eter/station", station.URL},
		[]any{"set_property", "user-data/eter/kind", string(station.Kind)},
		[]any{"set_property", "loop-file", "no"},
		[]any{"set_property", "loop-playlist", "no"},
		[]any{"loadfile", station.URL, "replace"},
		[]any{"set_property", "pause", live},
	)
	if err != nil {
		m.setError(err.Error())
		return
	}

	m.setInfo(loadingPrefix + station.Name)
	m.state.LastStation = station.URL
	m.state.Playing = true
	m.saveState()
}

func (m *Model) stop() {
	m.player.edgePending = false
	m.run("stop")
	m.state.Playing = false
	m.saveState()
}

func (m *Model) togglePause() {
	if m.player.idle {
		m.setInfo("Nothing is playing")
		return
	}

	m.run("cycle", "pause")
}

func (m *Model) seek(direction float64) {
	if m.player.idle {
		return
	}

	step := float64(m.cfg.SeekStep) * direction

	if !m.currentIsLive() {
		m.run("seek", step, "relative")
		return
	}

	pos, cache, ok := m.liveState()
	if !ok {
		return
	}

	// Seeking outside the cached range of a live stream stalls playback,
	// so the target stays within the range around the current position.
	window, found := cache.Window(pos)
	if !found {
		m.setError("Nothing cached to seek in")
		return
	}

	target := max(min(pos+step, window.End-liveMargin), window.Start)

	if step > 0 && target <= pos+1 {
		m.setInfo("Already at the live edge")
		return
	}

	m.player.syncing = false
	m.run("seek", target, "absolute")
}

func (m *Model) jumpLive() {
	if m.player.idle {
		return
	}

	if !m.currentIsLive() {
		m.setError("Not a live station")
		return
	}

	pos, cache, ok := m.liveState()
	if !ok {
		return
	}

	edge := cache.CacheEnd
	for _, r := range cache.Ranges {
		edge = max(edge, r.End)
	}

	if edge-pos < liveThreshold {
		m.setInfo("Already live")
		return
	}

	m.run("seek", edge-liveMargin, "absolute")
}

func (m *Model) liveState() (float64, mpv.CacheState, bool) {
	var pos float64
	var cache mpv.CacheState

	err := m.mpv.Get("time-pos", &pos)
	if err == nil {
		err = m.mpv.Get("demuxer-cache-state", &cache)
	}

	if err != nil {
		m.setError("Stream is not ready yet")
		return 0, cache, false
	}

	return pos, cache, true
}

func (m *Model) toggleRepeat() {
	if m.requireVOD() {
		m.run("set_property", "loop-playlist", onOff(!m.player.loopList))
	}
}

func (m *Model) toggleLoop() {
	if m.requireVOD() {
		m.run("set_property", "loop-file", onOff(!m.player.loopFile))
	}
}

func (m *Model) toggleShuffle() {
	if !m.requireVOD() {
		return
	}

	if m.player.count < 2 {
		m.setInfo("Shuffle needs a playlist")
		return
	}

	command := "playlist-shuffle"
	if m.player.shuffle {
		command = "playlist-unshuffle"
	}

	if m.run(command) {
		m.player.shuffle = !m.player.shuffle
	}
}

func (m *Model) vodCommand(command string) {
	if !m.requireVOD() {
		return
	}

	if m.player.count < 2 {
		m.setInfo("Not a playlist")
		return
	}

	m.run(command)
}

// requireVOD allows loop, repeat, shuffle and track changes only for vod
// stations: a live stream has no end and no tracks.
func (m *Model) requireVOD() bool {
	if m.player.idle {
		m.setInfo("Nothing is playing")
		return false
	}

	if m.currentIsLive() {
		m.setError("Not available for live stations")
		return false
	}

	return true
}

// currentIsLive uses the kind stored in mpv at play time, so it stays
// correct when the playing station is deleted from the list.
func (m *Model) currentIsLive() bool {
	return m.player.kind == store.Live
}

func onOff(on bool) string {
	if on {
		return "inf"
	}

	return "no"
}

// run sends one command and shows its error.
func (m *Model) run(args ...any) bool {
	err := m.do(args)
	if err != nil {
		m.setError(err.Error())
		return false
	}

	return true
}

func (m *Model) do(commands ...[]any) error {
	for _, command := range commands {
		_, err := m.mpv.Command(command...)
		if err != nil {
			return fmt.Errorf("%v: %w", command[0], err)
		}
	}

	return nil
}

// record appends a history entry unless it repeats the previous one.
func (m *Model) record(title string) {
	if m.player.station == "" || title == "" {
		return
	}

	name := m.player.station

	station := m.find(m.player.station)
	if station != nil {
		name = station.Name

		if station.Kind == store.Live {
			title = ytdlp.CleanTitle(title)
		}
	}

	last := len(m.history) - 1
	if last >= 0 && m.history[last].Station == name && m.history[last].Title == title {
		return
	}

	entry := store.Entry{
		Time:    time.Now(),
		Station: name,
		Title:   title,
	}

	m.history = append(m.history, entry)

	if len(m.history) > HistoryLimit {
		m.history = m.history[len(m.history)-HistoryLimit:]
	}

	err := store.AppendHistory(m.paths.History, entry)
	if err != nil {
		m.setError("Save history: " + err.Error())
	}
}

func (m *Model) saveState() bool {
	err := store.SaveState(m.paths.State, m.state)
	if err != nil {
		m.setError("Save state: " + err.Error())
		return false
	}

	return true
}
