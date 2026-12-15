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
	out = append(out, scriptOverlapAuthorizationErrors(env)...)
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
	out = append(out, scriptOverlapAuthorizationErrors(env)...)
	for i := range env.Items {
		item := &env.Items[i]
		out = append(out, itemErrors(item, i)...)
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		out = append(out, segmentBudgetFindings(ref, item.Model, item.ScriptParams.Segments, item.ScriptParams.SourceTextVerbatim, item.ScriptParams.AutoBeats, true)...)
		out = append(out, stockBindingErrors(item, ref)...)
		// The delivery-contract and media-mode contradictions are hard gates at
		// SUBMIT time only: the archive lint keeps historical payloads readable,
		// while a new job must not omit or contradict the contract it will be
		// judged against.
		out = append(out, durationContractErrors(ref, item.ScriptParams)...)
		out = append(out, editorialBudgetErrors(item, ref)...)
		out = append(out, subtitleFontErrors(item, ref)...)
		out = append(out, mediaModeImageErrors(item, ref)...)
		// Static entity-image contradictions must fail at SUBMIT, not after
		// LLM/TTS (ticket belen-stefano-postmortem/08). Coherence findings are
		// independent of `required`: required controls the missing-image
		// verdict, not whether the payload contradicts itself.
		out = append(out, entityImageSurfaceErrors(item, ref)...)
		out = append(out, requiredEntityImageSurfaceErrors(item, ref)...)
		out = append(out, introSegmentErrors(item, ref)...)
	}
	// The builder's clip-only fallback requires an artifact this payload never
	// asked anyone to produce; refuse it before TTS/render instead of after 25
	// minutes in PUBLISHING_DOCUMENTS (ticket 16, P0-3).
	out = append(out, sceneVisualSourceErrors(env)...)
	out = append(out, finalJobStockDiversityErrors(env)...)
	out = append(out, finalJobPhraseOnlyAmbiguityErrors(env)...)
	return out
}

// introSegmentErrors refuses an intro/hook declared as a regular
// script_params.segments entry bound to clips. The 2026-12-14 session burnt
// four jobs on `hook-01` in segments: with kind clip/narration the segment is
// not a protected fixed section, so COMPILING_AUDIO failed with "scene hook-01
// clip audio asset is missing" after script/TTS/render. The supported contract
// is items[0].intro with playback.audio_mode "original_clip" (or a
// no_voiceover cutaway carrying a valid audio_mode).
func introSegmentErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil {
		return nil
	}
	var out []string
	for i, seg := range item.ScriptParams.Segments {
		if len(seg.ClipIDs) == 0 || !isIntroOrHookSegment(seg) {
			continue
		}
		if seg.NoVoiceover && validCutawayAudioMode(seg.AudioMode) {
			continue
		}
		id := strings.TrimSpace(seg.ID)
		if id == "" {
			id = fmt.Sprintf("segments[%d]", i)
		}
		out = append(out, fmt.Sprintf(
			"%s: HOOK_SEGMENT_UNSUPPORTED: segment %q (kind=%q) binds clip_ids %v as a generated scene; COMPILING_AUDIO would fail with \"clip audio asset is missing\". Use items[0].intro with playback.audio_mode: \"original_clip\" (or set no_voiceover=true with audio_mode original_clip/silence)",
			ref, id, strings.TrimSpace(seg.Kind), seg.ClipIDs))
	}
	return out
}

func isIntroOrHookSegment(seg scriptpkg.ScriptSegment) bool {
	needle := strings.ToLower(strings.TrimSpace(seg.ID) + " " + strings.TrimSpace(seg.Kind))
	return strings.Contains(needle, "intro") || strings.Contains(needle, "hook")
}

func validCutawayAudioMode(mode scriptpkg.FixedPlaybackAudioMode) bool {
	switch mode {
	case "", scriptpkg.FixedPlaybackOriginalClip, scriptpkg.FixedPlaybackSilence:
		return true
	default:
		return false
	}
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
	out = append(out, sceneVisualSourceWarnings(env)...)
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
	out = append(out, segmentBudgetWarnings(ref, item.Model, item.ScriptParams.Segments, item.ScriptParams.SourceTextVerbatim, item.ScriptParams.AutoBeats)...)
	out = append(out, durationContractWarnings(ref, item.ScriptParams)...)
	out = append(out, mediaModeImageWarnings(ref, item)...)
	out = append(out, effectPerceptibilityWarnings(ref, item)...)
	return out
}

// effectPerceptibilityWarnings surfaces effect and grid combinations that are
// inside the contract but invisible at 1080p. It is the check whose absence
// shipped a 35-minute video with no visible scanlines (ticket 16, P2-7) and,
// later, three Rossella videos with sub-pixel glitch/chromatic/bloom
// (ticket effects-subs-plate-20261213/02).
func effectPerceptibilityWarnings(ref string, item *scriptpkg.GenerationItemV2) []string {
	var out []string
	for _, effect := range item.Output.Render.Effects {
		effective := effect
		if strings.TrimSpace(effect.Preset) != "" {
			if expanded, err := scriptpkg.ExpandEffectPreset(effect); err == nil {
				effective = expanded
			}
		}
		for _, warning := range scriptpkg.EffectPerceptibilityWarnings(effective) {
			out = append(out, ref+": "+warning)
		}
	}
	for _, warning := range scriptpkg.GridPerceptibilityWarnings(item.Output.Render.Grid) {
		out = append(out, ref+": "+warning)
	}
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
func segmentBudgetWarnings(ref, model string, segments []scriptpkg.ScriptSegment, verbatim, autoBeats bool) []string {
	return segmentBudgetFindings(ref, model, segments, verbatim, autoBeats, false)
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
func segmentBudgetFindings(ref, model string, segments []scriptpkg.ScriptSegment, verbatim, autoBeats, submission bool) []string {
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
				// Submission requires the same 30% margin at every target,
				// not only above 120 words: a 55/70 scene passed the old 0.75
				// band and then shortfalled at runtime (ticket 11).
				tight = !impossible && (ratio > 0.70 || narrow)
			}
			if tight || (!submission && narrow) {
				allowed := target * 70 / 100
				out = append(out, fmt.Sprintf("%s: SEGMENT_BOUNDS_TOO_TIGHT: segment %q target=%d min=%d max=%d (min=%.0f%% of target); leave at least a 30%% margin (min <= %d) or omit min_words", ref, id, target, segment.MinWords, segment.MaxWords, ratio*100, allowed))
			}
		}
		if target > 220 && !verbatim {
			if autoBeats {
				// auto_beats is the native long-form path: the generator plans
				// the same budget as consecutive beats, so the ceiling stops
				// being a refusal and becomes a plan the operator can read.
				// It is a warning (archive band only): the submission gate has
				// nothing to refuse once the generator can size the calls.
				if !submission {
					beats := scriptpkg.PlanBeats(target, scriptpkg.DefaultBeatWords)
					out = append(out, fmt.Sprintf("%s: BEATS_PLANNED: segment %q target=%d → %d beat(s) %v words via script_params.auto_beats; the generator calls the model once per beat and concatenates, so the video keeps its declared duration", ref, id, target, len(beats), beats))
				}
			} else {
				out = append(out, fmt.Sprintf("%s: SEGMENT_TARGET_TOO_LARGE: segment %q target=%d exceeds the small-model comfort ceiling 220. Do NOT shorten the requested video: use source_text_verbatim=true with prose already written, select a large/cloud model for the scene, or set script_params.auto_beats=true to generate %d beats of ~220 words each", ref, id, target, len(scriptpkg.PlanBeats(target, scriptpkg.DefaultBeatWords))))
			}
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

// durationContractErrors rejects a half-declared or inverted delivery contract.
// The bounds are optional for short dev payloads, but a payload that declares
// only one side, or min > max, cannot be checked at preflight and would pass as
// an unbounded run.
func durationContractErrors(ref string, spec scriptpkg.ScriptSpec) []string {
	var out []string
	if (spec.MinDurationMS > 0) != (spec.MaxDurationMS > 0) {
		out = append(out, fmt.Sprintf("%s: DURATION_CONTRACT_INCOMPLETE: min_duration_ms=%d and max_duration_ms=%d must be declared together", ref, spec.MinDurationMS, spec.MaxDurationMS))
	} else if spec.MinDurationMS > 0 && spec.MaxDurationMS > 0 && spec.MaxDurationMS < spec.MinDurationMS {
		out = append(out, fmt.Sprintf("%s: DURATION_CONTRACT_IMPOSSIBLE: max_duration_ms=%d is below min_duration_ms=%d", ref, spec.MaxDurationMS, spec.MinDurationMS))
	}
	if spec.MinTotalWords > 0 && spec.MaxTotalWords > 0 && spec.MaxTotalWords < spec.MinTotalWords {
		out = append(out, fmt.Sprintf("%s: TOTAL_WORDS_CONTRACT_IMPOSSIBLE: max_total_words=%d is below min_total_words=%d", ref, spec.MaxTotalWords, spec.MinTotalWords))
	}
	return out
}

// durationContractWarnings makes the optional delivery contract visible. A
// payload that gives narrated scenes editorial duration_ms windows but no
// min/max_duration_ms still passes preflight unrestricted: those windows are
// not audio, so the estimator can no longer turn them into a runtime. The
// 2026-12-06 v30 series shipped 25-30 minute files against a 35-50 minute
// requirement because nothing asked for the contract.
func durationContractWarnings(ref string, spec scriptpkg.ScriptSpec) []string {
	if spec.MinDurationMS > 0 || spec.MaxDurationMS > 0 {
		return nil
	}
	for _, segment := range spec.Segments {
		if segment.NoVoiceover || segment.DurationMS <= 0 {
			continue
		}
		return []string{fmt.Sprintf("%s: DURATION_CONTRACT_MISSING: narrated segment %q declares an editorial duration_ms window but the payload has no min_duration_ms/max_duration_ms; preflight cannot reject a delivery outside the requested runtime", ref, strings.TrimSpace(segment.ID))}
	}
	return nil
}

// subtitleFontErrors refuses a burn font the renderer cannot resolve. The
// renderer fails closed already, but only after voice, translation and TTS have
// been spent; naming the closed vocabulary here moves the failure to submit.
func subtitleFontErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil {
		return nil
	}
	subs := item.Output.Render.Subtitles
	if subs == nil || (!subs.Enabled && !strings.EqualFold(strings.TrimSpace(subs.Mode), "burn")) || subs.Style == nil {
		return nil
	}
	font := strings.TrimSpace(subs.Style.Font)
	if font == "" || scriptpkg.IsBurnableSubtitleFont(font) {
		return nil
	}
	return []string{fmt.Sprintf("%s: SUBTITLE_FONT_NOT_BURNABLE: output.render.subtitles.style.font=%q cannot be resolved to a shipped font asset; use one of: %s", ref, font, strings.Join(scriptpkg.BurnableSubtitleFontFamilies, ", "))}
}

// mediaModeBlocksSceneImages reports the two media modes whose scene visual is
// owned by stock or by the caller's clips. Generic generated imagery is not an
// available lane in either mode.
func mediaModeBlocksSceneImages(mode scriptpkg.MediaMode) bool {
	switch scriptpkg.MediaMode(strings.ToLower(strings.TrimSpace(string(mode)))) {
	case scriptpkg.MediaModeStockOnly, scriptpkg.MediaModeClipOnly:
		return true
	default:
		return false
	}
}

// explicitSceneImageRequest is the combination that promises generic per-scene
// images: the image postprocessor is ON and the planner budget is positive.
// The overlay category alone is not enough (it also governs entity images).
func explicitSceneImageRequest(item *scriptpkg.GenerationItemV2) bool {
	return item != nil && item.Output.GenerateSceneImages == scriptpkg.ToggleEnabled && item.ScriptParams.ImagesPerScene > 0
}

// mediaModeImageErrors fails closed when the payload explicitly asks for
// generic scene images in a mode that cannot acquire them. The silent version
// of this combination produced entity-only plans that looked complete.
func mediaModeImageErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil || !mediaModeBlocksSceneImages(item.MediaMode) || !explicitSceneImageRequest(item) {
		return nil
	}
	return []string{fmt.Sprintf("%s: IMAGES_UNAVAILABLE_IN_MEDIA_MODE: media_mode=%s disables generic scene images, but output.generate_scene_images=enabled and script_params.images_per_scene=%d request them; entity images remain available through media_plan.extraction.entity_images", ref, strings.TrimSpace(string(item.MediaMode)), item.ScriptParams.ImagesPerScene)}
}

// mediaModeImageWarnings makes the entity-only outcome visible when the payload
// enables image overlays in a stock/clip mode without an explicit generic-image
// request. The 2026-12-06 Albano/Romina payload armed images+12 and received
// only entity portraits with no warning.
func mediaModeImageWarnings(ref string, item *scriptpkg.GenerationItemV2) []string {
	if item == nil || !mediaModeBlocksSceneImages(item.MediaMode) || explicitSceneImageRequest(item) {
		return nil
	}
	imagesRequested := item.OverlayCategories[scriptpkg.OverlayCategoryImages] == scriptpkg.ToggleEnabled ||
		item.MaxImageOverlays > 0 || item.ScriptParams.ImagesPerScene > 0
	if !imagesRequested {
		return nil
	}
	return []string{fmt.Sprintf("%s: IMAGES_ENTITY_ONLY_IN_MEDIA_MODE: media_mode=%s does not acquire generic scene images; only entity images from media_plan.extraction.entity_images can appear. Disable overlay_categories.images or remove the image budget if that is not intended", ref, strings.TrimSpace(string(item.MediaMode)))}
}

// scriptOverlapAuthorizationErrors enforces the audit proof for an explicit
// duplicate-overlap override. Decode/Validate already rejects an unproven
// override; this defensive check keeps payloadcheck and preflight on the same
// verdict for manually constructed envelopes.
func scriptOverlapAuthorizationErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	if err := scriptpkg.ValidateScriptOverlapAuthorization(env.AllowScriptOverlap, env.ScriptOverlapAuthorization); err != nil {
		return []string{err.Error()}
	}
	return nil
}
