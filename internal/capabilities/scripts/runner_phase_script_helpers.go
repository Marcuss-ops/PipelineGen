package scriptgeneration

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// buildSceneAnalysisInputs locates each body scene verbatim in the transcript
// so the Rust worker can verify slice identity. Offsets stay nil when the
// scene text is not found exactly once (repeated text => nil, local-only).
func buildSceneAnalysisInputs(transcript string, scenes []contract.Scene, req contract.GenerateRequest) []scriptpkg.SceneAnalysisInput {
	out := make([]scriptpkg.SceneAnalysisInput, 0, len(scenes))
	for _, scene := range scenes {
		if !scene.ExecutionMode.CountsTowardBodyWordBudget() {
			continue
		}
		text := strings.TrimSpace(scene.Text[req.SourceLanguage])
		if text == "" {
			continue
		}
		topic := scene.ID
		for _, spec := range req.ScriptParams.Segments {
			if spec.ID != "" && spec.ID == scene.ID && strings.TrimSpace(spec.Topic) != "" {
				topic = spec.Topic
				break
			}
		}
		in := scriptpkg.SceneAnalysisInput{SceneID: scene.ID, Text: text}
		t := strings.TrimSpace(topic)
		if t != "" {
			in.Topic = &t
		}
		// Verbatim single-occurrence locate; repeated text => nil offsets.
		if first := strings.Index(transcript, text); first >= 0 && strings.Count(transcript, text) == 1 {
			s, e := first, first+len(text)
			if e <= len(transcript) {
				in.StartByte, in.EndByte = &s, &e
			}
		}
		out = append(out, in)
	}
	return out
}

// buildEditorialManifest seals the per-scene products into editorial.v1 with
// a full fingerprint over everything influencing the result. Uncertified
// worker output still produces a manifest with Certified=false, never a
// fabricated certified one.
func buildEditorialManifest(req contract.GenerateRequest, inputs []scriptpkg.SceneAnalysisInput, res scriptpkg.PhraseImpactResult) *scriptpkg.EditorialManifest {
	ids := make([]string, len(inputs))
	texts := make([]string, len(inputs))
	topics := make([]string, len(inputs))
	offsets := make([][2]int64, len(inputs))
	for i, in := range inputs {
		ids[i] = in.SceneID
		texts[i] = in.Text
		if in.Topic != nil {
			topics[i] = *in.Topic
		}
		if in.StartByte != nil && in.EndByte != nil {
			offsets[i] = [2]int64{int64(*in.StartByte), int64(*in.EndByte)}
		} else {
			offsets[i] = [2]int64{-1, -1}
		}
	}
	scenes := make([]scriptpkg.EditorialScene, 0, len(res.SceneHighlights))
	for _, h := range res.SceneHighlights {
		var bullets []scriptpkg.EditorialSceneBullet
		var title *string
		if !req.DisableEditorialOverlays {
			bullets = make([]scriptpkg.EditorialSceneBullet, len(h.Bullets))
			for i, b := range h.Bullets {
				bullets[i] = scriptpkg.EditorialSceneBullet(b)
			}
			title = h.Title
		}
		hl := make([]scriptpkg.EditorialHighlight, len(h.Highlights))
		for i, s := range h.Highlights {
			hl[i] = scriptpkg.EditorialHighlight(s)
		}
		scenes = append(scenes, scriptpkg.EditorialScene{
			SceneID: h.SceneID, Title: title, TitleStatus: h.TitleStatus,
			TitleSource: h.TitleSource, Bullets: bullets, Highlights: hl,
			ChartValues: append([]string(nil), h.ChartValues...), GloballyIndexed: h.GloballyIndexed,
		})
	}
	fpIn := scriptpkg.EditorialFingerprintInput{
		Transcript:       strings.TrimSpace(res.Summary) + "\n" + strings.Join(texts, "\n\n"),
		SceneIDs:         ids,
		SceneTexts:       texts,
		SceneOffsets:     offsets,
		SceneTopics:      topics,
		Language:         string(req.SourceLanguage),
		ProfileVersion:   "highlights.v1",
		RankingWeights:   map[string]float64{"semantic": 1.0, "lexical": 1.0, "scene": 0.2, "evidence": 1.0},
		TokenizerVersion: "rust-splitter.v1",
		EmbeddingModel:   "lexical",
		EmbeddingVersion: "v1",
		AlgorithmVersion: "phrase-impact.scene-highlights.v1",
		SceneProducts:    scenes,
	}
	fp, err := scriptpkg.ComputeEditorialFingerprint(fpIn)
	if err != nil {
		return nil
	}
	m := &scriptpkg.EditorialManifest{
		SchemaVersion: scriptpkg.EditorialManifestVersion, SourceLanguage: string(req.SourceLanguage),
		ProfileVersion: "highlights.v1", Scenes: scenes,
		Certified:   res.SceneHighlightsCertified,
		Fingerprint: fp,
	}
	if err := m.Validate(); err != nil {
		m.Certified = false
	}
	return m
}

// The narration word floor lives in the kernel (script.MinimumClipSceneWords)
// so the ingress, `velox preflight` and this runner can never disagree about
// it. Clip-backed narrator intros and no_voiceover cutaways are exempted by
// script.NarrationFloorForScene; the former constant was the drift that let a
// ten-word narration pass every static check and die here after scheduling.

// outputFromScenes builds the single durable BODY narration projection from
// the ordered scene list. The requested source language wins; a first
// available language is only a compatibility fallback for older test
// generators. Protected fixed-media scenes are deliberately excluded: their
// DisplayText/text belongs to the timeline/document surface, never to the
// generated BODY word budget or minimum-word gate.
func outputFromScenes(scenes []contract.Scene, language contract.Language) contract.GenerateOutput {
	parts := make([]string, 0, len(scenes))
	fallbackUsed := false
	for _, scene := range scenes {
		if !scene.ExecutionMode.CountsTowardBodyWordBudget() {
			continue
		}
		text := strings.TrimSpace(scene.Text[language])
		if text == "" {
			// Deterministic fallback: pick lexicographically smallest lang key
			// instead of random Go map iteration, so output is stable across runs.
			bestLang := ""
			for l, candidate := range scene.Text {
				if strings.TrimSpace(candidate) == "" {
					continue
				}
				if bestLang == "" || string(l) < bestLang {
					bestLang = string(l)
					text = strings.TrimSpace(candidate)
				}
			}
			if text != "" {
				fallbackUsed = true
			}
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	text := strings.Join(parts, "\n\n")
	return contract.GenerateOutput{
		Text:                       text,
		WordCount:                  len(strings.Fields(text)),
		SourceLanguageFallbackUsed: fallbackUsed,
	}
}

// bindExplicitClipSceneText preserves the caller's one-clip/one-scene
// contract. When a clips source supplies explicit SCENE N lines, the model
// may embellish each line but it must not collapse all narration into scene 1
// or leave later clip scenes empty. The binding is intentionally limited to
// the explicit marker format so free-form source text keeps its existing
// generation behavior.
func bindExplicitClipSceneText(req contract.GenerateRequest, scenes []contract.Scene) {
	if req.Source.Type != SourceClips || len(req.Source.ClipIDs) == 0 || len(scenes) != len(req.Source.ClipIDs) {
		return
	}
	lines := make([]string, 0, len(scenes))
	for _, line := range strings.Split(req.Source.SourceText, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 8 || !strings.EqualFold(line[:5], "scene") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon < 0 || strings.TrimSpace(line[colon+1:]) == "" {
			return
		}
		lines = append(lines, strings.TrimSpace(line[colon+1:]))
	}
	if len(lines) != len(scenes) {
		return
	}
	for i := range scenes {
		if scenes[i].Text == nil {
			scenes[i].Text = make(map[contract.Language]string)
		}
		// The per-clip source line is evidence/instructions, not the final
		// narration. Preserve a non-empty model answer; only use the supplied
		// line as a recovery value when generation left the scene empty.
		if strings.TrimSpace(scenes[i].Text[req.SourceLanguage]) == "" {
			scenes[i].Text[req.SourceLanguage] = lines[i]
		}
	}
}

// hasExplicitSceneMarkers returns true when sourceText contains "SCENE N:"
// markers that bindExplicitClipSceneText would use for post-generation
// rebinding. Streaming must be disabled when markers are present because
// scene text emitted scene-by-scene could be overwritten by the bind step.
func hasExplicitSceneMarkers(sourceText string) bool {
	for _, line := range strings.Split(sourceText, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 8 || !strings.EqualFold(line[:5], "scene") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon >= 0 && strings.TrimSpace(line[colon+1:]) != "" {
			return true
		}
	}
	return false
}

// SceneStreamingEligibility determines whether a SourceClips request can
// safely use per-scene streaming (SceneTextReady fired scene-by-scene as
// each scene's text becomes final) instead of the barrier batch path.
//
// Streaming is safe when NO post-generation mutation will change scene
// text — the bindExplicitClipSceneText step is the only mutation, and it
// fires ONLY when SCENE N: markers are present in the source text. When
// markers are absent, the source text is already the definitive text OR
// the LLM generates fresh text from clip evidence alone.
//
// Eligibility conditions:
//
//  1. Source is SourceClips with at least 1 ClipID
//  2. Source text has NO explicit "SCENE N:" markers
//  3. Optional extra safety: ScriptParams.Segments are present (1:1 stable
//     clip→scene mapping); when absent the generator will emit a scene per
//     clip anyway, but explicit segments make the contract explicit.
//
// The "SCENE N:" marker check is the canonical signal: if present,
// bindExplicitClipSceneText WILL fire and could overwrite already-emitted
// scene text, corrupting downstream consumers (NLP, TTS, render) that
// already started on stale text.
func SceneStreamingEligibility(req contract.GenerateRequest) bool {
	if req.Source.Type != SourceClips || len(req.Source.ClipIDs) == 0 {
		return false
	}
	// SCENE N: markers → bindExplicitClipSceneText will fire → NOT streamable.
	if hasExplicitSceneMarkers(req.Source.SourceText) {
		return false
	}
	// Explicit Segments with 1:1 clip mapping strengthen the safe streaming
	// contract but are not mandatory: without them the generator still emits
	// one scene per clip. The marker check alone is the safety gate.
	return true
}

// validateMinimumGeneratedOutput only rejects empty narration. Target_words
// and min_words remain generation guidance and never block a completed script.
func validateMinimumGeneratedOutput(req contract.GenerateRequest, output contract.GenerateOutput) error {
	actual := len(strings.Fields(strings.TrimSpace(output.Text)))
	if actual == 0 {
		return fmt.Errorf("%w: generated narration is empty", ErrEmptyGeneratedText)
	}
	return nil
}

func contaminatedClipNarration(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	for _, marker := range []string{"clip description:", "write a new", "do not copy the description", "source text:"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func (r *Runner) runNormalizePhase(ctx context.Context, runID string, exec ExecutionContext, resumeIdx int) bool {
	// ── Stage 1: Normalize ──────────────────────────────────────
	normalizeStep, startErr := r.startExecutionStep(ctx, exec, "NORMALIZE", "script")
	if startErr != nil {
		r.failRunWithRetry(ctx, runID, StageNormalizing, startErr)
		return false
	}
	if stageSkipped(resumeIdx, StageNormalizing) {
		r.log.Info("skipping completed stage", zap.String("stage", string(StageNormalizing)))
	} else {
		r.log.Info("stage complete", zap.String("run_id", runID), zap.String("stage", string(StageNormalizing)))
	}
	if stageSkipped(resumeIdx, StageNormalizing) {
		if err := r.skipExecutionStep(ctx, exec, normalizeStep); err != nil {
			r.failRunWithRetry(ctx, runID, StageNormalizing, err)
			return false
		}
	} else if err := r.completeExecutionStep(ctx, exec, normalizeStep); err != nil {
		if stepErr := r.failExecutionStep(ctx, exec, normalizeStep, err); stepErr != nil {
			r.log.Warn("failed to record execution step failure", zap.String("step", normalizeStep.Name), zap.Error(stepErr))
		}
		r.failRunWithRetry(ctx, runID, StageNormalizing, err)
		return false
	}

	return true
}

const maxSceneTextRepairAttempts = 2

// sceneWordBudget resolves the canonical word budget for one clip-backed scene.
// The bool is false for the exempt contracts (authored intro copy and
// no_voiceover cutaways); those scenes have no narration budget.
func sceneWordBudget(req contract.GenerateRequest, scene contract.Scene) (scriptpkg.WordBudget, bool) {
	return scriptpkg.NarrationBudgetForScene(req.ScriptParams.Segments, scene.ID, scriptpkg.SegmentWordsTolerancePercent)
}

// clipSceneTextClean reports whether a generated scene text is free of the
// structural defects the verdict always blocks: empty output, contaminated
// prompt residue, and the literal scene label. The word floor is a separate
// check so a clean-but-short text can be repaired rather than failed.
func clipSceneTextClean(text string, index int) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || contaminatedClipNarration(trimmed) {
		return false
	}
	lower := strings.ToLower(trimmed)
	return lower != fmt.Sprintf("scene %d", index+1) && lower != "the"
}

// clipSceneRepairImproves keeps the best valid candidate in EITHER direction.
// A repair is applied only when it is structurally clean, carries every
// declared fact, and is closer to the explicit [min, max] range than the
// current text. The old longer-is-always-better rule could never accept a
// compression: a 90-word draft against max_words 85 was rejected, then the
// "improved" 95-word candidate won and the scene still failed.
func clipSceneRepairImproves(current, candidate string, index int, budget scriptpkg.WordBudget, requiredFacts []string) bool {
	if !clipSceneTextClean(candidate, index) {
		return false
	}
	if len(scriptpkg.MissingRequiredFacts(candidate, requiredFacts)) > 0 {
		return false
	}
	currentDistance := clipWordBudgetDistance(scriptpkg.WordCount(current), budget)
	candidateDistance := clipWordBudgetDistance(scriptpkg.WordCount(candidate), budget)
	if !clipSceneTextClean(current, index) {
		return candidateDistance <= currentDistance
	}
	if candidateDistance != currentDistance {
		return candidateDistance < currentDistance
	}
	// Same distance: only a tie inside the range keeps the current text. Two
	// candidates on the same side of a bound prefer the direction of travel
	// (longer while short, shorter while long) so repeated attempts converge.
	if candidateDistance == 0 {
		return false
	}
	currentWords, candidateWords := scriptpkg.WordCount(current), scriptpkg.WordCount(candidate)
	if scriptpkg.WordCount(current) < budget.HardMin {
		return candidateWords > currentWords
	}
	return candidateWords < currentWords
}

// clipWordBudgetDistance measures how far a word count is from the accepted
// interval: zero inside [HardMin, Max], the shortfall below, the excess above.
func clipWordBudgetDistance(words int, budget scriptpkg.WordBudget) int {
	if words < budget.HardMin {
		return budget.HardMin - words
	}
	if budget.Max > 0 && words > budget.Max {
		return words - budget.Max
	}
	return 0
}

// repairShortClipScenes expands only the clip-backed scenes that fell below
// their tolerated narration floor. It runs before validation so the validator
// remains a pure, deterministic verdict; a generator without RepairSceneText
// keeps the historical fail-closed behavior. Text already inside the tolerance
// is accepted without a repair. The returned map records the attempts spent
// per scene so the terminal error can name them.
func (r *Runner) repairShortClipScenes(ctx context.Context, runID string, req contract.GenerateRequest, scenes []contract.Scene, hb *stageHeartbeat) map[string]int {
	if r == nil || req.Source.Type != SourceClips || req.ScriptParams.SourceTextVerbatim {
		return nil
	}
	repairer, ok := r.textGen.(SceneTextRepairer)
	boundsRepairer, boundsOK := r.textGen.(SceneTextBoundsRepairer)
	if !ok && !boundsOK {
		return nil
	}
	attempts := make(map[string]int)
	for i := range scenes {
		if !clipSceneNeedsRepair(scenes[i], req, i) {
			continue
		}
		budget, budgeted := sceneWordBudget(req, scenes[i])
		// Repair keeps aiming at the caller's requested minimum; only the final
		// verdict is relaxed to the tolerated floor.
		minimumWords := budget.RequestedMin
		if !budgeted || minimumWords <= 0 {
			minimumWords = 1
		}
		requiredFacts := sceneRequiredFacts(req, scenes[i])
		currentText := strings.TrimSpace(scenes[i].Text[req.SourceLanguage])
		wordsBefore := scriptpkg.WordCount(currentText)
		if hb != nil {
			hb.setOp("repair_clip_scene_text")
		}
		for attempt := 1; attempt <= maxSceneTextRepairAttempts; attempt++ {
			attempts[scenes[i].ID] = attempt
			var repaired contract.Scene
			var err error
			if boundsOK {
				repaired, err = boundsRepairer.RepairSceneTextWithinBounds(ctx, req, scenes[i], minimumWords, budget.Max, requiredFacts, attempt)
			} else {
				repaired, err = repairer.RepairSceneText(ctx, req, scenes[i], minimumWords, attempt)
			}
			if err != nil {
				if r.log != nil {
					r.log.Warn("scene text repair failed",
						zap.String("run_id", runID),
						zap.String("scene_id", scenes[i].ID),
						zap.Int("attempt", attempt),
						zap.Error(err))
				}
				continue
			}
			repairedText := strings.TrimSpace(repaired.Text[req.SourceLanguage])
			if !clipSceneRepairImproves(currentText, repairedText, i, budget, requiredFacts) {
				// Defensive restore: a repairer that aliases the scene's text map
				// must not smuggle a discarded candidate into the final verdict.
				if scenes[i].Text != nil {
					scenes[i].Text[req.SourceLanguage] = currentText
				}
				if r.log != nil {
					r.log.Info("scene text repair discarded",
						zap.String("run_id", runID),
						zap.String("scene_id", scenes[i].ID),
						zap.Int("attempt", attempt),
						zap.Int("words_before", wordsBefore),
						zap.Int("candidate_words", scriptpkg.WordCount(repairedText)),
						zap.String("reason", "worse distance, missing fact, or structurally invalid"))
				}
				continue
			}
			if scenes[i].Text == nil {
				scenes[i].Text = make(map[Language]string)
			}
			scenes[i].Text[req.SourceLanguage] = repairedText
			currentText = repairedText
			wordsAfter := scriptpkg.WordCount(repairedText)
			if r.log != nil {
				r.log.Info("scene text repair applied",
					zap.String("run_id", runID),
					zap.String("scene_id", scenes[i].ID),
					zap.Int("attempt", attempt),
					zap.Int("words_before", wordsBefore),
					zap.Int("words_after", wordsAfter),
					zap.Int("target_words", budget.Target),
					zap.Int("requested_min_words", budget.RequestedMin),
					zap.Int("effective_min_words", budget.HardMin),
					zap.Float64("deviation_percent", scriptpkg.WordDeviationPercent(wordsAfter, budget.Target)),
					zap.Float64("tolerance_percent", scriptpkg.SegmentWordsTolerancePercent),
					zap.String("word_budget_policy", "segment_words_tolerance"))
			}
			if !clipSceneNeedsRepair(scenes[i], req, i) {
				break
			}
		}
	}
	return attempts
}

func clipSceneNeedsRepair(scene contract.Scene, req contract.GenerateRequest, index int) bool {
	if scene.NativeClip || scene.ExecutionMode.IsFixedMedia() {
		return false
	}
	text := strings.TrimSpace(scene.Text[req.SourceLanguage])
	if !clipSceneTextClean(text, index) {
		return true
	}
	if len(scriptpkg.MissingRequiredFacts(text, sceneRequiredFacts(req, scene))) > 0 {
		return true
	}
	budget, budgeted := sceneWordBudget(req, scene)
	if !budgeted {
		return false
	}
	words := scriptpkg.WordCount(text)
	return words < budget.HardMin || (budget.Max > 0 && words > budget.Max)
}

// sceneRequiredFacts resolves the declared anchors for one scene by id. A
// scene without a matching segment owns no anchors.
func sceneRequiredFacts(req contract.GenerateRequest, scene contract.Scene) []string {
	id := strings.TrimSpace(scene.ID)
	for _, segment := range req.ScriptParams.Segments {
		if id != "" && strings.TrimSpace(segment.ID) == id {
			// Both accepted spellings are anchors: required_anchors was
			// decoded but enforced by no one before Anchors().
			return segment.Anchors()
		}
	}
	return nil
}

// clipSceneValidationError is the pure verdict for one clip-backed scene. The
// caller keeps failure persistence at the execution-step boundary; tests can
// pin the stable code and repair attempts without a repository. Both declared
// bounds are hard: an explicit min_words is exact, an explicit max_words is a
// ceiling, and the percentage tolerance applies only to a bare target_words.
// The verdict runs BEFORE TTS, so an out-of-range draft never reaches the
// scene_ready wait or the voiceover phase.
func clipSceneValidationError(scene contract.Scene, req contract.GenerateRequest, index int, attempts map[string]int) error {
	if scene.NativeClip || scene.ExecutionMode.IsFixedMedia() {
		return nil
	}
	text := strings.TrimSpace(scene.Text[req.SourceLanguage])
	words := scriptpkg.WordCount(text)
	budget, budgeted := sceneWordBudget(req, scene)
	minimumWords := 1
	maxWords := 0
	target, requestedMin := 0, 0
	if req.ScriptParams.SourceTextVerbatim {
		minimumWords = scriptpkg.NarrationFloorForScene(req.ScriptParams.Segments, scene.ID)
	} else if budgeted {
		target, requestedMin = budget.Target, budget.RequestedMin
		minimumWords = budget.HardMin
		maxWords = budget.Max
		if minimumWords < 1 {
			minimumWords = 1
		}
	}
	lower := strings.ToLower(text)
	short := text == "" || words < minimumWords
	// A scene inside the canonical bounded shortfall is complete. The segment
	// gate already accepted it (segment_validation_rules.go); without the same
	// rule here a 118-word scene against a 120-word floor burned the run
	// (ticket 03, 2026-12-13, three consecutive submits).
	if short && budgeted && !req.ScriptParams.SourceTextVerbatim &&
		scriptpkg.LengthDeficitWithinTolerance(minimumWords, words) {
		short = false
	}
	tooLong := maxWords > 0 && words > maxWords
	literalPlaceholder := lower == fmt.Sprintf("scene %d", index+1) || lower == "the"
	contaminated := contaminatedClipNarration(text)
	missingFacts := scriptpkg.MissingRequiredFacts(text, sceneRequiredFacts(req, scene))
	if !short && !tooLong && !literalPlaceholder && !contaminated && len(missingFacts) == 0 {
		return nil
	}
	code := "SCRIPT_SCENE_TEXT_INVALID"
	if contaminated {
		code = "SCRIPT_SCENE_TEXT_CONTAMINATED"
	} else if len(missingFacts) > 0 {
		code = "SCRIPT_SCENE_TEXT_MISSING_FACTS"
	}
	deficit := minimumWords - words
	if deficit < 0 {
		deficit = 0
	}
	cause := fmt.Errorf("%s: scene=%d words=%d deficit_words=%d target=%d requested_minimum=%d effective_minimum=%d explicit_maximum=%d missing_facts=%q placeholder=%t",
		code, index, words, deficit, target, requestedMin, minimumWords, maxWords, missingFacts, literalPlaceholder)
	if attempts != nil {
		if repaired := attempts[scene.ID]; repaired > 0 {
			cause = fmt.Errorf("%w repair_attempts=%d", cause, repaired)
		}
	}
	// A length-only miss may succeed on a fresh generation, so it must schedule
	// the retries the run declares instead of closing at attempt 1/3. Structural
	// defects (facts, placeholder, contamination) are deterministic: they keep
	// failing the run immediately.
	if (short || tooLong) && !literalPlaceholder && !contaminated && len(missingFacts) == 0 {
		return &retry.TransientInfrastructureError{Err: cause}
	}
	return cause
}

// validateClipSceneOutput contains the source-specific safety checks for
// clip-backed narration. It keeps runSceneTextPhase focused on generation and
// leaves failure persistence at the same execution-step boundary.
func (r *Runner) validateClipSceneOutput(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, scriptStep ExecutionStep, scenes []contract.Scene) bool {
	return r.validateClipSceneOutputWithAttempts(ctx, runID, req, exec, scriptStep, scenes, nil)
}

func (r *Runner) validateClipSceneOutputWithAttempts(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, scriptStep ExecutionStep, scenes []contract.Scene, attempts map[string]int) bool {
	for i, scene := range scenes {
		cause := clipSceneValidationError(scene, req, i, attempts)
		if cause == nil {
			continue
		}
		if stepErr := r.failExecutionStep(ctx, exec, scriptStep, cause); stepErr != nil {
			r.log.Warn("failed to record execution step failure", zap.String("step", scriptStep.Name), zap.Error(stepErr))
		}
		r.failRunWithRetry(ctx, runID, StageGeneratingSceneText, cause)
		return false
	}
	return true
}
