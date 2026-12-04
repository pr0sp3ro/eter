package ytdlp

import (
	"testing"

	"github.com/pr0sp3ro/eter/internal/store"
)

func TestIsChannelLiveURL(t *testing.T) {
	cases := map[string]bool{
		"https://www.youtube.com/@LofiGirl/live":           true,
		"https://youtube.com/@LofiGirl/live/":              true,
		"https://www.youtube.com/channel/UCabc/live":       true,
		"https://www.youtube.com/live/4t4AQ15yj1M":         false,
		"https://www.youtube.com/watch?v=4t4AQ15yj1M":      false,
		"https://www.youtube.com/@LofiGirl":                false,
		"https://example.com/@station/live":                false,
		"https://www.youtube.com/@LofiGirl/live?si=abcdef": true,
	}

	for target, want := range cases {
		if got := IsChannelLiveURL(target); got != want {
			t.Errorf("IsChannelLiveURL(%q) = %v, want %v", target, got, want)
		}
	}
}

func TestChannelLiveURL(t *testing.T) {
	withHandle := Info{
		ChannelURL:  "https://www.youtube.com/channel/UCabc",
		UploaderURL: "https://www.youtube.com/@Example",
	}

	if got := withHandle.ChannelLiveURL(); got != "https://www.youtube.com/@Example/live" {
		t.Errorf("handle: got %q", got)
	}

	withoutHandle := Info{ChannelURL: "https://www.youtube.com/channel/UCabc"}
	if got := withoutHandle.ChannelLiveURL(); got != "https://www.youtube.com/channel/UCabc/live" {
		t.Errorf("channel id: got %q", got)
	}

	other := Info{ChannelURL: "https://example.com/channel/abc"}
	if got := other.ChannelLiveURL(); got != "" {
		t.Errorf("other site: got %q", got)
	}
}

func TestKind(t *testing.T) {
	cases := []struct {
		info Info
		want store.Kind
	}{
		{Info{LiveStatus: "is_live"}, store.Live},
		{Info{LiveStatus: "not_live", Duration: 3600}, store.VOD},
		{Info{LiveStatus: "was_live"}, store.VOD},
		{Info{Type: "playlist"}, store.VOD},
		{Info{}, store.Live},
	}

	for _, c := range cases {
		if got := c.info.Kind(); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.info, got, c.want)
		}
	}
}

func TestCleanTitle(t *testing.T) {
	got := CleanTitle("lofi radio - beats to relax 2026-12-04 12:49")
	if got != "lofi radio - beats to relax" {
		t.Errorf("got %q", got)
	}
}
