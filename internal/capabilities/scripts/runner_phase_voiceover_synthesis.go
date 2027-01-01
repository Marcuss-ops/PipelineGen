package scriptgeneration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
)

// attachSceneVoiceoverIntent seals synthesized narration into the scene's
// canonical audio intents while retaining any source clip intent. Clip-bound
// narration scenes need both facts: voiceover_only filters ordinary clip
// audio later, while ducked-clip mixes keep it underneath the narrator.
func attachSceneVoiceoverIntent(scene *contract.Scene, audioRef contract.AudioReference) bool {
	if scene == nil || strings.TrimSpace(audioRef.ID) == "" || scene.ExecutionMode.IsFixedMedia() {
		return false
	}
	intents := append([]capabilityaudio.AudioIntent(nil), scene.AudioIntents...)
	if len(intents) == 0 && scene.Audio.Mode != "" {
		intents = append(intents, scene.Audio)
	}
	for i := range intents {
		if intents[i].Mode != capabilityaudio.AudioVoiceover {
			continue
		}
		intents[i].VoiceoverAssetID = audioRef.ID
		scene.AudioIntents = intents
		if scene.Audio.Mode == capabilityaudio.AudioVoiceover {
			scene.Audio = intents[i]
		}
		return true
	}
	kept := intents[:0]
	for _, intent := range intents {
		if intent.Mode != capabilityaudio.AudioSilence {
			kept = append(kept, intent)
		}
	}
	voiceover := capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: audioRef.ID}
	scene.AudioIntents = append(kept, voiceover)
	if scene.Audio.Mode == "" || scene.Audio.Mode == capabilityaudio.AudioSilence {
		scene.Audio = voiceover
	}
	return true
}

// markSceneTTSWindow records the per-scene speech-synthesis window on the
// durable scene. Several language workers can synthesize the same scene in
// parallel, so the scene owns the union of their windows (earliest start,
// latest completion) instead of whichever worker applied last. Zero inputs are
// ignored: a cached voiceover still contributes the window in which it was
// resolved, and a missing bound never overwrites a recorded one.
func markSceneTTSWindow(scene *contract.Scene, startedAt, completedAt time.Time) {
	if scene == nil {
		return
	}
	if !startedAt.IsZero() && (scene.TTSStartedAt.IsZero() || startedAt.Before(scene.TTSStartedAt)) {
		scene.TTSStartedAt = startedAt.UTC()
	}
	if !completedAt.IsZero() && completedAt.After(scene.TTSCompletedAt) {
		scene.TTSCompletedAt = completedAt.UTC()
	}
}

func (r *Runner) synthesizeVoiceoverWork(ctx context.Context, renderCtx context.Context, runID string, req contract.GenerateRequest, routing kernelscript.ArtifactRoutingContext, exec ExecutionContext, mode capabilityaudio.AudioMode, result *contract.GenerateResult, work []voiceoverWork, renderWg *sync.WaitGroup, renderErrors chan<- error, renderClock *localizedRenderClock) ([]voiceoverResult, error) {
	// applyMu serializes per-unit result mutation + checkpoint so a
	// crash mid-phase (kill -9) preserves already-completed scenes.
	var applyMu sync.Mutex
	var pendingMu sync.Mutex
	var pendingRenders []LocalizedRenderInput
	var checkpointDue checkpointGate
	var ttsStartedOnce, renderStartedOnce sync.Once
	// §7.3 trace: the batch path has no per-scene ready boundary, so the TTS
	// entry carries the dispatch→start interval as its real queue wait.
	enqueuedAt := time.Now().UTC()
	var completed atomic.Int64
	coverageErrors := make([]error, len(work))
	results, err := concurrent.Map(ctx, work, r.ttsConcurrency, func(opCtx context.Context, idx int, item voiceoverWork) (voiceoverResult, error) {
		// ── Pipeline KPI: first TTS dispatch ───────────────
		ttsStartedOnce.Do(func() {
			if run := kernobs.FromContext(opCtx); run != nil {
				kernobs.RecordKPIMilestone(opCtx, "tts_first_started_ms", run.ElapsedMs())
			}
		})
		startedAt := time.Now().UTC()
		var audioRef contract.AudioReference
		ttsErr := kernobs.MeasureOperation(opCtx, kernobs.OperationInfo{
			Stage: "voiceover", Component: kernobs.ComponentTTS, Operation: kernobs.OperationSynthesize,
			Provider: string(item.lang), MetadataJSON: fmt.Sprintf("{\"scene_id\":%q,\"language\":%q}", item.sceneID, item.lang),
		}, func(measureCtx context.Context) error {
			var err error
			audioRef, err = r.voiceoverGen.Generate(measureCtx, VoiceoverInput{
				RunID:    runID,
				SceneID:  item.sceneID,
				Language: item.lang,
				Text:     item.text,
				// Project is the canonical semantic project namespace
				// resolved ONCE by resolveArtifactRoutingContext at
				// generation start and propagated verbatim to the
				// per-item pipeline so the voiceover publish satisfies
				// the semantic publish contract
				// (PR-VOICEOVER-DRIVE-DRIFT: Project is required). It is
				// guaranteed non-empty here by the phase-level fail-fast
				// gate above.
				Project: routing.Project,
				// VoiceoverFolderID is the caller-explicit Drive folder for
				// voiceover artifacts, resolved ONCE by
				// resolveArtifactRoutingContext (output.voiceover_folder_id;
				// empty falls back to the configured default). Forwarded
				// verbatim so the per-scene TTS command never replaces a
				// caller-explicit destination with the default folder.
				VoiceoverFolderID: routing.VoiceoverFolderID,
				TTSRate:           req.TTSRate,
				// Forward the request-level timing policy so the per-item
				// pipeline can honour required/best-effort fail-closed
				// semantics (missing/invalid timing fails the job instead of
				// producing plausible-but-wrong timestamps).
				Timing:         req.Timing,
				ForceSynthesis: req.ForceRefresh || req.Invalidates("tts"),
			})
			return err
		})
		recordSceneStage(opCtx, item.sceneID, kernobs.SceneStageTTS, kernobs.SceneStageTimes{
			EnqueuedAt: enqueuedAt, StartedAt: startedAt, CompletedAt: time.Now().UTC(),
		}, string(item.lang), ttsErr)
		if ttsErr != nil {
			return voiceoverResult{}, fmt.Errorf("scene %s lang %s: %w", item.sceneID, item.lang, ttsErr)
		}
		// Project the live fan-out counter: the durable stage row now moves
		// while the pool drains instead of staying at 0 until the stage closes.
		if n := int(completed.Add(1)); n <= len(work) {
			r.writeJobStageProgress(ctx, runID, job.StageVoiceover, n, len(work))
		}
		metric := contract.TTSSSceneMetric{
			SceneID:          item.sceneID,
			Language:         item.lang,
			DurationMS:       0,
			Characters:       len([]rune(item.text)),
			Words:            len(strings.Fields(item.text)),
			OutputDurationMS: time.Duration(audioRef.Duration * float64(time.Second)).Milliseconds(),
		}
		// Apply + checkpoint per unit (guarded): the completed voiceover
		// is durable before the worker returns, so a crash mid-phase
		// preserves it and the restart REUSEs it. The wait for the lock is
		// measured because it is a real barrier between the scene×language
		// workers that no stage timer covered.
		waitStarted := time.Now()
		var snapshot *contract.GenerateResult
		audioSealStarted := time.Now().UTC()
		audioSealedAt := time.Time{}
		applyMu.Lock()
		observeCheckpointWait(waitStarted)
		// Reject a narration longer than its fixed visual source BEFORE sealing
		// it into the scene or enqueueing its localized render (postmortem 04).
		// Final jobs report all insufficient windows in stable work order.
		// Each goroutine owns one slot and the wave is gated below.
		if err := validateNarrationVisualCoverage(*item.scene, ttsDurationMS(audioRef.Duration)); err != nil {
			applyMu.Unlock()
			cause := fmt.Errorf("scene %s lang %s: %w", item.sceneID, item.lang, err)
			var short *NarrationCoverageError
			if req.FinalJob && errors.As(err, &short) {
				coverageErrors[idx] = cause
				return voiceoverResult{}, nil
			}
			return voiceoverResult{}, cause
		}
		if item.lang == req.SourceLanguage {
			resolveEstimatedNarrationWindow(item.scene, ttsDurationMS(audioRef.Duration))
		}
		if item.scene.Voiceover == nil {
			item.scene.Voiceover = make(map[contract.Language]contract.AudioReference)
		}
		item.scene.Voiceover[item.lang] = audioRef
		// The batch TTS path has no SceneReady boundary, so the per-scene
		// synthesis window is recorded here, where the audio actually becomes
		// final. Multi-language workers share the scene: the union of their
		// windows keeps the value deterministic regardless of completion order.
		markSceneTTSWindow(item.scene, startedAt, time.Now().UTC())
		if item.lang == req.SourceLanguage && attachSceneVoiceoverIntent(item.scene, audioRef) {
			// §7.3 trace: this scene's voiceover audio intent is final here.
			audioSealedAt = time.Now().UTC()
		}
		// A multi-language fan-out writes several references into this shared
		// scene. Only the source-language voiceover owns the canonical scene
		// window; letting whichever translated TTS finishes last set DurationUS
		// makes final-job stock windows nondeterministic across languages.
		// A caller-provided segment duration owns the editorial window. In a
		// combined timeline the voiceover is mixed over that window; replacing
		// it with the (usually much shorter) TTS duration truncates both the
		// source clip and the canonical master. Only infer a scene duration
		// from TTS when no duration was supplied by the source/segment.
		if item.lang == req.SourceLanguage && (mode == capabilityaudio.AudioModeCombinedTimeline || item.scene.Clip == nil) && audioRef.Duration > 0 && item.scene.DurationUS <= 0 && item.scene.DurationMS <= 0 {
			item.scene.DurationMS = int64(audioRef.Duration*1000 + 0.5)
			item.scene.DurationUS = int64(audioRef.Duration*1_000_000 + 0.5)
		}
		// Snapshot the render facts under the lock: the Voiceover map
		// is shared across a scene's language workers, so its reads
		// must be fenced by applyMu.
		renderText := item.scene.Text[item.lang]
		if strings.TrimSpace(renderText) == "" {
			renderText = item.scene.Text[req.SourceLanguage]
		}
		sourceText := item.scene.Text[req.SourceLanguage]
		if strings.TrimSpace(sourceText) == "" {
			sourceText = renderText
		}
		if strings.TrimSpace(sourceText) == "" {
			sourceText = req.Source.SourceText
			renderText = sourceText
		}
		// Clip bindings are read from the shared scene while applyMu is
		// held; the render goroutine must receive a value snapshot, never
		// dereference the mutable scene after this lock is released.
		clipID, clipAssetID, clipSHA256, clipDurationMS := localizedRenderClipFields(*item.scene)
		units := RenderUnitsForScene(*item.scene)
		maxDurationMS := timeline.SceneRenderWindowMS(item.scene)
		if len(units) == 1 && renderunits.LocalizedRenderUnitWindowIsEstimated(units[0]) && audioRef.Duration > 0 && !item.scene.ExecutionMode.IsFixedMedia() {
			measuredScene := *item.scene
			measuredMS := ttsDurationMS(audioRef.Duration)
			measuredScene.DurationMS = measuredMS
			measuredScene.DurationUS = measuredMS * 1000
			maxDurationMS = timeline.SceneRenderWindowMS(&measuredScene)
		}
		// Never let GOP-boundary rounding push the render window past the
		// physical source clip duration (e.g. 45000ms rounded up to 46000ms).
		if clipDurationMS > 0 && maxDurationMS > clipDurationMS {
			maxDurationMS = clipDurationMS
		}
		sourceInMS, sourceOutMS, placementIndex := int64(0), int64(0), 0
		if len(units) > 0 {
			sourceInMS, sourceOutMS, _ = renderunits.LocalizedRenderUnitWindowForNarration(units[0], maxDurationMS)
			placementIndex = units[0].ClipIndex
		}
		renderSpec := sceneRenderSpec(req, *item.scene)
		sceneIndex := item.scene.Index
		// Only scenes with a visual source clip enter Chronon. Selected stock
		// bindings and stock-marked clips remain source media for final assembly.
		needsRender := len(RenderUnitsForScene(*item.scene)) > 0 &&
			(item.lang == req.SourceLanguage || (req.Render.Subtitles != nil && req.Render.Subtitles.Enabled))
		if checkpointDue.due(time.Now()) {
			var snapshotErr error
			snapshot, snapshotErr = detachCheckpointResult(result)
			if snapshotErr != nil {
				r.log.Warn("voiceover checkpoint snapshot failed", zap.String("run_id", runID), zap.Error(snapshotErr))
				checkpointDue.complete()
			}
		}
		applyMu.Unlock()
		if !audioSealedAt.IsZero() {
			recordSceneStage(opCtx, item.sceneID, kernobs.SceneStageAudio, kernobs.SceneStageTimes{
				StartedAt: audioSealStarted, CompletedAt: audioSealedAt,
			}, string(item.lang), nil)
		}
		// Persist the immutable copy after releasing applyMu. Other TTS
		// workers can now apply their audio refs while SQLite performs
		// the full-result write.
		if snapshot != nil {
			func() {
				defer checkpointDue.complete()
				_ = r.checkpoint(ctx, runID, snapshot)
			}()
		}

		if needsRender {
			pending := LocalizedRenderInput{
				RunID:                   runID,
				InvalidateCache:         req.Invalidates("render"),
				FinalJob:                req.FinalJob,
				RequiredExtradataSHA256: finalJobRequiredExtradataSHA256(req),
				ParentJobID:             exec.JobID,
				JobID:                   exec.JobID,
				SceneID:                 item.sceneID,
				SceneIndex:              sceneIndex,
				Language:                item.lang,
				Text:                    renderText,
				Voiceover:               audioRef,
				SourceLanguage:          req.SourceLanguage,
				SourceText:              sourceText,
				ClipID:                  clipID,
				ClipAssetID:             clipAssetID,
				ClipSHA256:              clipSHA256,
				ClipDurationMS:          clipDurationMS,
				SourceInMS:              sourceInMS, SourceOutMS: sourceOutMS, PlacementIndex: placementIndex,
				MaxDurationMS: maxDurationMS,
				Render:        renderSpec,
				FixedMedia:    item.scene.ExecutionMode.IsFixedMedia(),
				ResumeFrom:    r.stagedLocalizedRenderForPlacement(result, item.sceneID, item.lang, clipID, placementIndex, sourceInMS*1000, sourceOutMS*1000),
				OnRenderReady: func(rendered contract.LocalizedRenderResult) error {
					return r.recordLocalizedRenderReady(renderCtx, runID, exec, result, rendered)
				},
				OnRendered: func(rendered contract.LocalizedRenderResult) error {
					return r.recordLocalizedRender(renderCtx, runID, exec, result, rendered)
				},
				OnFailed: func(failure contract.LocalizedRenderFailure) error {
					r.localizedRenderMu.Lock()
					result.LocalizedRenderFailures = append(result.LocalizedRenderFailures, failure)
					r.localizedRenderMu.Unlock()
					return nil
				},
			}
			pendingMu.Lock()
			pendingRenders = append(pendingRenders, pending)
			pendingMu.Unlock()
		}
		return voiceoverResult{audioRef: audioRef, metric: metric}, nil
	})
	if err != nil {
		// Gate every synthesized placement before any localized-render fan-out.
		// A late invalid scene must not allow earlier scenes to consume render
		// capacity while concurrent TTS workers are still resolving.
		return results, err
	}
	if short := errors.Join(coverageErrors...); short != nil {
		return results, short
	}
	pendingMu.Lock()
	readyRenders := append([]LocalizedRenderInput(nil), pendingRenders...)
	pendingRenders = nil
	pendingMu.Unlock()
	// Resolve and seal the entire post-TTS placement wave before starting any
	// localized renderer. A bad final scene must not race with an earlier
	// scene's GPU submit.
	readyRenders, err = r.preflightLocalizedRenderWave(renderCtx, readyRenders)
	if err != nil {
		return results, err
	}
	for _, input := range readyRenders {
		input := input
		renderStartedOnce.Do(func() {
			if run := kernobs.FromContext(renderCtx); run != nil {
				kernobs.RecordKPIMilestone(renderCtx, "render_first_started_ms", run.ElapsedMs())
			}
		})
		renderClock.start(time.Now())
		renderWg.Add(1)
		concurrent.SafeGo("internal/capabilities/scripts/runner_phase_voiceover_synthesis.go:339", func() {
			defer renderWg.Done()
			if err := r.enqueueLocalizedRender(renderCtx, input); err != nil {
				renderErrors <- fmt.Errorf("localized render scene %s language %s failed: %w", input.SceneID, input.Language, err)
			}
		})
	}
	return results, nil
}

// ── Voiceover provider-call metrics + render join ──────────────────
// projectVoiceoverMetrics records provider-call accounting only for work
// dispatched by this phase and projects the authoritative run timing report.
