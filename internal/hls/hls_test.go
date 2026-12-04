package hls

import (
	"strings"
	"testing"
)

func TestParseWindowSumsSegments(t *testing.T) {
	playlist := `#EXTM3U
#EXT-X-TARGETDURATION:5
#EXT-X-MEDIA-SEQUENCE:530440
#EXTINF:5.0,
https://example.com/seg/1
#EXT-X-CUEPOINT:DURATION=60.0
#EXTINF:5.0,
https://example.com/seg/2
#EXTINF:4.5,
https://example.com/seg/3
`

	window, err := parseWindow(strings.NewReader(playlist))
	if err != nil || window != 14.5 {
		t.Fatalf("got %v, %v", window, err)
	}
}

func TestParseWindowOfMasterPlaylistIsZero(t *testing.T) {
	playlist := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nhttps://example.com/media.m3u8\n"

	window, err := parseWindow(strings.NewReader(playlist))
	if err != nil || window != 0 {
		t.Fatalf("got %v, %v", window, err)
	}
}
