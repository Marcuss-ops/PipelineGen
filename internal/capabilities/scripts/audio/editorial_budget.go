package audio

import (
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

const (
	EditorialMinDurationUS  = int64(35 * 60 * 1_000_000)
	EditorialMaxDurationUS  = int64(50 * 60 * 1_000_000)
	EditorialMinClipAudioUS = int64(25 * 60 * 1_000_000)
	EditorialMaxClipAudioUS = int64(32 * 60 * 1_000_000)
	EditorialMinPlacements  = 25
	EditorialMinEpilogueUS  = int64(10 * 60 * 1_000_000)
	EditorialMaxEpilogueUS  = int64(15 * 60 * 1_000_000)
)

// EditorialBudgetMetrics holds the measured numbers used by
// ValidateEditorialBudget. All values come from the compiled plan, never from
// declared target words.
type EditorialBudgetMetrics struct {
	TotalDurationUS     int64
	OriginalClipAudioUS int64
	OriginalClipShare   float64
	ClipPlacements      int
	VoiceoverUS         int64
	EpilogueVoiceoverUS int64
}

// EditorialBudgetError is a deterministic rejection of one compiled plan.
// Code is stable for retry policy; Metrics and PlanSHA256 make the verdict
// auditable without parsing provider text.
type EditorialBudgetError struct {
	FailureCode string
	Metrics     EditorialBudgetMetrics
	PlanSHA256  string
	Minimum     int64
	Maximum     int64
}

func (e *EditorialBudgetError) Error() string {
	if e == nil {
		return "editorial budget rejected"
	}
	switch e.FailureCode {
	case "EDITORIAL_DURATION_OUT_OF_RANGE":
		return fmt.Sprintf("EDITORIAL_DURATION_OUT_OF_RANGE measured %.1fs, want %.0f-%.0fs", float64(e.Metrics.TotalDurationUS)/1e6, float64(e.Minimum)/1e6, float64(e.Maximum)/1e6)
	case "EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE":
		return fmt.Sprintf("EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE measured original clip audio %.1fmin, want about 25-32min", float64(e.Metrics.OriginalClipAudioUS)/60e6)
	case "EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN":
		return fmt.Sprintf("EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN measured %d distinct clip placements, want at least %d", e.Metrics.ClipPlacements, EditorialMinPlacements)
	case "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE":
		return fmt.Sprintf("EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE measured final epilogue voiceover %.1fmin, want 10-15min", float64(e.Metrics.EpilogueVoiceoverUS)/60e6)
	default:
		return "EDITORIAL_BUDGET_REJECTED"
	}
}

func (e *EditorialBudgetError) Code() string {
	if e == nil {
		return "EDITORIAL_BUDGET_REJECTED"
	}
	return e.FailureCode
}

// MeasureEditorialBudget reads the compiled audio plan and returns the
// measured editorial numbers. The epilogue is approximated as the voiceover
// after the last protected/stock original-clip event; alternate-clip longform
// layouts end with the epilogue narration.
func MeasureEditorialBudget(plan capabilityaudio.CompiledAudioPlan) EditorialBudgetMetrics {
	var metrics EditorialBudgetMetrics
	metrics.TotalDurationUS = plan.DurationUS
	if plan.MasterDurationUS > metrics.TotalDurationUS {
		metrics.TotalDurationUS = plan.MasterDurationUS
	}
	events := collectPlanEvents(plan)
	var lastClipEndUS int64
	for _, ev := range events {
		if isOriginalClipEvent(ev) {
			if ev.TimelineStartUS+ev.DurationUS > lastClipEndUS {
				lastClipEndUS = ev.TimelineStartUS + ev.DurationUS
			}
		}
	}
	placements := make(map[string]struct{})
	for _, ev := range events {
		switch {
		case isOriginalClipEvent(ev):
			metrics.OriginalClipAudioUS += ev.DurationUS
			if key := strings.TrimSpace(ev.EventID); key != "" {
				placements[key] = struct{}{}
			} else {
				placements[fmt.Sprintf("%s:%d:%d", strings.TrimSpace(ev.AssetID), ev.TimelineStartUS, ev.DurationUS)] = struct{}{}
			}
		case ev.Type == capabilityaudio.EventVoiceover:
			metrics.VoiceoverUS += ev.DurationUS
			if ev.TimelineStartUS >= lastClipEndUS {
				metrics.EpilogueVoiceoverUS += ev.DurationUS
			}
		}
		if end := ev.TimelineStartUS + ev.DurationUS; end > metrics.TotalDurationUS {
			metrics.TotalDurationUS = end
		}
	}
	metrics.ClipPlacements = len(placements)
	if metrics.TotalDurationUS > 0 {
		metrics.OriginalClipShare = float64(metrics.OriginalClipAudioUS) / float64(metrics.TotalDurationUS)
	}
	return metrics
}

// ValidateEditorialBudget rejects a compiled longform plan that violates the
// measured editorial contract requested for the longform: 35-50 minutes total,
// about 25-30 minutes of original clip audio, at least 25 placements, and a
// 10-15 minute final epilogue. Errors carry the measured numbers.
func ValidateEditorialBudget(plan capabilityaudio.CompiledAudioPlan) error {
	m := MeasureEditorialBudget(plan)
	planDigest := strings.TrimSpace(plan.PlanSHA256)
	if !digest.IsCanonicalSHA256(planDigest) {
		planDigest = ""
	}
	if m.TotalDurationUS < EditorialMinDurationUS || m.TotalDurationUS > EditorialMaxDurationUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_DURATION_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: EditorialMinDurationUS, Maximum: EditorialMaxDurationUS}
	}
	if m.OriginalClipAudioUS < EditorialMinClipAudioUS || m.OriginalClipAudioUS > EditorialMaxClipAudioUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: EditorialMinClipAudioUS, Maximum: EditorialMaxClipAudioUS}
	}
	if m.ClipPlacements < EditorialMinPlacements {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN", Metrics: m, PlanSHA256: planDigest, Minimum: EditorialMinPlacements}
	}
	if m.EpilogueVoiceoverUS < EditorialMinEpilogueUS || m.EpilogueVoiceoverUS > EditorialMaxEpilogueUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: EditorialMinEpilogueUS, Maximum: EditorialMaxEpilogueUS}
	}
	return nil
}

func collectPlanEvents(plan capabilityaudio.CompiledAudioPlan) []capabilityaudio.AudioEvent {
	if len(plan.Tracks) == 0 {
		return append([]capabilityaudio.AudioEvent(nil), plan.Events...)
	}
	var events []capabilityaudio.AudioEvent
	for _, track := range plan.Tracks {
		events = append(events, track.Events...)
	}
	return events
}

func isOriginalClipEvent(ev capabilityaudio.AudioEvent) bool {
	if ev.Type != capabilityaudio.EventClip {
		return false
	}
	return ev.ProtectedOriginalAudio || ev.StockOriginalAudio || ev.UseOriginalAudio
}
