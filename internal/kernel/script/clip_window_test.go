package script

import (
	"strings"
	"testing"
)

func TestResolveClipPlaybackWindow(t *testing.T) {
	const catalog = 17_000
	for _, tc := range []struct {
		name      string
		start     int64
		duration  int64
		catalog   int64
		wantErr   string
		wantStart int64
		wantDur   int64
		wantFull  bool
	}{
		{name: "shorter full clip is an explicit trim from zero", duration: 14_000, catalog: catalog, wantDur: 14_000},
		{name: "full clip matches catalog", duration: 17_000, catalog: catalog, wantDur: 17_000, wantFull: true},
		{name: "full clip absorbs rounding", duration: 16_800, catalog: catalog, wantDur: 16_800, wantFull: true},
		{name: "explicit trim is allowed", start: 10_000, duration: 5_000, catalog: 58_000, wantStart: 10_000, wantDur: 5_000},
		{name: "zero duration is the whole clip", catalog: 58_000, wantDur: 58_000, wantFull: true},
		{name: "zero duration after a start", start: 3_000, catalog: 58_000, wantStart: 3_000, wantDur: 55_000},
		{name: "window overflow is clamped, not rejected", start: 55_000, duration: 5_000, catalog: 58_000, wantStart: 55_000, wantDur: 3_000},
		{name: "start beyond catalog falls back to whole clip", start: 60_000, catalog: 58_000, wantDur: 58_000, wantFull: true},
		{name: "negative start", start: -1, duration: 1_000, catalog: 58_000, wantErr: "non possono essere negativi"},
		{name: "unknown catalog keeps the declared window", start: 100, duration: 2_000, catalog: 0, wantStart: 100, wantDur: 2_000},
		{name: "microclip intro is clamped to certified duration", duration: 10_000, catalog: 2_800, wantDur: 2_800, wantFull: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveClipPlaybackWindow(tc.start, tc.duration, tc.catalog)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.StartMS != tc.wantStart || got.DurationMS != tc.wantDur || got.FullClip != tc.wantFull {
				t.Fatalf("window = %+v, want start=%d dur=%d full=%v", got, tc.wantStart, tc.wantDur, tc.wantFull)
			}
		})
	}
}
