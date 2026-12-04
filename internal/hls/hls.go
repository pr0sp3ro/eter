// Package hls reads the length of a live HLS media playlist.
package hls

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// maxPlaylist bounds the download. A one hour YouTube playlist is about 1 MB.
const maxPlaylist = 16 << 20

// Window returns the total duration in seconds of the segments listed in a
// media playlist, which for a live stream is its DVR window.
func Window(ctx context.Context, url string) (float64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("playlist request failed: %s", response.Status)
	}

	return parseWindow(io.LimitReader(response.Body, maxPlaylist))
}

func parseWindow(playlist io.Reader) (float64, error) {
	var total float64

	scanner := bufio.NewScanner(playlist)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		value, found := strings.CutPrefix(scanner.Text(), "#EXTINF:")
		if !found {
			continue
		}

		duration, _, _ := strings.Cut(value, ",")

		seconds, err := strconv.ParseFloat(strings.TrimSpace(duration), 64)
		if err != nil {
			return 0, fmt.Errorf("invalid segment duration %q", duration)
		}

		total += seconds
	}

	return total, scanner.Err()
}
