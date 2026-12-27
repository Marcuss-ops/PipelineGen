package audio

import (
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestVisualClipStartsForTimelineSkipsOutOfBoundsClips(t *testing.T) {
	timeline := capabilityaudio.CanonicalTimeline{
		Version:    capabilityaudio.TimelineVersion,
		DurationUS: 20_000_000,
		Segments: []capabilityaudio.TimelineSegment{
			{
				ID:              "epilogo-10",
				Index:           0,
				TimelineStartUS: 0,
				DurationUS:      20_000_000,
			},
		},
	}
	result := contract.GenerateResult{
		ResolvedScenes: []contract.ResolvedScene{
			{
				ID:         "epilogo-10",
				DurationUS: 20_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{
					{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 30_000_000},
					{AssetID: "clip-b", TimelineOffsetUS: 27_000_000, TimelineDurationUS: 20_000_000},
					{AssetID: "clip-edge", TimelineOffsetUS: 19_999_800, TimelineDurationUS: 5_000_000},
				},
			},
		},
	}
	windows, err := VisualClipStartsForTimeline(timeline, result, contract.Language("it"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 in-bounds window, got %d: %+v", len(windows), windows)
	}
	if windows[0].AssetID != "clip-a" || windows[0].StartUS != 0 || windows[0].EndUS != 20_000_000 {
		t.Fatalf("unexpected window: %+v", windows[0])
	}
}
