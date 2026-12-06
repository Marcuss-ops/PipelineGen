package scriptgeneration

import (
	"encoding/json"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestBuildGenerateRequestCarriesOverlayTransitionsAndSFX proves the wire
// ingress: the new fields decode into the durable request instead of being
// rejected as unknown or silently dropped.
func TestBuildGenerateRequestCarriesOverlayTransitionsAndSFX(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{
		"version":3,"items":[{
			"title":"transition-sfx","project":"test-project","language":"it",
			"source":{"type":"clips","clip_ids":["clip-a"]},
			"overlay_style":{
				"transition_in":{"preset":"fade_in","duration_frames":12,
					"sound_effect":{"asset_id":"whoosh1","gain_db":-10,"duration_ms":400}},
				"transition_out":{"preset":"fade_out","duration_frames":8,
					"sound_effect":{"asset_id":"whop1","gain_db":-12,"duration_ms":300}}
			}
		}]
	}`), &env)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "transition-sfx-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.OverlayStyle == nil || got.OverlayStyle.TransitionIn == nil || got.OverlayStyle.TransitionOut == nil {
		t.Fatalf("overlay transitions were not propagated: %+v", got.OverlayStyle)
	}
	out := got.OverlayStyle.TransitionOut
	if out.Preset != "fade_out" || out.DurationFrames != 8 {
		t.Fatalf("transition_out = %+v", out)
	}
	if out.SoundEffect == nil || out.SoundEffect.AssetID != "whop1" || out.SoundEffect.GainDB == nil || *out.SoundEffect.GainDB != -12 {
		t.Fatalf("transition_out sound effect = %+v", out.SoundEffect)
	}
	in := got.OverlayStyle.TransitionIn
	if in.SoundEffect == nil || in.SoundEffect.AssetID != "whoosh1" || in.SoundEffect.DurationMS == nil || *in.SoundEffect.DurationMS != 400 {
		t.Fatalf("transition_in sound effect = %+v", in.SoundEffect)
	}
}

// TestOverlayStyleTransitionsReachMotionWindows pins the fix for the silent
// no-op: the payload's transition_in/out must lower to the renderer's
// motion_params.enter_frames/exit_frames, not to a private animation block the
// compiler never reads.
func TestOverlayStyleTransitionsReachMotionWindows(t *testing.T) {
	items := []capmodel.OverlayItem{{
		ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
		StartMs: 0, EndMs: 2000,
	}}
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		TransitionIn:  &scriptpkg.OverlayTransitionSpec{Preset: "fade_in", DurationFrames: 12},
		TransitionOut: &scriptpkg.OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 8},
	}}

	applyPayloadOverlayStyleToItems(items, canvas)

	if got := items[0].MotionParams["enter_frames"]; got != 12 {
		t.Fatalf("enter_frames = %v, want 12", got)
	}
	if got := items[0].MotionParams["exit_frames"]; got != 8 {
		t.Fatalf("exit_frames = %v, want 8", got)
	}
}

// TestOverlayTransitionDoesNotOverwriteExplicitWindow keeps the specificity
// rule: an item that already named its motion window (animation_directives)
// is not rewritten by the run-level transition.
func TestOverlayTransitionDoesNotOverwriteExplicitWindow(t *testing.T) {
	items := []capmodel.OverlayItem{{
		ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
		StartMs: 0, EndMs: 2000,
		MotionParams: map[string]any{"enter_frames": 24},
	}}
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		TransitionIn:  &scriptpkg.OverlayTransitionSpec{Preset: "fade_in", DurationFrames: 12},
		TransitionOut: &scriptpkg.OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 8},
	}}

	applyPayloadOverlayStyleToItems(items, canvas)

	if got := items[0].MotionParams["enter_frames"]; got != 24 {
		t.Fatalf("explicit enter_frames = %v, want 24", got)
	}
	if got := items[0].MotionParams["exit_frames"]; got != 8 {
		t.Fatalf("exit_frames = %v, want 8", got)
	}
}

// TestOverlayTransitionReplacesPlannerDefaultEntrance covers the real plan:
// the Rust planner stamps enter_frames:8 on every phrase/image/number item,
// so a run-level transition must replace that default instead of being
// dropped as if it were an explicit directive.
func TestOverlayTransitionReplacesPlannerDefaultEntrance(t *testing.T) {
	items := []capmodel.OverlayItem{{
		ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
		StartMs: 0, EndMs: 2000,
		MotionParams: map[string]any{"enter_frames": float64(8)},
	}}
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		TransitionIn:  &scriptpkg.OverlayTransitionSpec{Preset: "fade_in", DurationFrames: 12},
		TransitionOut: &scriptpkg.OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 8},
	}}

	applyPayloadOverlayStyleToItems(items, canvas)

	if got := items[0].MotionParams["enter_frames"]; got != 12 {
		t.Fatalf("enter_frames = %v, want 12 (planner default 8 must be replaced)", got)
	}
}

// TestOverlayTransitionReachesChainSegments covers fused overlays: the renderer
// draws each segment, so the window must live on the segment, not only on the
// container item.
func TestOverlayTransitionReachesChainSegments(t *testing.T) {
	item := capmodel.OverlayItem{
		ID: "chain", SceneID: "s1", Kind: "image", TemplateID: "image_popup",
		StartMs: 0, EndMs: 4000,
	}
	// The Rust planner stamps enter_frames:8 on every segment it fuses; that
	// default must not outrank the run-level window.
	segments := []capmodel.ChainSegment{
		{Kind: "image", StartUS: 0, DurationUS: 2_000_000, AssetID: "a", MotionParams: map[string]any{"enter_frames": float64(8)}},
		{Kind: "image", StartUS: 2_000_000, DurationUS: 2_000_000, AssetID: "b", MotionParams: map[string]any{"enter_frames": float64(17), "exit_frames": float64(4)}},
	}
	item.SetChainSegments(segments)
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		TransitionIn:  &scriptpkg.OverlayTransitionSpec{Preset: "fade_in", DurationFrames: 10},
		TransitionOut: &scriptpkg.OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 6},
	}}

	applyPayloadOverlayStyleToItems([]capmodel.OverlayItem{item}, canvas)

	got, ok := item.Segments()
	if !ok || len(got) != 2 {
		t.Fatalf("segments = %+v, want 2", got)
	}
	if motionFrames(got[0].MotionParams, "enter_frames") != 10 || motionFrames(got[0].MotionParams, "exit_frames") != 6 {
		t.Fatalf("planner-default segment motion_params = %+v, want enter 10 / exit 6", got[0].MotionParams)
	}
	// An explicit animation directive on a segment stays the more specific
	// choice, exactly like the item-level rule.
	if motionFrames(got[1].MotionParams, "enter_frames") != 17 || motionFrames(got[1].MotionParams, "exit_frames") != 4 {
		t.Fatalf("explicit segment motion_params = %+v, want enter 17 / exit 4", got[1].MotionParams)
	}
}

// motionFrames reads a frame count from a decoded params map (JSON numbers are
// float64) or a Go-constructed one (ints).
func motionFrames(params map[string]any, key string) int {
	switch value := params[key].(type) {
	case int:
		return value
	case float64:
		return int(value)
	default:
		return -1
	}
}
