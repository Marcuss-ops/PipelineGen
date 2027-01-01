package scriptgeneration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func (r *Runner) runVoiceoverPhase(ctx context.Context, runID string, req contract.GenerateRequest, routing kernelscript.ArtifactRoutingContext, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult) (ok bool) {
	renderCtx, renderCancel := context.WithCancel(ctx)
	renderDeferred := false
	defer func() {
		if renderDeferred && !ok {
			if join := r.takeLocalizedRenderJoin(runID); join != nil {
				join.cancel()
				_ = r.finishLocalizedRenderJoin(ctx, join, true)
			}
		} else if !renderDeferred {
			renderCancel()
		}
	}()
	// The voiceover stage measures TTS/voiceover work ONLY. The localized
	// render fan-out dispatched by the TTS workers and joined after is an
	// independent sibling stage (ticket #145); recordVoiceover is called
	// explicitly before the render join so the join never inflates voiceover.
	voiceoverStarted := time.Now()
	voiceoverRecorded := false
	recordVoiceover := func(err error) {
		if voiceoverRecorded {
			return
		}
		voiceoverRecorded = true
		finished := time.Now()
		if finished.Before(voiceoverStarted) {
			finished = voiceoverStarted
		}
		kernobs.RecordStage(ctx, kernobs.StageInfo{Stage: kernobs.StageRunVoiceover}, voiceoverStarted, finished, err)
	}
	defer func() {
		if !voiceoverRecorded {
			var err error
			if !ok {
				err = errPhaseFailed
			}
			recordVoiceover(err)
		}
	}()
	renderClock := &localizedRenderClock{}
	// ── Stage 4: Generate Voiceovers (scene-level idempotent) ───
	voiceoverStep, startErr := r.startExecutionStep(ctx, exec, "VOICEOVER", "audio")
	if startErr != nil {
		r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, startErr)
		return false
	}
	// Safety net for direct-runner/resume paths that bypass the generate-phase
	// gate: never start TTS on scenes whose source ranges cannot form a
	// canonical timeline. The normal path already failed before translation.
	if result != nil {
		if err := timeline.ValidateAudioSourceRanges(result.Scenes); err != nil {
			cause := fmt.Errorf("voiceover phase: audio source range preflight: %w", err)
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
			return false
		}
	}
	// Voiceover generation is gated on the resolved audio mode: only
	// CHUNKED_VOICEOVER and COMBINED_TIMELINE produce voiceover assets.
	// audio.mode NONE (or omitted → NONE) must not trigger TTS nor
	// stage/publish voiceover artifacts — a timeline-only run stays
	// metadata-only and a plain script run pays no unrequested TTS cost.
	mode, modeErr := capabilityaudio.ResolveAudioMode(req.Audio, false)
	if modeErr != nil {
		// Envelope validation and the builder reject invalid audio-mode
		// combinations earlier; fail closed here for direct-runner callers.
		cause := fmt.Errorf("voiceover phase: resolve audio mode: %w", modeErr)
		r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
		r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
		return false
	}
	needsVoiceover := mode == capabilityaudio.AudioModeChunkedVoiceover || mode == capabilityaudio.AudioModeCombinedTimeline
	// JF-01: certify every estimated visual source BEFORE the first TTS call.
	// The old guard only ran after synthesis, so six Villa Milano jobs on
	// 2026-12-21 paid for voiceover and failed on an uncertified clip.
	if needsVoiceover {
		// Deterministic duration contract: a payload whose declared narration
		// cannot fill min_duration_ms must fail before any TTS call instead of
		// after the whole master is rendered (DURATION_SHORTFALL_AT_RUNTIME).
		if err := wordBudgetShortfall(req); err != nil {
			cause := fmt.Errorf("voiceover phase: word budget: %w", err)
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
			return false
		}
		if err := r.certifyVisualSourceDurationsBeforeTTS(ctx, result); err != nil {
			cause := fmt.Errorf("voiceover phase: visual source certification: %w", err)
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
			return false
		}
	}
	// On retry, scenes that already have a voiceover for a language
	// are skipped, so a retry never duplicates TTS work.
	voiceoverSkipped := stageSkipped(resumeIdx, StageGeneratingVoiceovers) || r.voiceoverGen == nil || !needsVoiceover
	if !voiceoverSkipped {
		if err := r.updateStage(ctx, runID, RunStatusRunning, StageGeneratingVoiceovers); err != nil {
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, err)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
			return false
		}
		if result.AudioMetrics == nil {
			result.AudioMetrics = &contract.AudioPipelineMetrics{}
		}
		// Record the rate that will actually reach the synthesizer (and its
		// provenance) on the durable result, so an omitted output.tts_rate is
		// auditable instead of a silent slowdown. The adapter normalizes the
		// same way; failing here keeps a direct-runner caller from starting TTS
		// with a rate the ingress validator would have rejected.
		effectiveRate, rateSource, rateErr := kernelaudio.NormalizeTTSRate(req.TTSRate)
		if rateErr != nil {
			cause := fmt.Errorf("voiceover phase: invalid TTS rate %q: %w", req.TTSRate, rateErr)
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
			return false
		}
		result.AudioMetrics.EffectiveTTSRate = effectiveRate
		result.AudioMetrics.TTSRateSource = rateSource
		// A durable scene checkpoint may carry audio synthesized with another
		// voice profile. Validate fingerprint and bytes before treating its ID
		// as reusable output or attaching it to this run.
		r.validateCheckpointVoiceovers(ctx, runID, req, routing, result)
		// A streaming SceneReady coordinator may have completed TTS before
		// this stage opened. Register those already-materialized assets here;
		// buildVoiceoverWork will correctly skip synthesis for them.
		existingOrdinal := 0
		for _, scene := range result.Scenes {
			for lang, ref := range scene.Voiceover {
				if ref.ID == "" {
					continue
				}
				// The checkpoint can predate a change in the scene's visual binding.
				if coverageErr := validateNarrationVisualCoverage(scene, ttsDurationMS(ref.Duration)); coverageErr != nil {
					cause := fmt.Errorf("checkpoint scene %s lang %s: %w", scene.ID, lang, coverageErr)
					r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
					r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
					return false
				}
				if err := r.attachOutputAsset(ctx, exec, voiceoverStep.StepID, ref.ID, existingOrdinal); err != nil {
					r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, err)
					r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
					return false
				}
				existingOrdinal++
			}
		}
		// ── TTS worker pool ───────────────────────────────────────────
		// The voiceover branch fans out scene×language synthesis through a
		// bounded worker pool (r.ttsConcurrency). TTS depends only on the
		// final scene text — never on entities/phrases/words — so it runs in
		// parallel with SceneAnalysis from the SceneTextReady boundary. Each
		// item is independent; results are applied in canonical order below.
		work := buildVoiceoverWorkForLanguages(result.Scenes, req.SourceLanguage, req.Languages, req.VoiceoverLanguages)
		// A request containing only protected fixed media has no TTS work.
		// Do not require the voiceover publication project in that case:
		// fixed_media is intentionally excluded from this phase.
		if len(work) > 0 && routing.Project == "" {
			cause := fmt.Errorf("%w: voiceover publishing requires a resolved Project", ErrProjectRequired)
			r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
			return false
		}
		requested, _ := r.auditVoiceoverDispatch(runID, req, result, work)
		var dbCacheHits int
		var renderWg sync.WaitGroup
		// Every callback can report an error before the join starts draining the
		// channel. Size it for the complete scene × render-unit × language
		// matrix, including reused voiceovers (which are dispatched later by
		// projectVoiceoverMetrics) and fixed intro/outro media. Counting only
		// fresh TTS items deadlocks cache-hit jobs as soon as several Chronon
		// requests fail concurrently.
		renderErrors := make(chan error, localizedRenderErrorCapacity(req, result.Scenes))
		if len(work) > 0 {

			results, err := r.synthesizeVoiceoverWork(ctx, renderCtx, runID, req, routing, exec, mode, result, work, &renderWg, renderErrors, renderClock)
			if err != nil {
				// concurrent.Map has joined the TTS workers, but successful
				// siblings may already have launched localized render callbacks.
				// Join them before taking the failure snapshot so the partial
				// result is race-free and includes every completed sibling.
				renderCancel()
				renderWg.Wait()
				if snapshot, snapshotErr := detachCheckpointResult(result); snapshotErr != nil {
					r.log.Warn("voiceover failure checkpoint snapshot failed", zap.String("run_id", runID), zap.Error(snapshotErr))
				} else if snapshot != nil {
					_ = r.checkpoint(ctx, runID, snapshot)
				}
				cause := fmt.Errorf("voiceover generation failed: %w", err)
				recordLocalizedRenderStage(ctx, renderClock, time.Now(), cause)
				r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, cause)
				r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, cause)
				return false
			}
			// ── Cross-run DB cache accounting ─────────────────────────
			// Each result carries the Cached flag surfaced by the per-item
			// pipeline: true means the SQLite fingerprint lookup hit and the
			// entire TTS + upload + finalize work was skipped for the item.
			dbCacheHits = 0
			for i := range results {
				if results[i].audioRef.Cached {
					dbCacheHits++
				}
			}
			result.AudioMetrics.VoiceoverDBCacheHits = dbCacheHits
			r.log.Info("voiceover db cache audit",
				zap.String("run_id", runID),
				zap.Int("requested", requested),
				zap.Int("generated", len(work)),
				zap.Int("db_cache_hits", dbCacheHits),
				zap.Int("db_cache_misses", len(work)-dbCacheHits),
				zap.String("db_cache_status", "consulted"),
			)
			// Voiceover references and narration-driven durations were applied
			// per unit inside the workers (durable per-unit checkpoint). This
			// loop only projects the canonical-order observability: per-scene
			// TTS metrics and output-asset lineage ordinals stay deterministic.
			for i := range work {
				res := results[i]
				result.AudioMetrics.TTSScenes = append(result.AudioMetrics.TTSScenes, res.metric)
				if err := r.attachOutputAsset(ctx, exec, voiceoverStep.StepID, res.audioRef.ID, i); err != nil {
					r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, err)
					r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
					return false
				}
				// Per-(scene, language) TTS correlation: record the produced
				// voiceover asset so translation → TTS → render → Drive is
				// joinable on (scene_id, language, asset_id).
				if err := r.recordArtifactOperation(ctx, exec, ArtifactOperation{
					OperationID: artifactOperationID(exec.Attempt, OperationTTS, work[i].sceneID, string(work[i].lang)),
					Kind:        OperationTTS,
					SceneID:     work[i].sceneID,
					Language:    work[i].lang,
					AssetID:     res.audioRef.ID,
					Status:      "COMPLETED",
				}); err != nil {
					r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, err)
					r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
					return false
				}
			}
		}
		// TTS is complete here (ticket #145): close the voiceover stage BEFORE
		// dispatching/joining rendered clips so the render wall is attributed
		// to localized_render, not to voiceover.
		recordVoiceover(nil)
		deferred := false
		if !r.projectVoiceoverMetrics(ctx, renderCtx, renderCancel, runID, req, routing, exec, mode, result, work, dbCacheHits, &renderWg, renderErrors, voiceoverStep, renderClock, &deferred) {
			return false
		}
		renderDeferred = deferred
		r.log.Info("stage complete", zap.String("run_id", runID), zap.String("stage", string(StageGeneratingVoiceovers)))
	}
	if voiceoverSkipped {
		if err := r.skipExecutionStep(ctx, exec, voiceoverStep); err != nil {
			r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
			return false
		}
	} else if err := r.completeExecutionStep(ctx, exec, voiceoverStep); err != nil {
		r.failExecutionStepBestEffort(ctx, exec, voiceoverStep, err)
		r.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, err)
		return false
	}

	return true
}

type checkpointVoiceoverFingerprintResolver interface {
	ExpectedSynthesisFingerprint(context.Context, VoiceoverInput) (string, error)
}

// validateCheckpointVoiceovers removes unverified checkpoint references so
// buildVoiceoverWork dispatches synthesis for them. Reuse requires an exact
// canonical profile fingerprint and byte hash; ID-only legacy references are
// intentionally treated as misses.
func (r *Runner) validateCheckpointVoiceovers(ctx context.Context, runID string, req contract.GenerateRequest, routing kernelscript.ArtifactRoutingContext, result *contract.GenerateResult) {
	if result == nil {
		return
	}
	resolver, supported := r.voiceoverGen.(checkpointVoiceoverFingerprintResolver)
	for sceneIndex := range result.Scenes {
		scene := &result.Scenes[sceneIndex]
		if scene.NativeClip || !scene.ExecutionMode.AllowsTTS() || !scene.ExecutionMode.AllowsGeneratedAudio() {
			continue
		}
		for _, item := range buildVoiceoverLanguageWork(scene.Text, req.SourceLanguage, req.Languages, req.VoiceoverLanguages) {
			ref, exists := scene.Voiceover[item.Lang]
			if !exists || strings.TrimSpace(ref.ID) == "" {
				continue
			}
			reason := ""
			expected := ""
			if (req.ForceRefresh || req.Invalidates("tts")) && ref.SynthesisRunID != runID {
				if req.ForceRefresh {
					reason = "force_refresh"
				} else {
					reason = "invalidation_scope_tts"
				}
			} else if !supported {
				reason = "generator_cannot_resolve_fingerprint"
			} else if !reusableVoiceoverReference(ref) {
				reason = "checkpoint_reference_missing_identity_or_bytes"
			} else {
				text := sanitizeNarrationForTTS(item.Text)
				var err error
				expected, err = resolver.ExpectedSynthesisFingerprint(ctx, VoiceoverInput{
					RunID: "", SceneID: scene.ID, Language: item.Lang, Text: text,
					Project: routing.Project, VoiceoverFolderID: routing.VoiceoverFolderID,
					TTSRate: req.TTSRate, Timing: req.Timing,
				})
				if err != nil {
					reason = "expected_fingerprint_resolution_failed: " + err.Error()
				} else if expected != ref.SynthesisFingerprint {
					reason = "synthesis_fingerprint_mismatch"
				} else {
					actual, _, hashErr := digest.SHA256File(ref.FilePath)
					if hashErr != nil {
						reason = "checkpoint_artifact_unreadable: " + hashErr.Error()
					} else if actual != ref.ArtifactSHA256 {
						reason = "checkpoint_artifact_hash_mismatch"
					}
				}
			}
			if reason != "" {
				delete(scene.Voiceover, item.Lang)
				r.log.Warn("discarding unverifiable checkpoint voiceover; synthesis will be regenerated",
					zap.String("scene_id", scene.ID), zap.String("language", string(item.Lang)),
					zap.String("reason", reason), zap.String("expected_fingerprint", expected),
					zap.String("checkpoint_fingerprint", ref.SynthesisFingerprint))
			}
		}
	}
}

// ── Bounded TTS fan-out + per-item render handoff ──────────────────
// synthesizeVoiceoverWork owns the bounded TTS fan-out and the per-item
// checkpoint/render handoff. Results retain the input order supplied by
// concurrent.Map, so lineage is projected deterministically by the caller.
