package finaljob

import (
	"errors"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestScheduleFinalJobMapShrinksIntoFreeSceneGap(t *testing.T) {
	result := &contract.GenerateResult{AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
		Segments: []capabilityaudio.TimelineSegment{{ID: "scene-14", DurationUS: 62_500_000}},
	}}}
	item := capmodel.OverlayItem{ID: "static__nevada__map__01", SceneID: "scene-14", Kind: string(capmodel.KindMap)}
	occupied := map[string]FinalJobFrameWindow{
		"before": {Start: 0, End: 600, SceneID: "scene-14"},
		"after":  {Start: 726, End: 1500, SceneID: "scene-14"},
	}
	start, end, err := ScheduleFinalJobOverlayFrames(result, item, 200, 392, 24, 1, occupied)
	if err != nil {
		t.Fatalf("schedule map into 126-frame gap: %v", err)
	}
	if start != 600 || end != 726 {
		t.Fatalf("map window = [%d,%d), want [600,726)", start, end)
	}
}

func TestScheduleFinalJobMapSkipsWhenFreeGapIsUnderTwoSeconds(t *testing.T) {
	result := &contract.GenerateResult{AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
		Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 8_333_333}},
	}}}
	item := capmodel.OverlayItem{ID: "map", SceneID: "scene-1", Kind: string(capmodel.KindMap)}
	occupied := map[string]FinalJobFrameWindow{
		"before": {Start: 0, End: 120, SceneID: "scene-1"},
		"after":  {Start: 160, End: 200, SceneID: "scene-1"},
	}
	_, _, err := ScheduleFinalJobOverlayFrames(result, item, 0, 192, 24, 1, occupied)
	if !errors.Is(err, ErrFinalJobOptionalOverlayNoFreeGap) {
		t.Fatalf("schedule crowded map error = %v, want optional no-free-gap", err)
	}
}

func TestFinalJobOverlayRowClampsArtifactFramesToScheduledWindow(t *testing.T) {
	row := finalJobOverlayRowFromReference("map", map[string]any{"frame_count": int64(192)}, contract.RenderArtifact{}, 600, 726, 1)
	if row.FrameCount != 126 {
		t.Fatalf("row frame_count = %d, want scheduled 126 frames", row.FrameCount)
	}
}

func TestFinalJobOverlaySchedulingPriorityReservesStructuralItems(t *testing.T) {
	for _, kind := range []string{"text_phrase", string(capmodel.KindPhraseChain), string(capmodel.KindMixedChain), string(capmodel.KindMap), string(capmodel.KindMapChain)} {
		if got := finalJobOverlaySchedulingPriority(capmodel.OverlayItem{Kind: kind}); got != 0 {
			t.Errorf("priority(%q) = %d, want structural priority 0", kind, got)
		}
	}
	for _, kind := range []string{"number", "image", "entity_card", "location", "organization"} {
		if got := finalJobOverlaySchedulingPriority(capmodel.OverlayItem{Kind: kind}); got != 2 {
			t.Errorf("priority(%q) = %d, want accent priority 2", kind, got)
		}
	}
}
