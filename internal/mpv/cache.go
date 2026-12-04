package mpv

import "sort"

// CacheState is the part of the demuxer-cache-state property used for
// seeking in live streams.
type CacheState struct {
	CacheEnd float64 `json:"cache-end"`
	Ranges   []Range `json:"seekable-ranges"`
	// EOF is true when the cache reaches the end of a finite file.
	EOF bool `json:"eof-cached"`
}

type Range struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Window returns the cached span around pos. mpv reports adjacent ranges
// separately after seeks, so ranges that touch are merged first.
func (state CacheState) Window(pos float64) (Range, bool) {
	ranges := append([]Range(nil), state.Ranges...)
	sort.Slice(ranges, func(i, j int) bool {
		return ranges[i].Start < ranges[j].Start
	})

	const gap = 0.5

	var merged []Range

	for _, r := range ranges {
		last := len(merged) - 1
		if last >= 0 && r.Start <= merged[last].End+gap {
			merged[last].End = max(merged[last].End, r.End)
			continue
		}

		merged = append(merged, r)
	}

	for _, r := range merged {
		if pos >= r.Start-gap && pos <= r.End+gap {
			return r, true
		}
	}

	return Range{}, false
}
