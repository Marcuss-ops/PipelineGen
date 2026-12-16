package finaljob

import (
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

// TestFinalJobFrameGridParity pins the rounding parity between the localized
// clip compiler (audio.FrameResolver.FrameCountForDuration, round half up) and
// the final-job plan frame grid (FinalJobFrameAtUS, round half up). A drift
// between the two makes a clip render one frame fewer/more than the plan asks
// for and triggers LOCAL_ENCODE_FORBIDDEN (window_past_source) at PUBLISHING.
func TestFinalJobFrameGridParity(t *testing.T) {
	resolver, err := capabilityaudio.NewFrameResolver(capabilityaudio.FrameRate{Numerator: 24, Denominator: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, durationUS := range []int64{
		41_666, 41_667, 500_000, 1_633_000, 14_791_667, 14_708_333,
		19_709_000, 60_041_667, 123_456_789, 999_999,
	} {
		got, err := resolver.FrameCountForDuration(durationUS)
		if err != nil {
			t.Fatalf("FrameCountForDuration(%d): %v", durationUS, err)
		}
		want := FinalJobFrameAtUS(durationUS, 24, 1)
		if got != want {
			t.Fatalf("frame count mismatch at %dus: compiler=%d finaljob=%d", durationUS, got, want)
		}
	}
}
