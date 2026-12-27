package finaljob

import "testing"

func TestResolveGOPWindowKeepsEditorialAndDecodeApart(t *testing.T) {
	cases := []struct {
		name      string
		requested int64
		clipIn    int64
		locked    bool
		snap      bool
		decode    int64
		preroll   int64
		exact     bool
	}{
		{"exact 6s on grid", 6_000_000, 0, false, true, 6_000_000, 0, true},
		{"legacy snap 6.5s", 6_500_000, 0, false, true, 6_000_000, 500_000, false},
		{"legacy snap 8.375s", 8_375_000, 0, false, true, 8_000_000, 375_000, false},
		{"strict refuses both", 8_375_000, 0, false, false, 8_375_000, 0, false},
		{"source locked never snaps", 6_500_000, 0, true, true, 6_500_000, 0, true},
		{"clip itself off grid", 6_500_000, 500_000, false, true, 6_500_000, 0, true},
		{"before clip start", 500_000, 2_000_000, false, true, 500_000, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveGOPWindow(tc.requested, tc.clipIn, tc.locked, tc.snap)
			if got.EditorialInUS != tc.requested || got.DecodeInUS != tc.decode || got.PrerollUS != tc.preroll || got.Exact != tc.exact {
				t.Fatalf("unexpected decision: %+v", got)
			}
		})
	}
}
