package finaljob

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFinalJobAudioInputDropsStaleResolvedSceneProjection(t *testing.T) {
	result := contract.GenerateResult{
		Scenes: []contract.Scene{{
			ID:            "intro-clip-01",
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		}},
		ResolvedScenes: []contract.ResolvedScene{{
			ID:             "intro-clip-01",
			ClipAudioPaths: map[string]string{"clip-1": "/stale/clip-1.mp4"},
		}},
	}

	got := FinalJobAudioInput(result, "it")
	if got.ResolvedScenes != nil {
		t.Fatalf("FinalJobAudioInput retained stale resolved scenes: %+v", got.ResolvedScenes)
	}
	if len(got.Scenes) != 1 || got.Scenes[0].ID != "intro-clip-01" {
		t.Fatalf("projected scenes = %+v, want the intro scene preserved", got.Scenes)
	}
}

func TestFinalJobPostSegmentCreatesOneFixedRenderUnitPerClip(t *testing.T) {
	result := contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "narration-01", Index: 0, DurationUS: 20_000_000,
		Text: map[contract.Language]string{"it": "raccordo"},
	}}}
	position0, position1 := 0, 1
	plan := mediadomain.PostSegmentVisualPlan{
		SegmentID: "narration-01",
		VisualSlotPlan: mediadomain.VisualSlotPlan{Clips: []mediadomain.VisualClip{
			{AssetID: "clip-a", StartMs: 2_000, DurationMs: 8_000, Position: &position0},
			{AssetID: "clip-b", StartMs: 5_000, DurationMs: 6_000, Position: &position1},
		}},
	}

	got := FinalJobAudioInput(result, "it", []mediadomain.PostSegmentVisualPlan{plan})
	if len(got.Scenes) != 2 {
		t.Fatalf("scenes = %d, want narration plus one post-segment scene", len(got.Scenes))
	}
	post := got.Scenes[1]
	if !post.ExecutionMode.IsFixedMedia() {
		t.Fatalf("post-segment execution mode = %q, want fixed media for render fan-out", post.ExecutionMode)
	}
	if post.FixedPlayback == nil || !post.FixedPlayback.Valid() || post.FixedPlayback.AudioMode != scriptpkg.FixedPlaybackOriginalClip {
		t.Fatalf("post-segment playback = %+v, want a valid original-clip policy for audio preparation", post.FixedPlayback)
	}
	units := renderunits.RenderUnitsForScene(post)
	if len(units) != 2 || units[0].Clip.ID != "clip-a" || units[0].ClipIndex != 0 || units[1].Clip.ID != "clip-b" || units[1].ClipIndex != 1 {
		t.Fatalf("post-segment render units = %+v, want both clips in declared order", units)
	}
	if units[0].Clip.SourceInMS != 2_000 || units[0].Clip.SourceOutMS != 10_000 || units[1].Clip.SourceInMS != 5_000 || units[1].Clip.SourceOutMS != 11_000 {
		t.Fatalf("post-segment windows = %+v, want each declared source window preserved", units)
	}
}

func TestFinalJobPostSegmentProjectionIsIdempotent(t *testing.T) {
	position := 0
	plan := mediadomain.PostSegmentVisualPlan{
		SegmentID: "narration-01",
		VisualSlotPlan: mediadomain.VisualSlotPlan{Clips: []mediadomain.VisualClip{{
			AssetID: "clip-a", StartMs: 1_000, DurationMs: 8_000, Position: &position,
		}}},
	}
	result := contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "narration-01", DurationUS: 12_000_000,
		Text: map[contract.Language]string{"it": "raccordo"},
	}}}

	first := FinalJobAudioInput(result, "it", []mediadomain.PostSegmentVisualPlan{plan})
	second := FinalJobAudioInput(first, "it", []mediadomain.PostSegmentVisualPlan{plan})
	if len(second.Scenes) != 2 {
		t.Fatalf("second projection has %d scenes, want narration plus one post-segment scene: %+v", len(second.Scenes), second.Scenes)
	}
	seen := make(map[string]struct{}, len(second.Scenes))
	for _, scene := range second.Scenes {
		if _, duplicate := seen[scene.ID]; duplicate {
			t.Fatalf("second projection duplicated scene id %q", scene.ID)
		}
		seen[scene.ID] = struct{}{}
	}
}
