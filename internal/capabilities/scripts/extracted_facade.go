package scriptgeneration

// Facade for the duration estimation and media preflight subpackages. The
// implementations live in scripts/duration and scripts/mediapreflight; the
// root keeps the historical scriptgen API for callers.

import (
	"context"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/duration"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type (
	DurationContribution                 = duration.DurationEstimate
	DurationEstimate                     = duration.DurationEstimate
	MediaPreflightError                  = mediapreflight.MediaPreflightError
	PreflightResult                      = mediapreflight.PreflightResult
	PreflightFailure                     = mediapreflight.PreflightFailure
	VidRushProviderAvailabilityPreflight = mediapreflight.VidRushProviderAvailabilityPreflight
	ClipPreflighter                      = mediapreflight.ClipPreflighter
	ClipSubtitleProber                   = mediapreflight.ClipSubtitleProber
	ClipWindowSubtitleProber             = mediapreflight.ClipWindowSubtitleProber
	ImageProviderHealthProbe             = mediapreflight.ImageProviderHealthProbe
	VidRushProviderAvailabilityProbe     = mediapreflight.VidRushProviderAvailabilityProbe
	FixedClipPreflight                   = mediapreflight.FixedClipPreflight
	FixedSectionPreflight                = mediapreflight.FixedSectionPreflight
	MediaPreflightInput                  = mediapreflight.MediaPreflightInput
	AudioDurationProber                  = mediapreflight.AudioDurationProber
)

var ErrMediaPreflight = mediapreflight.ErrMediaPreflight

func EstimateRequestDurationForLanguage(spec scriptpkg.ScriptSpec, intro, outro *scriptpkg.FixedSection, ttsRate, language string) DurationEstimate {
	return duration.EstimateRequestDurationForLanguage(spec, intro, outro, ttsRate, language)
}

func SpeechWordsPerMinute(language string) (float64, bool) {
	return duration.SpeechWordsPerMinute(language)
}

func RunMediaPreflight(ctx context.Context, in MediaPreflightInput) PreflightResult {
	return mediapreflight.RunMediaPreflight(ctx, in)
}

func RunVidRushProviderAvailabilityPreflight(ctx context.Context, plan mediadomain.MediaPlanSpec, probe VidRushProviderAvailabilityProbe) PreflightResult {
	return mediapreflight.RunVidRushProviderAvailabilityPreflight(ctx, plan, probe)
}
