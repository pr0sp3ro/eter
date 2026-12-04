package ytdlp

import (
	"context"

	"github.com/pr0sp3ro/eter/internal/store"
)

// Candidate is a station built from a URL, before the user confirms it.
type Candidate struct {
	Station store.Station
	// LiveURL is the channel /live address, set only when it currently
	// points to the same stream as the added URL.
	LiveURL string
	// OtherStream is set when the channel /live address points to a
	// different stream, which happens on channels with several streams.
	OtherStream bool
	// LiveCheckFailed is set when the channel /live address could not be read.
	LiveCheckFailed bool
}

func NewCandidate(ctx context.Context, target string) (Candidate, error) {
	info, err := Resolve(ctx, target)
	if err != nil {
		return Candidate{}, err
	}

	station := store.Station{
		Name: info.Title,
		URL:  target,
		Kind: info.Kind(),
	}

	if info.WebpageURL != "" && !IsChannelLiveURL(target) {
		station.URL = info.WebpageURL
	}

	candidate := Candidate{Station: station}

	if station.Kind != store.Live {
		return candidate, nil
	}

	candidate.Station.Name = CleanTitle(info.Title)

	if IsChannelLiveURL(target) {
		return candidate, nil
	}

	liveURL := info.ChannelLiveURL()
	if liveURL == "" {
		return candidate, nil
	}

	// A channel can run several streams at once and /live shows only one
	// of them, so offer it only when it resolves to the same video.
	liveInfo, err := Resolve(ctx, liveURL)
	if err != nil {
		candidate.LiveCheckFailed = true
		return candidate, nil
	}

	if liveInfo.ID == info.ID {
		candidate.LiveURL = liveURL
	} else {
		candidate.OtherStream = true
	}

	return candidate, nil
}
