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
			Clips: []mediadomain.VisualClip{manualClip("cliprender_intro", 1000, 3000)},
		}},
	}
	if err := promoteFinalJobVisualSlots(env, item); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if item.Intro == nil || len(item.Intro.ClipIDs) != 1 || item.Intro.ClipIDs[0] != "cliprender_intro" {
		t.Fatalf("intro = %+v, want a fixed scene carrying the ClipRender intro", item.Intro)
	}
	if item.Intro.Playback.SourceInMS != 1000 || item.Intro.Playback.SourceOutMS != 4000 {
		t.Fatalf("intro playback = %+v, want the declared 1000..4000 window", item.Intro.Playback)
	}
	// ClipRender outputs resolve their audio through the same canonical
	// materializer as other clips, including the content-addressed fallback
	// (commit 999c31416), so the slot keeps its source audio.
	if item.Intro.Playback.AudioMode != scriptpkg.FixedPlaybackOriginalClip {
		t.Fatalf("intro audio mode = %q, want the source clip audio", item.Intro.Playback.AudioMode)
	}
	if item.MediaPlan.Intro != nil {
		t.Fatal("media_plan.intro survived promotion; the final job would see an unmaterialized slot")
	}
}

func TestFinalJobVisualSlotAudioModeKeepsRegisteredClipAudio(t *testing.T) {
	if got := finalJobVisualSlotAudioMode([]string{"drive-clip-id"}); got != scriptpkg.FixedPlaybackOriginalClip {
		t.Fatalf("audio mode = %q, want original clip audio", got)
	}
}

func TestPromoteVisualSlotsKeepsPostSegmentsOutOfNarrationPlan(t *testing.T) {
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
	if len(item.ScriptParams.Segments) != 1 || item.ScriptParams.Segments[0].ID != "scene-1" {
		t.Fatalf("narration segments = %+v, want only the authored scene", item.ScriptParams.Segments)
	}
	if len(item.MediaPlan.PostSegments) != 1 || item.MediaPlan.PostSegments[0].Clips[0].AssetID != "asset-coda" {
		t.Fatalf("post_segments = %+v, want the coda retained for final timeline assembly", item.MediaPlan.PostSegments)
	}
}

func TestPromoteVisualSlotsRetainsPostSegmentForDownstreamValidation(t *testing.T) {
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
	if err := promoteFinalJobVisualSlots(env, item); err != nil {
		t.Fatalf("promote: %v", err)
	}
	// The builder no longer projects post_segments into narration, so it cannot
	// decide whether the segment exists. It must retain the declaration: the
	// preflight names the unknown segment and the final-job scene builder
	// refuses it instead of silently dropping the coda.
	if len(item.MediaPlan.PostSegments) != 1 || item.MediaPlan.PostSegments[0].SegmentID != "missing" {
		t.Fatalf("post_segments = %+v, want the unknown declaration retained for the downstream gate", item.MediaPlan.PostSegments)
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
