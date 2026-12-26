package script

import (
	"strings"
	"testing"
)

// SL-11: one pure rule normalizes units and rejects an impossible window
// before TTS/render, for every caller (wiring, preflight, post-TTS gate).
func TestValidateLocalizedSourceWindow(t *testing.T) {
	cases := []struct {
		name       string
		in, out    int64
		clip, max  int64
		wantReject bool
	}{
		{"exact clip", 0, 59_000, 59_000, 59_000, false},
		{"source_out past clip", 0, 60_000, 59_000, 59_000, true},
		{"offset consumes window", 1_000, 59_000, 59_000, 59_000, true},
		{"negative offset", -1, 59_000, 59_000, 59_000, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateLocalizedSourceWindow("capitolo-08", tc.in, tc.out, tc.clip, tc.max)
			if tc.wantReject && (err == nil || !strings.Contains(err.Error(), "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP")) {
				t.Fatalf("window accepted: %v", err)
			}
			if !tc.wantReject && err != nil {
				t.Fatalf("valid window rejected: %v", err)
			}
		})
	}
}
