// Package payloadcheck owns the semantic checks that the structural
// GenerationEnvelopeV2.Validate cannot express.
//
// The JSON contract gate proves that every key exists and has the right type.
// It cannot prove that two DIFFERENT blocks do not contradict each other — for
// example an image_search_mode that disables entity-derived searches while
// entity_images.enabled asks for them. Those contradictions used to be
// discovered only after a run had paid for script, translation, TTS and
// renders, so they are collected here and applied before submission.
//
// The package is deliberately transport-free: cmd/payloadlint scans the
// on-disk job corpus, cmd/velox preflight checks one submission, and both get
// exactly the same verdict from the same functions.
package payloadcheck

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SemanticErrors returns every known semantic contradiction in the envelope.
// The slice is empty for a coherent payload. Errors are ordered by item and
// then by check so the CLI output is stable. Each message starts with its
// stable code so operators can grep a verdict.
func SemanticErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var out []string
	for i := range env.Items {
		out = append(out, itemErrors(&env.Items[i], i)...)
	}
	return out
}

// SemanticWarnings returns advisory findings that do not make a payload
// invalid but change what the caller probably expects. payloadlint prints
// them and, with -strict, counts them as failures.
func SemanticWarnings(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var out []string
	for i := range env.Items {
		out = append(out, itemWarnings(&env.Items[i], i, env.ForceRefresh)...)
	}
	return out
}

// SubmissionErrors returns every finding that must block a NEW submission.
// It is SemanticErrors plus the small-model segment budgets the archive lint
// only warns about: a 70/65/80 scene or a 240-word paragraph on gemma e2b/e4b
// is statistically guaranteed to burn the whole run, so /api/script/preflight
// and `velox preflight` refuse it before any LLM/TTS/render spend instead of
// leaving the operator to discover it at GENERATING_SCENE_TEXT.
//
// The archive linter deliberately keeps using SemanticWarnings: historical
// payloads with those shapes are still readable and must not make a corpus
// scan fail. Submission is the boundary where the risk is no longer advisory.
func SubmissionErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var out []string
	for i := range env.Items {
		item := &env.Items[i]
		out = append(out, itemErrors(item, i)...)
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		out = append(out, segmentBudgetFindings(ref, item.Model, item.ScriptParams.Segments, item.ScriptParams.SourceTextVerbatim, true)...)
		out = append(out, stockBindingErrors(item, ref)...)
	}
	return out
}

// SubmissionWarnings is SemanticWarnings minus the findings SubmissionErrors
// already blocks, so a new submission reports one verdict per problem instead
// of the same budget as both an error and a warning.
func SubmissionWarnings(env *scriptpkg.GenerationEnvelopeV2) []string {
	blocked := make(map[string]struct{})
	for _, finding := range SubmissionErrors(env) {
		blocked[finding] = struct{}{}
	}
	var out []string
	for _, warning := range SemanticWarnings(env) {
		if _, ok := blocked[warning]; ok {
			continue
		}
		out = append(out, warning)
	}
	return out
}

// Runtime pool defaults a payload pin can silently narrow. They mirror
// config.yaml (scripts.script_generation_concurrency) and the OutputSpec
// normalizer (a missing or invalid render_concurrency becomes 2). A payload
// that restates one of these knobs BELOW the default replaces the operator's
// configured width with a narrower one, which is how the 2026-12-03 jobs kept
// generating and rendering serially while the config said 3/2.
const (
	defaultScriptGenerationConcurrency = 3
	defaultRenderConcurrency           = 2
)

func itemWarnings(item *scriptpkg.GenerationItemV2, index int, envelopeForceRefresh bool) []string {
	if item == nil {
		return nil
	}
	ref := strings.TrimSpace(item.ID)
	if ref == "" {
		ref = fmt.Sprintf("items[%d]", index)
	}
	var out []string
	if concurrency := item.ScriptParams.Concurrency; concurrency > 0 && concurrency < defaultScriptGenerationConcurrency {
		out = append(out, fmt.Sprintf("%s: CONCURRENCY_PIN_BELOW_DEFAULT: script_params.concurrency=%d is below the runtime default %d; omit the pin to inherit scripts.script_generation_concurrency", ref, concurrency, defaultScriptGenerationConcurrency))
	}
	if concurrency := item.Output.Render.RenderConcurrency; concurrency > 0 && concurrency < defaultRenderConcurrency {
		out = append(out, fmt.Sprintf("%s: CONCURRENCY_PIN_BELOW_DEFAULT: output.render.render_concurrency=%d is below the runtime default %d; omit the pin to inherit the configured render width", ref, concurrency, defaultRenderConcurrency))
	}
	if item.ScriptParams.ForceRefresh && !envelopeForceRefresh {
		out = append(out, ref+": FORCE_REFRESH_DUPLICATE: script_params.force_refresh does not bypass the idempotency store; set the envelope-level force_refresh instead")
	}
	if item.ScriptParams.TargetWords > 0 {
		words := 0
		for _, segment := range item.ScriptParams.Segments {
			words += len(strings.Fields(segment.SourceText))
		}
		if words > 0 && item.ScriptParams.TargetWords > 2*words {
			out = append(out, fmt.Sprintf("%s: TARGET_WORDS_WIDE: target_words=%d is more than twice the %d supplied segment words", ref, item.ScriptParams.TargetWords, words))
		}
	}
	out = append(out, segmentBudgetWarnings(ref, item.Model, item.ScriptParams.Segments, item.ScriptParams.SourceTextVerbatim)...)
	return out
}

// segmentBudgetWarnings flags budgets that are legal but statistically fragile
// for the small local models used by the long-form jobs. A 70/65/80 scene
// leaves five words of margin, and 165/120 leaves seven: with ±20–30% model
// variance and only a couple of repairs, one short scene out of fifty fails the
// whole run (the 2026-12-04 v4–v7 jobs). These stay warnings, not errors,
// because the recorded corpus contains many valid historical payloads with the
// same shape; the operator sees the risk before submit without the linter
// rejecting the archive.
func segmentBudgetWarnings(ref, model string, segments []scriptpkg.ScriptSegment, verbatim bool) []string {
	return segmentBudgetFindings(ref, model, segments, verbatim, false)
}

// segmentBudgetFindings is the ONE budget check. submission=false is the
// archive advisory band (min/target >= 0.80, or >= 0.70 above 120 words, or a
// window narrower than 25 words). submission=true is the narrower hard gate:
// min/target > 0.75 and a window narrower than 25 words are refused outright.
// Both bands share the 220-word comfort ceiling and the target < 60 exemption;
// submission additionally skips the contract's exempt segments (authored intro
// copy and no-voiceover cutaways), which own no narration budget at all.
//
// verbatim marks script_params.source_text_verbatim: the narration is authored
// prose and the generator is never called, so the 220-word ceiling — a bound on
// what a small local model holds together — describes a budget the run does not
// have. A 500-word authored scene is not a model risk, and refusing it made the
// only long-form verbatim payload shape unsubmittable. The min/target window
// checks stay in force for both shapes: they predict the run's own word-count
// verdict, which verbatim still applies to its authored text.
func segmentBudgetFindings(ref, model string, segments []scriptpkg.ScriptSegment, verbatim, submission bool) []string {
	if !isSmallLocalModel(model) {
		return nil
	}
	var out []string
	for _, segment := range segments {
		if submission && (segment.NoVoiceover || strings.EqualFold(strings.TrimSpace(segment.Kind), "intro")) {
			continue
		}
		target := segment.TargetWords
		if target < 60 {
			continue
		}
		id := strings.TrimSpace(segment.ID)
		if id == "" {
			id = "<unnamed>"
		}
		if segment.MinWords > 0 {
			ratio := float64(segment.MinWords) / float64(target)
			narrow := segment.MaxWords > 0 && segment.MaxWords-segment.MinWords < 25
			tight := ratio >= 0.80 || (target >= 120 && ratio >= 0.70)
			if submission {
				// Impossible bounds are owned by SEGMENT_BOUNDS_IMPOSSIBLE;
				// reporting them twice would make one defect look like two.
				impossible := segment.MinWords > target || (segment.MaxWords > 0 && segment.MaxWords < segment.MinWords)
				tight = !impossible && (ratio > 0.75 || narrow)
			}
			if tight || (!submission && narrow) {
				out = append(out, fmt.Sprintf("%s: SEGMENT_BOUNDS_TOO_TIGHT: segment %q target=%d min=%d max=%d (min=%.0f%% of target); leave at least a 30%% margin or omit min_words", ref, id, target, segment.MinWords, segment.MaxWords, ratio*100))
			}
		}
		if target > 220 && !verbatim {
			out = append(out, fmt.Sprintf("%s: SEGMENT_TARGET_TOO_LARGE: segment %q target=%d exceeds the small-model comfort ceiling 220", ref, id, target))
		}
	}
	return out
}

func isSmallLocalModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(m, "gemma") && (strings.Contains(m, "e2b") || strings.Contains(m, "e4b"))
}

func itemErrors(item *scriptpkg.GenerationItemV2, index int) []string {
	if item == nil {
		return nil
	}
	ref := strings.TrimSpace(item.ID)
	if ref == "" {
		ref = fmt.Sprintf("items[%d]", index)
	}
	var out []string

	// image_search_mode=disabled is the ONLY mode that switches the entity
	// image lane off: disabled means no provider query at all, so asking for
	// portrait images at the same time contradicts itself.
	//
	// explicit_only is deliberately NOT paired with entity_images.enabled here.
	// It restricts inferred CONTEXTUAL queries; the identity lane is a direct
	// operator request and stays on (entityImageLaneEnabled in
	// vidrush/media_resolver_image_segments.go, and the ITCLOSE-07 closeout).
	// Flagging that pair re-asserts the bug ITCLOSE-07 fixed and would push
	// callers to widen their contextual search just to silence the lint.
	extraction := item.MediaPlan.Extraction
	if strings.EqualFold(strings.TrimSpace(extraction.ImageSearchMode), media.ImageSearchModeDisabled) &&
		extraction.EntityImages.Enabled {
		out = append(out, ref+": IMAGE_SEARCH_DISABLED_WITH_ENTITY_IMAGES: media_plan.extraction.image_search_mode=disabled forbids every image search, but media_plan.extraction.entity_images.enabled=true requests portraits")
	}

	// audio.mode has one owner: item.audio. output.audio is the legacy
	// fallback and must not be populated at the same time; the builder prefers
	// item.audio, so a different value in output.audio is silently ignored.
	itemAudio := strings.TrimSpace(item.Audio.Mode)
	outputAudio := strings.TrimSpace(item.Output.Audio.Mode)
	if itemAudio != "" && outputAudio != "" {
		if strings.EqualFold(itemAudio, outputAudio) {
			out = append(out, ref+": AUDIO_MODE_CONFLICT: audio.mode is set twice (item.audio.mode and output.audio.mode); keep only item.audio")
		} else {
			out = append(out, ref+": AUDIO_MODE_CONFLICT: audio.mode disagrees (item.audio.mode="+itemAudio+", output.audio.mode="+outputAudio+"); item.audio is authoritative")
		}
	}

	// The runtime clamps an oversized phrase budget. A payload that asks for
	// more than the hard limit is silently rewritten, so reject it instead.
	if item.MaxPhraseOverlays > overlays.MaxPhraseOverlaysHardLimit {
		out = append(out, fmt.Sprintf("%s: PHRASE_BUDGET_CLAMPED: max_phrase_overlays=%d exceeds the runtime hard limit %d", ref, item.MaxPhraseOverlays, overlays.MaxPhraseOverlaysHardLimit))
	}

	// Two explicit owners for the per-scene image count. A planner cap that
	// disagrees with script_params.images_per_scene means one of the two
	// numbers is silently ignored.
	imagesPerScene := item.ScriptParams.ImagesPerScene
	plannerImages := item.MediaPlan.Planner.MaxImagesPerScene
	if imagesPerScene > 0 && plannerImages > 0 && imagesPerScene != plannerImages {
		out = append(out, fmt.Sprintf("%s: IMAGES_PER_SCENE_CONFLICT: script_params.images_per_scene=%d disagrees with media_plan.planner.max_images_per_scene=%d; keep one owner", ref, imagesPerScene, plannerImages))
	}

	// A clip-bound segment that says nothing about its narration inherits
	// script_params.segment_words, so a payload that intended an original-audio
	// cutaway (no_voiceover) silently grows a long voiceover over the footage.
	// The v1–v4 runs lost 5 segments per job this way (clip-originale-19..23).
	// Declaring the intent — no_voiceover, an explicit target_words, or the
	// source_text to narrate — is the caller's job; this gate refuses the
	// ambiguous shape before LLM/TTS/render spend anything.
	for _, segment := range item.ScriptParams.Segments {
		id := strings.TrimSpace(segment.ID)
		if id == "" {
			id = "<unnamed>"
		}
		if segment.TargetWords > 0 && segment.MinWords > segment.TargetWords {
			out = append(out, fmt.Sprintf("%s: SEGMENT_BOUNDS_IMPOSSIBLE: segment %q min_words=%d exceeds target_words=%d", ref, id, segment.MinWords, segment.TargetWords))
		}
		if segment.MinWords > 0 && segment.MaxWords > 0 && segment.MaxWords < segment.MinWords {
			out = append(out, fmt.Sprintf("%s: SEGMENT_BOUNDS_IMPOSSIBLE: segment %q max_words=%d is below min_words=%d", ref, id, segment.MaxWords, segment.MinWords))
		}
		if !strings.EqualFold(strings.TrimSpace(segment.Kind), "clip") || len(segment.ClipIDs) == 0 {
			continue
		}
		if segment.NoVoiceover || segment.TargetWords > 0 || strings.TrimSpace(segment.SourceText) != "" {
			continue
		}
		out = append(out, fmt.Sprintf("%s: CLIP_SEGMENT_VOICEOVER_UNDECLARED: segment %q binds clip_ids but declares neither no_voiceover=true nor an explicit target_words/source_text; it would inherit segment_words and narrate over the original clip audio", ref, id))
	}

	// Per-segment target words are explicit budgets. When every segment
	// carries one, their sum is the body target; a different run-level
	// target_words is a contradiction (the reduced canary payloads used to
	// say 1800 while their single segment said 60).
	if item.ScriptParams.TargetWords > 0 && len(item.ScriptParams.Segments) > 0 {
		sum := 0
		allExplicit := true
		for _, segment := range item.ScriptParams.Segments {
			if segment.TargetWords <= 0 {
				allExplicit = false
				break
			}
			sum += segment.TargetWords
		}
		if allExplicit && sum != item.ScriptParams.TargetWords {
			out = append(out, fmt.Sprintf("%s: TARGET_WORDS_MISMATCH: script_params.target_words=%d disagrees with the sum of segment target_words=%d", ref, item.ScriptParams.TargetWords, sum))
		}
	}

	// voiceover_group has two spellings. One non-empty value is the routing
	// key; two different values would make the group depend on which block a
	// consumer reads.
	itemGroup := strings.TrimSpace(item.ScriptParams.VoiceoverGroup)
	outputGroup := strings.TrimSpace(item.Output.VoiceoverGroup)
	if itemGroup != "" && outputGroup != "" && itemGroup != outputGroup {
		out = append(out, ref+": VOICEOVER_GROUP_CONFLICT: voiceover_group disagrees (script_params.voiceover_group="+itemGroup+", output.voiceover_group="+outputGroup+")")
	}

	return out
}
