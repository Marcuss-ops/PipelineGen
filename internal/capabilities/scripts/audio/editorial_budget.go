package audio

import (
	"fmt"
	"os"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// EditorialBudgetGateIsStrict reports whether the per-item override or the
// process policy asks the measured editorial budget to fail closed. Editorial
// budget findings are advisory by default.
func EditorialBudgetGateIsStrict(override string) bool {
	if strings.EqualFold(strings.TrimSpace(override), "strict") {
		return true
	}
	for _, key := range []string{"PIPELINEGEN_EDITORIAL_GATE_POLICY", "VELOX_EDITORIAL_GATE_POLICY"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		return strings.EqualFold(value, "strict")
	}
	if value := strings.ToLower(strings.TrimSpace(override)); value != "" && value != "warn" && value != "repair_then_warn" {
		return true
	}
	return false
}

const (
	EditorialMinDurationUS  = scriptpkg.EditorialMinDurationMS * 1_000
	EditorialMaxDurationUS  = scriptpkg.EditorialMaxDurationMS * 1_000
	EditorialMinClipAudioUS = EditorialMinDurationUS / 2
	EditorialMaxClipAudioUS = EditorialMaxDurationUS * 64 / 100
	EditorialMinPlacements  = 8
	EditorialMinEpilogueUS  = 3 * 60 * 1_000_000
	EditorialMaxEpilogueUS  = 15 * 60 * 1_000_000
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
		return fmt.Sprintf("EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE measured original clip audio %.1fmin, want %.1f-%.1fmin for this duration", float64(e.Metrics.OriginalClipAudioUS)/60e6, float64(e.Minimum)/60e6, float64(e.Maximum)/60e6)
	case "EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN":
		return fmt.Sprintf("EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN measured %d distinct clip placements, want at least %d for this duration", e.Metrics.ClipPlacements, e.Minimum)
	case "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE":
		return fmt.Sprintf("EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE measured final epilogue voiceover %.1fmin, want %.1f-%.1fmin for this duration", float64(e.Metrics.EpilogueVoiceoverUS)/60e6, float64(e.Minimum)/60e6, float64(e.Maximum)/60e6)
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

// ValidateEditorialBudget rejects a compiled plan outside the supported
// 30-to-45-minute range. Clip audio, placement count, and epilogue bounds scale
// with the measured runtime instead of imposing one longform template.
func ValidateEditorialBudget(plan capabilityaudio.CompiledAudioPlan) error {
	m := MeasureEditorialBudget(plan)
	planDigest := strings.TrimSpace(plan.PlanSHA256)
	if !digest.IsCanonicalSHA256(planDigest) {
		planDigest = ""
	}
	if m.TotalDurationUS < EditorialMinDurationUS || m.TotalDurationUS > EditorialMaxDurationUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_DURATION_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: EditorialMinDurationUS, Maximum: EditorialMaxDurationUS}
	}
	bounds := scriptpkg.EditorialBudgetForRange(m.TotalDurationUS/1_000, m.TotalDurationUS/1_000)
	minClipAudioUS := bounds.MinClipAudioMS * 1_000
	maxClipAudioUS := bounds.MaxClipAudioMS * 1_000
	if m.OriginalClipAudioUS < minClipAudioUS || m.OriginalClipAudioUS > maxClipAudioUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_CLIP_AUDIO_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: minClipAudioUS, Maximum: maxClipAudioUS}
	}
	if m.ClipPlacements < bounds.MinClipPlacements {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_CLIP_PLACEMENTS_BELOW_MIN", Metrics: m, PlanSHA256: planDigest, Minimum: int64(bounds.MinClipPlacements)}
	}
	minEpilogueUS := bounds.MinEpilogueMS * 1_000
	maxEpilogueUS := bounds.MaxEpilogueMS * 1_000
	if m.EpilogueVoiceoverUS < minEpilogueUS || m.EpilogueVoiceoverUS > maxEpilogueUS {
		return &EditorialBudgetError{FailureCode: "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE", Metrics: m, PlanSHA256: planDigest, Minimum: minEpilogueUS, Maximum: maxEpilogueUS}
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
