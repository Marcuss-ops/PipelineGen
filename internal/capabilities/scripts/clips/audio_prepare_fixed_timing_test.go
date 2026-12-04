package clips

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestRebuildFixedMediaTimingHonorsSilentPlaybackWindow pins the outro bug:
// a silent fixed section carries no audio intent, so its clip can still carry
// the whole physical duration (53 s). The authored source_out_ms (12 s) is the
// canonical window and must seal the scene, otherwise the final job requests
// 53 s while the localized render is bounded to 12 s.
func TestRebuildFixedMediaTimingHonorsSilentPlaybackWindow(t *testing.T) {
	clip := &contract.ClipReference{ID: "outro-clip", SourceInMS: 0, SourceOutMS: 53_000}
	scene := &contract.Scene{
		ID: "scene-outro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clip: clip, Clips: []*contract.ClipReference{clip},
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
			AudioMode: scriptpkg.FixedPlaybackSilence, SourceInMS: 0, SourceOutMS: 12_000,
		},
	}
	if err := RebuildFixedMediaTiming(scene); err != nil {
		t.Fatalf("rebuild silent outro: %v", err)
	}
	if scene.DurationMS != 12_000 || scene.DurationUS != 12_000_000 {
		t.Fatalf("silent outro duration = %dms/%dus, want the 12000ms authored window", scene.DurationMS, scene.DurationUS)
	}
	if len(scene.AudioIntents) != 1 || scene.AudioIntents[0].TimelineDurationUS != 12_000_000 {
		t.Fatalf("silent outro intents = %+v, want one 12s silence", scene.AudioIntents)
	}
}

// TestRebuildFixedMediaTimingKeepsCompleteClipSentinel keeps the other half:
// an omitted source_out_ms (0) still means "the complete physical clip".
func TestRebuildFixedMediaTimingKeepsCompleteClipSentinel(t *testing.T) {
	clip := &contract.ClipReference{ID: "outro-clip", SourceInMS: 0, SourceOutMS: 53_000}
	scene := &contract.Scene{
		ID: "scene-outro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clip: clip, Clips: []*contract.ClipReference{clip},
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackSilence},
	}
	if err := RebuildFixedMediaTiming(scene); err != nil {
		t.Fatalf("rebuild complete-clip outro: %v", err)
	}
	if scene.DurationMS != 53_000 {
		t.Fatalf("complete-clip outro duration = %dms, want 53000ms", scene.DurationMS)
	}
}
