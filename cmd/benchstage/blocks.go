// Command benchstage — blocks.go holds the payload/result value types and the
// deterministic segment-window merge. main.go keeps only the run loop so the
// command stays under the thin-command budget.
package main

import (
	"sort"

	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

type payload struct {
	URL      string `json:"url"`
	Segments []struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"segments"`
}

type block struct {
	Start int
	End   int
}

type blockResult struct {
	Section string  `json:"section"`
	Start   int     `json:"start_sec"`
	End     int     `json:"end_sec"`
	Seconds int     `json:"source_seconds"`
	Bytes   int64   `json:"bytes"`
	Elapsed float64 `json:"elapsed_sec"`
	Err     string  `json:"error,omitempty"`
}

type runResult struct {
	Video      string        `json:"video"`
	Tolerance  int           `json:"tolerance_sec"`
	Blocks     int           `json:"blocks"`
	OK         int           `json:"ok"`
	Failed     int           `json:"failed"`
	Wall       float64       `json:"wall_sec"`
	SumBlock   float64       `json:"sum_block_sec"`
	Bytes      int64         `json:"bytes"`
	SourceSecs int           `json:"source_seconds"`
	Items      []blockResult `json:"items"`
}

func mergeBlocks(p payload, tolerance int) []block {
	type window struct{ start, end int }
	windows := make([]window, 0, len(p.Segments))
	for _, seg := range p.Segments {
		start, err := textutil.ParseTimestamp(seg.Start)
		if err != nil {
			continue
		}
		end, err := textutil.ParseTimestamp(seg.End)
		if err != nil || end <= start || start < 0 {
			continue
		}
		windows = append(windows, window{start: start, end: end})
	}
	sort.SliceStable(windows, func(i, j int) bool {
		if windows[i].start != windows[j].start {
			return windows[i].start < windows[j].start
		}
		return windows[i].end < windows[j].end
	})
	blocks := make([]block, 0, len(windows))
	for _, w := range windows {
		last := len(blocks) - 1
		if last >= 0 && w.start <= blocks[last].End+tolerance {
			if w.end > blocks[last].End {
				blocks[last].End = w.end
			}
			continue
		}
		blocks = append(blocks, block{Start: w.start, End: w.end})
	}
	return blocks
}
