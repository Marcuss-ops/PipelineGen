package localizedrender

import "testing"

// TestBoundedRenderDurationMS pins Ticket 02's plan cap: the sealed scene window
// wins over a longer source, never extends it, and an absent bound keeps the
// historical full-clip behaviour.
func TestBoundedRenderDurationMS(t *testing.T) {
	cases := []struct {
		name                  string
		sourceMS, maxMS, want int64
	}{
		{"sealed_scene_wins", 50_000, 8_000, 8_000},
		{"no_bound_keeps_source", 50_000, 0, 50_000},
		{"bound_never_extends", 6_000, 8_000, 6_000},
		{"unknown_source_uses_bound", 0, 8_000, 8_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := boundedRenderDurationMS(tc.sourceMS, tc.maxMS); got != tc.want {
				t.Fatalf("duration = %dms, want %dms", got, tc.want)
			}
		})
	}
}
