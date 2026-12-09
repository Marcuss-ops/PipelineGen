package script

// handler_preflight_motion.go owns the motion-capability and voice/language
// preflight checks. They run before TTS/render so a deterministic capability
// error costs zero attempts and never opens a GPU session.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/animreg"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio/voicelanguage"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// collectPreflightMotions refuses an explicit motion the Vulkan backend cannot
// draw, and filters automatic pools instead of failing the whole payload. The
// check runs before TTS/render so a deterministic capability error costs zero
// attempts and never opens a GPU session.
func (h *HandlerGenerate) collectPreflightMotions(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		// An explicit pin is the operator's choice: rejecting it is the only
		// honest answer. The automatic pools below are filtered instead.
		if motion := strings.TrimSpace(item.ShortPhraseMotion); motion != "" {
			reportMotionUnsupported(report, label, motion)
		}
		for _, directive := range item.AnimationDirectives {
			if motion := strings.TrimSpace(directive.MotionID); motion != "" {
				reportMotionUnsupported(report, label, motion)
			}
		}
		pools := []struct {
			name    string
			motions []string
		}{
			{"image_motions", item.ImageMotions},
			{"image_with_text_motions", item.ImageWithTextMotions},
			{"entity_image_motions", item.EntityImageMotions},
			{"entity_caption_motions", item.EntityCaptionMotions},
		}
		for _, pool := range pools {
			kept, excluded := animreg.FilterVulkanSupported(pool.motions)
			for motion, reason := range excluded {
				report.AutomaticMotionsExcluded = append(report.AutomaticMotionsExcluded, motion)
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: %s: MOTION_VULKAN_UNSUPPORTED motion=%s (%s) rimossa dal pool automatico",
					label, pool.name, motion, reason))
			}
			if len(pool.motions) > 0 && len(kept) == 0 {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"%s: %s: MOTION_POOL_EMPTY: tutte le motion richieste non sono supportate da Vulkan", label, pool.name))
			}
		}
	}
	sort.Strings(report.AutomaticMotionsExcluded)
}

func reportMotionUnsupported(report *preflightReport, label, motion string) {
	if reason, unsupported := animreg.VulkanUnsupported(motion); unsupported {
		report.Errors = append(report.Errors, fmt.Sprintf(
			"%s: MOTION_VULKAN_UNSUPPORTED motion=%s: %s", label, motion, reason))
	}
}

// collectPreflightVoiceLanguages applies the same certification matrix as the
// TTS runner. It runs once per item language with the configured voice; an
// unsupported pair is a hard error, so the route answers 422 before any work.
func (h *HandlerGenerate) collectPreflightVoiceLanguages(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || h.voiceForLanguage == nil || env == nil || report == nil {
		return
	}
	seen := make(map[string]struct{})
	for index, item := range env.Items {
		language := strings.TrimSpace(item.Language)
		if language == "" {
			continue
		}
		voice := strings.TrimSpace(h.voiceForLanguage(language))
		if voice == "" {
			continue
		}
		key := strings.ToLower(language) + "|" + strings.ToLower(voice)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if err := voicelanguage.Validate(language, voice); err != nil {
			label := strings.TrimSpace(item.ID)
			if label == "" {
				label = fmt.Sprintf("items[%d]", index)
			}
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %v", label, err))
		}
	}
}

func preflightDeliveryMode(env *scriptpkg.GenerationEnvelopeV2) string {
	if env == nil {
		return "unknown"
	}
	if env.FinalJob {
		return "final_video"
	}
	for _, item := range env.Items {
		if item.Output.Render.Enabled {
			return "scene_assets_only"
		}
	}
	return "script_only"
}
