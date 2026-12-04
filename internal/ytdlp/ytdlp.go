// Package ytdlp runs yt-dlp to inspect, search and check stations.
package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"

	"github.com/pr0sp3ro/eter/internal/store"
)

type Info struct {
	Type        string  `json:"_type"`
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	WebpageURL  string  `json:"webpage_url"`
	LiveStatus  string  `json:"live_status"`
	Duration    float64 `json:"duration"`
	Channel     string  `json:"channel"`
	Uploader    string  `json:"uploader"`
	ChannelURL  string  `json:"channel_url"`
	UploaderURL string  `json:"uploader_url"`
	Entries     []Info  `json:"entries"`
}

// Resolve reads metadata of a video, live stream or playlist. Like mpv,
// it treats a video URL with a list parameter as the video only.
func Resolve(ctx context.Context, target string) (Info, error) {
	var info Info

	output, err := run(ctx, "-J", "--flat-playlist", "--no-playlist", "--", target)
	if err != nil {
		return info, err
	}

	err = json.Unmarshal(output, &info)
	if err != nil {
		return info, fmt.Errorf("unexpected yt-dlp output: %w", err)
	}

	return info, nil
}

func Search(ctx context.Context, query string, count int) ([]Info, error) {
	result, err := Resolve(ctx, fmt.Sprintf("ytsearch%d:%s", count, query))
	if err != nil {
		return nil, err
	}

	return result.Entries, nil
}

// Check verifies that a station can be played with the given format,
// without downloading anything.
func Check(ctx context.Context, target string, format string) error {
	_, err := run(ctx, "--simulate", "--flat-playlist", "--no-playlist", "--quiet", "-f", format, "--", target)

	return err
}

func run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "yt-dlp", append([]string{"--no-warnings"}, args...)...)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if err != nil {
		return nil, errors.New(errorMessage(stderr.String(), err))
	}

	return output, nil
}

// errorMessage returns the last "ERROR:" line of yt-dlp, which names the cause.
func errorMessage(stderr string, err error) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")

	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "ERROR: ") {
			return strings.TrimPrefix(line, "ERROR: ")
		}
	}

	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}

	return "yt-dlp: " + err.Error()
}

// Kind tells live streams from videos and playlists. A single item without
// duration and live status, such as an internet radio stream, counts as live.
func (info Info) Kind() store.Kind {
	if info.LiveStatus == "is_live" {
		return store.Live
	}

	if info.LiveStatus == "" && info.Type != "playlist" && info.Duration == 0 {
		return store.Live
	}

	return store.VOD
}

// ChannelName returns the channel or uploader, whichever yt-dlp reported.
func (info Info) ChannelName() string {
	if info.Channel != "" {
		return info.Channel
	}

	return info.Uploader
}

// ChannelLiveURL returns the /live address of the YouTube channel that
// published info, preferring the readable @handle form.
func (info Info) ChannelLiveURL() string {
	base := info.ChannelURL
	if strings.Contains(info.UploaderURL, "/@") {
		base = info.UploaderURL
	}

	parsed, err := url.Parse(base)
	if err != nil || !isYouTubeHost(parsed.Host) {
		return ""
	}

	return strings.TrimRight(base, "/") + "/live"
}

var channelLivePath = regexp.MustCompile(`^/(@[^/]+|channel/[^/]+|c/[^/]+|user/[^/]+)/live/?$`)

// IsChannelLiveURL reports whether target is a channel /live address, which
// always points to the channel's current main stream. youtube.com/live/<id>
// is a single stream and does not count.
func IsChannelLiveURL(target string) bool {
	parsed, err := url.Parse(target)
	if err != nil || !isYouTubeHost(parsed.Host) {
		return false
	}

	return channelLivePath.MatchString(parsed.Path)
}

func isYouTubeHost(host string) bool {
	switch strings.ToLower(host) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		return true
	}

	return false
}

var liveTitleTimestamp = regexp.MustCompile(` \d{4}-\d{2}-\d{2} \d{2}:\d{2}$`)

// CleanTitle drops the date and time yt-dlp appends to live stream titles.
func CleanTitle(title string) string {
	return liveTitleTimestamp.ReplaceAllString(title, "")
}
