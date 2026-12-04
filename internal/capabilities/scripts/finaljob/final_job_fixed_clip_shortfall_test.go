package finaljob

import (
	"context"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// fixedShortfallBuilder builds the one-scene fixed-media builder used by the
// shortfall cases: a 12s authored clip whose certified render is a few
// milliseconds shorter because H.264/AAC round it to a frame/packet.
func fixedShortfallBuilder(t *testing.T, renderedDurationMS int64) (*finalJobSceneBuilder, capabilityaudio.TimelineSegment, contract.Scene) {
	t.Helper()
	const clipID = "clip-originale-01"
	clip := &contract.ClipReference{ID: clipID, SourceInMS: 0, SourceOutMS: 12_000}
	scene := contract.Scene{
		ID:            clipID,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		DurationMS:    12_000,
		DurationUS:    12_000_000,
		Clip:          clip,
		Clips:         []*contract.ClipReference{clip},
	}
	builder := &finalJobSceneBuilder{
		ctx:               context.Background(),
		result:            &contract.GenerateResult{Scenes: []contract.Scene{scene}},
		resolver:          fixedClipDurationResolver{catalogDurationMS: renderedDurationMS},
		renderLanguage:    "it",
		scenesByID:        map[string]contract.Scene{scene.ID: scene},
		seenRuntimeAssets: map[string]bool{},
	}
	segment := capabilityaudio.TimelineSegment{
		ID: clipID, DurationUS: 12_000_000, FixedMedia: true,
		AudioIntents: []capabilityaudio.AudioIntent{{
			ClipAssetID: clipID, TimelineDurationUS: 12_000_000,
		}},
	}
	return builder, segment, scene
}

// TestAppendFixedSegmentAbsorbsFrameRoundingShortfall pins ticket 42: V3
// failed with `fixed scene "clip-originale-01" clips are 17ms shorter than its
// canonical duration` because a frame-rounded render of 11983ms left a 17ms
// residual against the 12000ms canonical window. The last fixed clip must
// absorb a sub-tolerance residual instead of failing the whole video.
func TestAppendFixedSegmentAbsorbsFrameRoundingShortfall(t *testing.T) {
	builder, segment, scene := fixedShortfallBuilder(t, 11_983)
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("a 11983ms render inside the 12000ms window must be accepted: %v", err)
	}
	if len(builder.remoteScenes) != 1 || builder.plannedDurationMS != 12_000 {
		t.Fatalf("planned scenes = %d duration = %dms, want one 12000ms fixed clip", len(builder.remoteScenes), builder.plannedDurationMS)
	}
}

// TestAppendFixedSegmentKeepsRejectingATrimmedFixedClip keeps the protective
// half of the gate: a residual beyond the 50ms frame/packet tolerance is still
// a real trim and must fail closed.
func TestAppendFixedSegmentKeepsRejectingATrimmedFixedClip(t *testing.T) {
	builder, segment, scene := fixedShortfallBuilder(t, 11_900)
	err := builder.appendFixedSegment(segment, scene)
	if err == nil || !strings.Contains(err.Error(), "clips are 100ms shorter than its canonical duration") {
		t.Fatalf("error = %v, want a refusal naming the 100ms shortfall", err)
	}
	// The clip is appended at its certified physical duration (11900ms), but
	// the residual is NOT padded to 12000: the builder fails closed instead of
	// inventing 100ms of video.
	if builder.plannedDurationMS != 11_900 {
		t.Fatalf("planned duration = %dms, want the unpadded 11900ms clip", builder.plannedDurationMS)
	}
}
