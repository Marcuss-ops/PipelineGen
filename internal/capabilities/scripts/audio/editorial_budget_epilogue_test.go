package audio

import (
	"errors"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

// epilogueCodaPlan builds a 30-minute plan whose last clip ends at 15:00 and
// whose narration after that point lasts 11 minutes. Inside that coda the
// declared epilogue scene accounts for 7 minutes; the rest is body narration
// with no more clips to anchor it.
func epilogueCodaPlan() capabilityaudio.CompiledAudioPlan {
	const (
		clipUS  = 45_000_000 // 45s
		clips   = 20         // 15:00 of original clip audio
		codaUS  = 11 * 60_000_000
		epiUS   = 7 * 60_000_000
		totalUS = 30 * 60_000_000
	)
	plan := capabilityaudio.CompiledAudioPlan{DurationUS: totalUS}
	clipEvents := make([]capabilityaudio.AudioEvent, 0, clips)
	cursor := int64(0)
	for i := 0; i < clips; i++ {
		clipEvents = append(clipEvents, capabilityaudio.AudioEvent{
			EventID:                "scene-body-" + string(rune('a'+i%26)) + "-clip-0",
			Type:                   capabilityaudio.EventClip,
			AssetID:                "source-" + string(rune('a'+i%4)),
			TimelineStartUS:        cursor,
			DurationUS:             clipUS,
			ProtectedOriginalAudio: true,
			UseOriginalAudio:       true,
		})
		cursor += clipUS
	}
	plan.Tracks = append(plan.Tracks, capabilityaudio.AudioTrack{
		TrackID: "clip-track", Role: capabilityaudio.TrackClipAudio, Events: clipEvents,
	})
	codaStart := cursor
	plan.Tracks = append(plan.Tracks, capabilityaudio.AudioTrack{
		TrackID: "vo-track", Role: capabilityaudio.TrackVoiceover,
		Events: []capabilityaudio.AudioEvent{
			{
				EventID: "scene-body-narration-vo-0", Type: capabilityaudio.EventVoiceover,
				AssetID: "vo-body", TimelineStartUS: codaStart, DurationUS: codaUS - epiUS,
			},
			{
				EventID: "scene-epilogue-vo-0", Type: capabilityaudio.EventVoiceover,
				AssetID: "vo-epilogue", TimelineStartUS: codaStart + codaUS - epiUS, DurationUS: epiUS,
			},
		},
	})
	return plan
}

func TestMeasureEditorialBudgetForUsesDeclaredEpilogueNotTail(t *testing.T) {
	plan := epilogueCodaPlan()
	declared := map[string]struct{}{"scene-epilogue": {}}
	measured := MeasureEditorialBudgetFor(plan, declared)
	if measured.EpilogueVoiceoverUS != 7*60_000_000 {
		t.Fatalf("epilogue voiceover = %.1fmin, want 7.0min (declared epilogue scene), not the 11min tail",
			float64(measured.EpilogueVoiceoverUS)/60e6)
	}
	tail := MeasureEditorialBudget(plan)
	if tail.EpilogueVoiceoverUS != 11*60_000_000 {
		t.Fatalf("tail fallback = %.1fmin, want 11.0min", float64(tail.EpilogueVoiceoverUS)/60e6)
	}
}

func TestValidateEditorialBudgetForDeclaredRangeAcceptsDeclaredEpilogue(t *testing.T) {
	plan := epilogueCodaPlan()
	err := ValidateEditorialBudgetFor(plan, map[string]struct{}{"scene-epilogue": {}}, 30*60_000, 45*60_000)
	if err != nil {
		t.Fatalf("declared epilogue inside the declared 30-45min range rejected: %v", err)
	}
}

func TestValidateEditorialBudgetWithoutDeclarationRejectsTailCodaWithBasis(t *testing.T) {
	plan := epilogueCodaPlan()
	err := ValidateEditorialBudget(plan)
	var budgetErr *EditorialBudgetError
	if !errors.As(err, &budgetErr) {
		t.Fatalf("err = %T %v, want *EditorialBudgetError", err, err)
	}
	if budgetErr.Code() != "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE" {
		t.Fatalf("code = %s, want EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE", budgetErr.Code())
	}
	if !strings.Contains(err.Error(), "basis=measured") {
		t.Fatalf("error must state which duration basis produced the verdict: %v", err)
	}
}

func TestValidateEditorialBudgetForAnnotatesDeclaredBasisOnFailure(t *testing.T) {
	plan := epilogueCodaPlan()
	// A declared 30-45min range gives a 6-15min epilogue window; shrink the
	// declared epilogue scene so it falls below the 6min floor.
	plan.Tracks[1].Events[1].DurationUS = 2 * 60_000_000
	err := ValidateEditorialBudgetFor(plan, map[string]struct{}{"scene-epilogue": {}}, 30*60_000, 45*60_000)
	if err == nil || !strings.Contains(err.Error(), "basis=declared") {
		t.Fatalf("err = %v, want an epilogue verdict carrying basis=declared", err)
	}
}
