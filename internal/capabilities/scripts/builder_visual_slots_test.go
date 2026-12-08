package scriptgeneration

import (
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func manualClip(asset string, startMS, durationMS int64) mediadomain.VisualClip {
	position := 1
	return mediadomain.VisualClip{AssetID: asset, StartMs: startMS, DurationMs: durationMS, Position: &position}
}

func TestPromoteVisualSlotsMaterializesManualIntro(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true}
	item := &scriptpkg.GenerationItemV2{
		MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{
			Mode:  mediadomain.VisualSelectionManual,
			Goal:  "Cold open",
			Clips: []mediadomain.VisualClip{manualClip("asset-intro", 1000, 3000)},
		}},
	}
	if err := promoteFinalJobVisualSlots(env, item); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if item.Intro == nil || len(item.Intro.ClipIDs) != 1 || item.Intro.ClipIDs[0] != "asset-intro" {
		t.Fatalf("intro = %+v, want a fixed scene carrying asset-intro", item.Intro)
	}
	if item.Intro.Playback.SourceInMS != 1000 || item.Intro.Playback.SourceOutMS != 4000 {
		t.Fatalf("intro playback = %+v, want the declared 1000..4000 window", item.Intro.Playback)
	}
	if item.MediaPlan.Intro != nil {
		t.Fatal("media_plan.intro survived promotion; the final job would see an unmaterialized slot")
	}
}

func TestPromoteVisualSlotsAppendsPostSegmentsAfterTheScene(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true}
	item := &scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{ID: "scene-1", Topic: "Narration"}}},
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "scene-1",
			VisualSlotPlan: mediadomain.VisualSlotPlan{
				Clips: []mediadomain.VisualClip{manualClip("asset-coda", 0, 2000)},
			},
		}}},
	}
	if err := promoteFinalJobVisualSlots(env, item); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if len(item.ScriptParams.Segments) != 2 {
		t.Fatalf("segments = %d, want the scene plus one coda segment", len(item.ScriptParams.Segments))
	}
	coda := item.ScriptParams.Segments[1]
	if coda.ID != "scene-1-clip-01" || coda.Kind != "clip" || len(coda.ClipIDs) != 1 || coda.ClipIDs[0] != "asset-coda" {
		t.Fatalf("coda = %+v, want an additive clip segment", coda)
	}
	if !coda.NoVoiceover || coda.DurationMS != 2000 {
		t.Fatalf("coda narration/duration = %v/%d, want no voiceover, 2000ms", coda.NoVoiceover, coda.DurationMS)
	}
	if item.MediaPlan.PostSegments != nil {
		t.Fatal("post_segments survived promotion; the final job would shorten the scene again")
	}
}

func TestPromoteVisualSlotsRejectsUnknownPostSegment(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true}
	item := &scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{ID: "scene-1"}}},
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "missing",
			VisualSlotPlan: mediadomain.VisualSlotPlan{
				Clips: []mediadomain.VisualClip{manualClip("asset-coda", 0, 2000)},
			},
		}}},
	}
	if err := promoteFinalJobVisualSlots(env, item); err == nil {
		t.Fatal("unknown post segment accepted")
	}
}

func TestPromoteVisualSlotsIsNoOpWithoutFinalJob(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: false}
	item := &scriptpkg.GenerationItemV2{MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{
		Mode:  mediadomain.VisualSelectionManual,
		Clips: []mediadomain.VisualClip{manualClip("asset-intro", 0, 1000)},
	}}}
	if err := promoteFinalJobVisualSlots(env, item); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if item.Intro != nil || item.MediaPlan.Intro == nil {
		t.Fatal("a non-final-job payload was mutated")
	}
}
