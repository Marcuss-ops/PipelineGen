package audio

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

func TestValidateEditorialBudgetReturnsTypedPlanBoundError(t *testing.T) {
	plan := editorialPlan(25, 40_000_000, EditorialMinDurationUS, 0)
	plan.PlanSHA256 = strings.Repeat("a", 64)
	err := ValidateEditorialBudget(plan)
	var budgetErr *EditorialBudgetError
	if !errors.As(err, &budgetErr) {
		t.Fatalf("error = %T %v, want *EditorialBudgetError", err, err)
	}
	if budgetErr.Code() != "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE" || budgetErr.PlanSHA256 != plan.PlanSHA256 || budgetErr.Metrics.ClipPlacements != 25 {
		t.Fatalf("typed editorial verdict = %+v", budgetErr)
	}
	if !strings.Contains(err.Error(), "measured final epilogue voiceover 0.0min") {
		t.Fatalf("editorial error lost actionable measured text: %v", err)
	}
}

func TestEditorialBudgetGateDefaultsToWarningAndAllowsPayloadStrictOverride(t *testing.T) {
	if EditorialBudgetGateIsStrict("") {
		t.Fatal("default editorial budget policy must be warn")
	}
	if !EditorialBudgetGateIsStrict(" STRICT ") {
		t.Fatal("strict payload policy must enforce the editorial budget")
	}
}

func editorialPlan(clipCount int, clipUS int64, totalUS int64, epilogueUS int64) capabilityaudio.CompiledAudioPlan {
	plan := capabilityaudio.CompiledAudioPlan{DurationUS: totalUS}
	clipEvents := make([]capabilityaudio.AudioEvent, 0, clipCount)
	cursor := int64(0)
	for i := 0; i < clipCount; i++ {
		clipEvents = append(clipEvents, capabilityaudio.AudioEvent{
			EventID:                fmt.Sprintf("placement-%d", i+1),
			Type:                   capabilityaudio.EventClip,
			AssetID:                fmt.Sprintf("same-source-%d", i%4),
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
	if epilogueUS > 0 {
		plan.Tracks = append(plan.Tracks, capabilityaudio.AudioTrack{
			TrackID: "vo-track", Role: capabilityaudio.TrackVoiceover,
			Events: []capabilityaudio.AudioEvent{{
				EventID: "epilogue", Type: capabilityaudio.EventVoiceover,
				AssetID: "vo-epilogue", TimelineStartUS: totalUS - epilogueUS, DurationUS: epilogueUS,
			}},
		})
	}
	return plan
}

func TestValidateEditorialBudgetAcceptsUserRequestedLongform(t *testing.T) {
	// 42 min total, 32 placements (reusing source IDs), 25:36 original audio,
	// and a 12 min epilogue.
	plan := editorialPlan(32, 48_000_000, 42*60_000_000, 12*60_000_000)
	metrics := MeasureEditorialBudget(plan)
	if metrics.ClipPlacements != 32 {
		t.Fatalf("placements = %d, want 32 even when source IDs repeat", metrics.ClipPlacements)
	}
	if err := ValidateEditorialBudget(plan); err != nil {
		t.Fatalf("valid measured longform rejected: %v", err)
	}
}

func TestValidateEditorialBudgetRejectsInsufficientOriginalClipAudio(t *testing.T) {
	plan := editorialPlan(32, 39_000_000, 42*60_000_000, 12*60_000_000)
	err := ValidateEditorialBudget(plan)
	if err == nil || !strings.Contains(err.Error(), "EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE") {
		t.Fatalf("err = %v, want EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE", err)
	}
}

func TestValidateEditorialBudgetRejectsShortDuration(t *testing.T) {
	plan := editorialPlan(1, 20_000_000, 10*60_000_000, 3*60_000_000)
	err := ValidateEditorialBudget(plan)
	if err == nil || !strings.Contains(err.Error(), "EDITORIAL_DURATION_OUT_OF_RANGE") {
		t.Fatalf("err = %v, want EDITORIAL_DURATION_OUT_OF_RANGE", err)
	}
}

func TestValidateEditorialBudgetRejectsEpilogueOutsideTenToFifteenMinutes(t *testing.T) {
	for _, tc := range []struct {
		name string
		epi  int64
	}{
		{name: "too short", epi: 5 * 60_000_000},
		{name: "too long", epi: 15 * 60_000_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := editorialPlan(32, 48_000_000, 42*60_000_000, tc.epi)
			err := ValidateEditorialBudget(plan)
			if err == nil || !strings.Contains(err.Error(), "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE") {
				t.Fatalf("err = %v, want EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE", err)
			}
		})
	}
}

func TestValidateEditorialBudgetRejectsTooFewPlacements(t *testing.T) {
	plan := editorialPlan(20, 77_000_000, 42*60_000_000, 12*60_000_000)
	err := ValidateEditorialBudget(plan)
	if err == nil || !strings.Contains(err.Error(), "EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN") {
		t.Fatalf("err = %v, want EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN", err)
	}
}
