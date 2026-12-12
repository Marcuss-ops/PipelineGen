// Package scriptgeneration — scene-text generation path selection, batch/streaming
// dispatch and the Phrase Impact enrichment pass.
// Verbatim sibling split of runner_phase_script.go per the 600-LOC split wave;
// behaviour unchanged (same package, same types, same call sites).
package scriptgeneration

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	semantic "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

// ── Scene-text generation path selection + dispatch ────────────────
type sceneTextGenerationPath struct {
	streamable                   bool
	topologyNeedsMaterialization bool
	ready                        *sceneReadyCoordinator
}

func (r *Runner) prepareSceneTextGeneration(ctx context.Context, runID string, req contract.GenerateRequest, routing scriptpkg.ArtifactRoutingContext, exec ExecutionContext) sceneTextGenerationPath {
	path := sceneTextGenerationPath{
		streamable:                   SceneStreamingEligibility(req),
		topologyNeedsMaterialization: req.ScriptParams.SegmentWords > 0 && !req.ScriptParams.SingleScene && len(req.ScriptParams.Segments) == 0,
	}
	// ORCH-07: stock bindings no longer force the batch path. The streaming
	// emit applies the binding to each scene before it is committed and
	// submitted to the SceneTextReady coordinator, so the coordinator can
	// never observe a stock-bound scene with Stock == nil.
	if len(req.MediaPlan.Extraction.ImportantPhrases) > 0 && !importantPhraseHintOwnersAvailable(req) {
		path.streamable = false
		path.topologyNeedsMaterialization = true
	}
	// Fixed intro/outro sections are NOT a streaming gate: applyFixedSections
	// injects them as pure post-processing AFTER ready.wait joins the per-scene
	// downstream (translation/TTS/NLP), so generated scenes stream unchanged and
	// the fixed sections never reach the scene-ready coordinator.
	if req.ScriptParams.SourceTextVerbatim {
		return path
	}
	streamEligible := !path.topologyNeedsMaterialization && (req.Source.Type != SourceClips || path.streamable)
	if streamEligible {
		if _, ok := r.textGen.(SceneTextStreamer); ok {
			path.ready = newSceneReadyCoordinator(ctx, r, runID, req, routing, exec)
		}
	}
	return path
}

func (r *Runner) generateSceneText(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, path sceneTextGenerationPath) ([]contract.Scene, scriptpkg.SourceTrace, bool, error) {
	if req.ScriptParams.SourceTextVerbatim {
		scenes, err := materializeVerbatimSourceTextScenes(req)
		return scenes, scriptpkg.SourceTrace{}, false, err
	}

	streamEligible := !path.topologyNeedsMaterialization && (req.Source.Type != SourceClips || path.streamable)
	if streamer, ok := r.textGen.(SceneTextTraceStreamer); ok && streamEligible {
		scenes, trace, err := r.generateSceneTextStreamingWithTrace(ctx, runID, req, exec, streamer, path.ready)
		return scenes, trace, true, err
	}
	if streamer, ok := r.textGen.(SceneTextStreamer); ok && streamEligible {
		scenes, err := r.generateSceneTextStreaming(ctx, runID, req, exec, streamer, path.ready)
		return scenes, scriptpkg.SourceTrace{}, true, err
	}
	// I2 (bounded in-phase retry): the batch branches publish nothing before
	// they return, so replaying them is side-effect free. ONLY typed-transient
	// infrastructure errors (transport failure, 502/503/504 — marked by the
	// Ollama client) get one extra attempt; validation, certification and
	// context-cancellation errors fail closed on the first attempt. Streaming
	// branches are excluded: they commit incrementally and replaying them
	// could duplicate downstream work.
	if traced, ok := r.textGen.(SceneTextTraceGenerator); ok {
		out, err := retry.DoWithValue(ctx, func() (sceneTextBatchResult, error) {
			scenes, trace, err := traced.GenerateSceneTextWithTrace(ctx, req)
			return sceneTextBatchResult{scenes: scenes, trace: trace}, err
		}, sceneTextRetryOptions())
		return out.scenes, out.trace, false, err
	}
	out, err := retry.DoWithValue(ctx, func() (sceneTextBatchResult, error) {
		scenes, err := r.textGen.GenerateSceneText(ctx, req)
		return sceneTextBatchResult{scenes: scenes}, err
	}, sceneTextRetryOptions())
	return out.scenes, out.trace, false, err
}

// sceneTextBatchResult carries the batch generate tuple through the retry engine.
type sceneTextBatchResult struct {
	scenes []contract.Scene
	trace  scriptpkg.SourceTrace
}

// phraseImpactEnrichment is the value-only Phrase Impact product computed
// off the critical path (P1-C). It never mutates the result; the caller
// applies the returned fields serially after the parallel join.
type phraseImpactEnrichment struct {
	summary         string
	bullets         []string
	heavy           []scriptpkg.ImportantSentence
	chapterManifest *scriptpkg.ChapterManifest
	highlights      []scriptpkg.SceneHighlight
	editorial       *scriptpkg.EditorialManifest
	timings         []PhraseImpactTimings
	// Semantic planner views from the same worker batch. They are optional
	// products: a worker without the consolidation projection leaves them nil.
	consolidation  *contract.SemanticVisualConsolidation
	productionPlan *contract.SemanticProductionPlan
	searchFeedback *contract.SemanticSearchFeedback
}

// adoptSemanticPlannerView records the consolidated view, its executable plan
// and the planner-owned feedback. The projection (budget overrides, caller
// media searches, withheld-plan logging) lives with the plan in
// semanticplan.BuildPlannerView; this seam only carries the run logger and
// copies the result onto the enrichment.
func (r *Runner) adoptSemanticPlannerView(out *phraseImpactEnrichment, result *ScriptSemanticResult, req contract.GenerateRequest) {
	if r == nil || out == nil {
		return
	}
	view := semanticplan.BuildPlannerView(result, req, r.log)
	out.consolidation = view.Consolidation
	out.productionPlan = view.Plan
	out.searchFeedback = view.Feedback
}

// maxVerbatimEditorialTranscriptRunes bounds the semantic/editorial batch for
// an authored verbatim script. The batch is needed for the automatic editorial
// titles/bullets, but a long narration can exceed the local embedder's request
// window; above this bound the historical "preserve only" behaviour is kept.
const maxVerbatimEditorialTranscriptRunes = 12000

// shouldComputeEditorialEnrichment decides whether the optional semantic batch
// runs. A verbatim source is never rewritten, but it still needs the editorial
// projection when the caller asked for automatic titles/bullets. The old guard
// skipped the batch unconditionally, so a verbatim payload with editorial
// overlays enabled reached the planner without an `editorial` section and the
// whole plan failed closed.
// needsSemanticEmbeddings reports whether any requested editorial product
// consumes the E5 passage vectors. When every clustering consumer is
// explicitly disabled, the 32-sentence embedding batches are pure CPU cost on
// the critical path (44s on de-r8); Phrase Impact keeps its lexical fallback.
// An unset category map preserves the historical semantic behaviour.
func needsSemanticEmbeddings(req contract.GenerateRequest) bool {
	if req.ChapterOverlay != nil || req.DocsRequested() || req.EnableCharts && !req.DisableChartOverlays {
		return true
	}
	if req.DisableEditorialOverlays {
		return false
	}
	seen := false
	for _, category := range []scriptpkg.OverlayCategory{
		scriptpkg.OverlayCategoryBullets, scriptpkg.OverlayCategoryCharts,
		scriptpkg.OverlayCategoryRecaps, scriptpkg.OverlayCategoryQuotes,
	} {
		toggle, ok := req.OverlayCategories[category]
		if !ok {
			continue
		}
		seen = true
		if toggle == scriptpkg.ToggleEnabled {
			return true
		}
	}
	return !seen
}

func shouldComputeEditorialEnrichment(req contract.GenerateRequest, transcript string) bool {
	// The payload's compute opt-out wins over every other condition: a run that
	// declared it does not need the batch must not pay it, whether the source
	// is verbatim or not. The skip path below still seals the certified empty
	// editorial section the plan schema requires, so the run stays valid.
	if req.DisableEditorialEnrichment {
		return false
	}
	if !req.ScriptParams.SourceTextVerbatim {
		return true
	}
	if req.DisableEditorialOverlays {
		return false
	}
	return utf8.RuneCountInString(transcript) <= maxVerbatimEditorialTranscriptRunes
}

func (r *Runner) computePhraseImpactEnrichment(ctx context.Context, transcript string, scenes []contract.Scene, req contract.GenerateRequest) (*phraseImpactEnrichment, error) {
	// A verbatim source is already authored and must not be rewritten. The
	// optional semantic/editorial batch still runs for a short verbatim script
	// when automatic editorial overlays are enabled: without it the planner has
	// no scene titles/bullets and the plan fails closed. Long narration keeps the
	// historical semantic skip so it cannot exceed the local embedder window,
	// but still seals an explicit empty editorial section for the Rust contract.
	if !shouldComputeEditorialEnrichment(req, transcript) {
		out := &phraseImpactEnrichment{}
		inputs := buildSceneAnalysisInputs(transcript, scenes, req)
		if len(inputs) > 0 {
			// The plan schema requires an editorial section even when long
			// verbatim narration intentionally skips semantic highlight analysis.
			// This certified empty manifest says this pass contributes no titles
			// or bullets; it does not invent or rewrite source content.
			out.editorial = buildEditorialManifest(req, inputs, scriptpkg.PhraseImpactResult{
				SceneHighlightsCertified: true,
			})
		}
		return out, nil
	}
	sceneInputs := buildSceneAnalysisInputs(transcript, scenes, req)
	out := &phraseImpactEnrichment{}
	language := string(req.SourceLanguage)
	if batch, ok := r.sceneSemanticAnalyzer.(SceneSemanticEditorialBatchAnalyzer); ok {
		if len(sceneInputs) == 0 {
			return out, nil
		}
		semanticResult, impactRes, err := batch.AnalyzeSemanticEditorial(ctx, transcript, language, sceneInputs, req.ChapterOverlay,
			semantic.EditorialOptions{LexicalOnly: !needsSemanticEmbeddings(req)})
		if err == nil {
			// A refused scene is not a failure of the script, but it must never
			// be silent: the projection of a rejected scene is empty, which is
			// indistinguishable from a text that produced no facts (ticket 11).
			if rejected := semanticResult.RejectedScenes; len(rejected) > 0 && r.log != nil {
				scenes := make([]string, 0, len(rejected))
				for _, refusal := range rejected {
					scenes = append(scenes, refusal.SceneID+":"+refusal.Reason)
				}
				r.log.Warn("semantic engine rejected scenes; their overlays stay empty",
					zap.Int("rejected", len(rejected)),
					zap.Int("scenes", len(semanticResult.Scenes)),
					zap.Strings("details", scenes))
			}
			r.adoptSemanticPlannerView(out, semanticResult, req)
			out.summary = impactRes.Summary
			out.bullets = impactRes.BulletPoints
			out.heavy = impactRes.HeavySentences
			if impactRes.ChapterManifest.SchemaVersion != "" {
				manifest := impactRes.ChapterManifest
				out.chapterManifest = &manifest
			}
			chartsEnabled := req.EnableCharts && !req.DisableChartOverlays
			impactRes.SceneHighlights = r.mergeSemanticCharts(sceneInputs, impactRes.SceneHighlights, semanticResult.Scenes, chartsEnabled)
			impactRes.SceneHighlights = mergeSemanticMicroSummaries(sceneInputs, impactRes.SceneHighlights, semanticResult.Scenes)
			if !chartsEnabled {
				for i := range impactRes.SceneHighlights {
					impactRes.SceneHighlights[i].ChartValues = nil
				}
			}
			out.highlights = impactRes.SceneHighlights
			out.editorial = buildEditorialManifest(req, sceneInputs, impactRes)
			out.timings = append(out.timings, impactRes.Timings)
			return out, nil
		}
		if r.log != nil {
			r.log.Warn("combined Rust semantic/editorial batch failed", zap.Error(err))
		}
		// Production uses this unified adapter; a failure keeps the optional
		// editorial fields empty instead of launching a second analysis path.
		return out, nil
	}
	return out, nil
}

// sceneTextRetryOptions allows exactly one extra attempt, only for
// typed-transient infrastructure errors. A full generate costs ~100s, so a
// single retry is cheaper than a dead job plus a whole-job retry; more than
// one would risk amplifying an overloaded Ollama into a retry storm.
func sceneTextRetryOptions() retry.Options {
	return retry.Options{
		MaxAttempts:    2,
		InitialBackoff: 2 * time.Second,
		MaxBackoff:     8 * time.Second,
		BackoffFactor:  2.0,
		DisableJitter:  true,
		IsRetryable:    retry.IsTransient,
	}
}
