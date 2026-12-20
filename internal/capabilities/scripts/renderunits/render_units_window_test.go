package renderunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestRenderUnitKeyIncludesClipIndexAndWindow(t *testing.T) {
	scene := contract.Scene{
		ID:            "intro",
		ExecutionMode: kernelscript.SceneExecutionFixedMedia,
		Clips: []*contract.ClipReference{
			{ID: "clip-1", SourceInMS: 0, SourceOutMS: 28_000},
			{ID: "clip-1", SourceInMS: 10_000, SourceOutMS: 55_000},
		},
	}
	units := RenderUnitsForScene(scene)
	if len(units) != 2 {
		t.Fatalf("units = %d, want 2", len(units))
	}
	keyA := RenderUnitKeyForUnit(units[0])
	keyB := RenderUnitKeyForUnit(units[1])
	if keyA == keyB {
		t.Fatalf("two placements of the same clip share key %q", keyA)
	}
	if got, want := RenderUnitKeyWithWindow("intro", "clip-1", 0, 0, 28_000), keyA; got != want {
		t.Fatalf("keyA = %q, want %q", keyA, want)
	}
	// Identical placement and window must reuse the same key.
	identical := SceneRenderUnit{Scene: scene, ClipIndex: 0, Clip: &contract.ClipReference{ID: "clip-1", SourceInMS: 0, SourceOutMS: 28_000}}
	if got := RenderUnitKeyForUnit(identical); got != keyA {
		t.Fatalf("identical unit key = %q, want %q", got, keyA)
	}
}

func TestLocalizedRenderClipFieldsLeavesUnknownNarrationClipDurationZero(t *testing.T) {
	scene := contract.Scene{
		ID:         "cap-01",
		DurationMS: 6800,
		Clip: &contract.ClipReference{
			ID:                    "clip-1",
			SourceOutMS:           6800,
			SourceWindowEstimated: true,
		},
	}
	if _, _, _, dur := LocalizedRenderClipFields(scene); dur != 0 {
		t.Fatalf("LocalizedRenderClipFields durationMS = %d, want 0", dur)
	}
	unit := SceneRenderUnit{Scene: scene, Clip: scene.Clip}
	if _, _, _, dur := LocalizedRenderUnitClipFields(unit); dur != 0 {
		t.Fatalf("LocalizedRenderUnitClipFields durationMS = %d, want 0", dur)
	}
	// Even if a pre-fix checkpoint omitted SourceWindowEstimated, an estimated
	// narration window with zero DurationUS must not become a hard clip duration.
	checkpointed := scene
	checkpointed.Clip = &contract.ClipReference{ID: "clip-1", SourceOutMS: 6800}
	if _, _, _, dur := LocalizedRenderClipFields(checkpointed); dur != 0 {
		t.Fatalf("checkpointed LocalizedRenderClipFields durationMS = %d, want 0", dur)
	}
	if _, _, _, dur := LocalizedRenderUnitClipFields(SceneRenderUnit{Scene: checkpointed, Clip: checkpointed.Clip}); dur != 0 {
		t.Fatalf("checkpointed LocalizedRenderUnitClipFields durationMS = %d, want 0", dur)
	}
}

func TestLocalizedRenderUnitClipFieldsDoesNotTreatFixedWindowAsPhysicalDuration(t *testing.T) {
	clip := &contract.ClipReference{ID: "villa-intro", SourceInMS: 1000, SourceOutMS: 11000}
	scene := contract.Scene{
		ID:            "scene-intro",
		DurationMS:    10000,
		Clip:          clip,
		Clips:         []*contract.ClipReference{clip},
		ExecutionMode: kernelscript.SceneExecutionFixedMedia,
	}
	unit := RenderUnitsForScene(scene)[0]

	_, _, _, physical := LocalizedRenderUnitClipFields(unit)
	if physical != 0 {
		t.Fatalf("unmeasured physical clip duration = %dms, want 0 (window is 10000ms)", physical)
	}

	clip.DurationUS = 14_000_000
	_, _, _, physical = LocalizedRenderUnitClipFields(unit)
	if physical != 14_000 {
		t.Fatalf("measured physical clip duration = %dms, want 14000ms", physical)
	}
}

func TestTicket15EstimatedSceneWindowUsesPhysicalClipDuration(t *testing.T) {
	// cap-06's 14.8s number was a speech estimate, not the physical source
	// duration. The catalog certifies 35s and a 16s render request fits it.
	clip := &contract.ClipReference{
		ID: "cap-06", DurationUS: 35_000_000,
		SourceInMS: 0, SourceOutMS: 14_800, SourceWindowEstimated: true,
	}
	scene := contract.Scene{ID: "cap-06", DurationMS: 14_800, Clip: clip, Clips: []*contract.ClipReference{clip}}
	unit := RenderUnitsForScene(scene)[0]
	in, out, window := LocalizedRenderUnitWindow(unit)
	if in != 0 || out != 14_800 || window != 14_800 {
		t.Fatalf("cap-06 estimated window = [%d,%d) duration=%dms, want estimated [0,14800)", in, out, window)
	}
	_, _, _, physical := LocalizedRenderUnitClipFields(unit)
	if physical != 35_000 {
		t.Fatalf("cap-06 physical clip duration = %dms, want 35000ms (14.8s is the speech estimate)", physical)
	}
	in, out, window = LocalizedRenderUnitWindowForNarration(unit, 16_000)
	if in != 0 || out != 16_000 || window != 16_000 {
		t.Fatalf("cap-06 post-TTS window = [%d,%d) duration=%dms, want measured [0,16000)", in, out, window)
	}

	// cap-08's 11.6s number was a speech estimate; the physical source is 15s
	// and its 12s render request fits.
	cap08 := &contract.ClipReference{
		ID: "cap-08", DurationUS: 15_000_000,
		SourceInMS: 0, SourceOutMS: 11_600, SourceWindowEstimated: true,
	}
	cap08Scene := contract.Scene{ID: "cap-08", DurationMS: 11_600, Clip: cap08, Clips: []*contract.ClipReference{cap08}}
	_, out, window = LocalizedRenderUnitWindow(RenderUnitsForScene(cap08Scene)[0])
	if out != 11_600 || window != 11_600 {
		t.Fatalf("cap-08 estimated window = [0,%d) duration=%dms, want estimated 11600ms", out, window)
	}
	_, _, _, physical = LocalizedRenderUnitClipFields(RenderUnitsForScene(cap08Scene)[0])
	if physical != 15_000 {
		t.Fatalf("cap-08 physical clip duration = %dms, want 15000ms (11.6s is the speech estimate)", physical)
	}
	in, out, window = LocalizedRenderUnitWindowForNarration(RenderUnitsForScene(cap08Scene)[0], 12_000)
	if in != 0 || out != 12_000 || window != 12_000 {
		t.Fatalf("cap-08 post-TTS window = [%d,%d) duration=%dms, want measured [0,12000)", in, out, window)
	}
}
