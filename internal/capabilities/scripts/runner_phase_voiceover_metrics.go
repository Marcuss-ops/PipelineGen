package scriptgeneration

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

func (r *Runner) projectVoiceoverMetrics(ctx context.Context, renderCtx context.Context, renderCancel context.CancelFunc, runID string, req contract.GenerateRequest, routing kernelscript.ArtifactRoutingContext, exec ExecutionContext, mode capabilityaudio.AudioMode, result *contract.GenerateResult, work []voiceoverWork, dbCacheHits int, renderWg *sync.WaitGroup, renderErrors chan error, voiceoverStep ExecutionStep, renderClock *localizedRenderClock, deferred *bool) bool {
	// Project TTS provider calls only for work dispatched by this phase; the
	// streaming coordinator has already projected its own synthesis count.
	phaseCalls := int64(len(work) - dbCacheHits)
	if phaseCalls < 0 {
		phaseCalls = 0
	}
	var tts kernobs.OperationSummary
	if run := kernobs.FromContext(ctx); run != nil {
		tts = kernobs.SummarizeOperations(run.Report(), "voiceover", "synthesize")
	}
	result.AudioMetrics.TTSMS = tts.TotalMs
	result.AudioMetrics.TTSCalls += int(phaseCalls)
	if run := kernobs.FromContext(ctx); run != nil {
		kernobs.RecordOperation(ctx, kernobs.OperationInfo{
			Stage: kernobs.StageName(voiceoverStage), Component: kernobs.ComponentTTS,
			Operation: kernobs.OperationName("tts_publish_drain"), Items: int64(result.AudioMetrics.VoiceoverGenerated),
		}, 0)
	}
	// Materialize final-job post-segment scenes before localized rendering and
	// refresh the render expectation after adding them.
	appendFinalJobPostSegmentScenes(result, req)
	// Reproject after the post-segment scenes exist, and only when a render
	// expectation is already live: an unconditional overwrite would invent a
	// promise for runs whose render dispatch was intentionally closed.
	if (req.FinalJob && len(req.MediaPlan.PostSegments) > 0) || result.ExpectedRenderCount > 0 {
		result.ExpectedRenderCount = renderunits.ExpectedRenderUnits(req, result.Scenes)
		result.ExpectedRenderKeys = renderunits.ExpectedRenderKeys(req, result.Scenes)
		if result.RenderMetrics != nil {
			result.RenderMetrics.Expected = result.ExpectedRenderCount
		}
	}
	// A reused voiceover is already complete TTS work, but its visual still
	// needs a localized render for this job. The normal render handoff happens
	// immediately after fresh TTS; without this branch, cache hits (or a
	// restored scene projection) silently bypass Chronon and completeRun later
	// fails with INCOMPLETE_RENDER_SET.
	dispatched := make(map[string]struct{}, len(work))
	for _, item := range work {
		dispatched[item.sceneID+"\x00"+string(item.lang)] = struct{}{}
	}
	for i := range result.Scenes {
		scene := &result.Scenes[i]
		if scene.ExecutionMode.IsFixedMedia() || len(RenderUnitsForScene(*scene)) == 0 ||
			(req.MediaMode == kernelscript.MediaModeStockOnly && scene.Stock != nil) {
			continue
		}
		for _, lang := range renderLanguages(req, *scene) {
			if lang != req.SourceLanguage && (req.Render.Subtitles == nil || !req.Render.Subtitles.Enabled) {
				continue
			}
			if _, fresh := dispatched[scene.ID+"\x00"+string(lang)]; fresh {
				continue
			}
			audioRef, ok := scene.Voiceover[lang]
			if !ok || strings.TrimSpace(audioRef.ID) == "" {
				continue
			}
			for _, unit := range RenderUnitsForScene(*scene) {
				clipID, clipAssetID, clipSHA256, clipDurationMS := localizedRenderUnitClipFields(unit)
				maxDurationMS := timeline.NarratedRenderWindowMS(*scene)
				if renderunits.LocalizedRenderUnitWindowIsEstimated(unit) && audioRef.Duration > 0 && !scene.ExecutionMode.IsFixedMedia() {
					measuredScene := *scene
					measuredMS := ttsDurationMS(audioRef.Duration)
					measuredScene.DurationMS = measuredMS
					measuredScene.DurationUS = measuredMS * 1000
					maxDurationMS = timeline.NarratedRenderWindowMS(measuredScene)
				}
				sourceInMS, sourceOutMS, _ := renderunits.LocalizedRenderUnitWindowForNarration(unit, maxDurationMS)
				if clipID == "" {
					continue
				}
				// ORCH-07: a unit already certified by another owner is not
				// this backfill's work. The streaming coordinator renders from
				// SceneTextReady and projects its videos into the result at the
				// script join, so by the time this loop runs the streamed scenes
				// are already produced; re-dispatching them pays Chronon twice
				// for one certified MP4 (and violated the exact render set:
				// successful > expected).
				if r.localizedRenderProducedForPlacement(result, scene.ID, lang, clipID, unit.ClipIndex, sourceInMS*1000, sourceOutMS*1000) {
					continue
				}
				text := strings.TrimSpace(scene.Text[lang])
				if text == "" {
					text = strings.TrimSpace(scene.Text[req.SourceLanguage])
				}
				sourceText := strings.TrimSpace(scene.Text[req.SourceLanguage])
				if sourceText == "" {
					sourceText = text
				}
				sceneIndex := scene.Index
				renderSpec := sceneRenderSpec(req, *scene)
				renderClock.start(time.Now())
				renderWg.Add(1)
				concurrent.SafeGo("internal/capabilities/scripts/runner_phase_voiceover_metrics.go:116", func() {
					sceneID, lang, text, sourceText, audioRef, sceneIndex, clipID, clipAssetID, clipSHA256, clipDurationMS, sourceInMS, sourceOutMS, maxDurationMS, placementIndex, renderSpec := scene.ID, lang, text, sourceText, audioRef, sceneIndex, clipID, clipAssetID, clipSHA256, clipDurationMS, sourceInMS, sourceOutMS, maxDurationMS, unit.ClipIndex, renderSpec
					defer renderWg.Done()
					if err := r.enqueueLocalizedRender(renderCtx, LocalizedRenderInput{
						RunID: runID, InvalidateCache: req.Invalidates("render"), ParentJobID: exec.JobID, JobID: exec.JobID, FinalJob: req.FinalJob, RequiredExtradataSHA256: finalJobRequiredExtradataSHA256(req),
						SceneID: sceneID, SceneIndex: sceneIndex, Language: lang, Text: text,
						Voiceover: audioRef, SourceLanguage: req.SourceLanguage, SourceText: sourceText,
						ClipID: clipID, ClipAssetID: clipAssetID, ClipSHA256: clipSHA256,
						ClipDurationMS: clipDurationMS, Render: renderSpec,
						SourceInMS: sourceInMS, SourceOutMS: sourceOutMS, PlacementIndex: placementIndex,
						FixedMedia:    scene.ExecutionMode.IsFixedMedia(),
						MaxDurationMS: maxDurationMS,
						ResumeFrom:    r.stagedLocalizedRenderForPlacement(result, sceneID, lang, clipID, placementIndex, sourceInMS*1000, sourceOutMS*1000),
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
					}); err != nil {
						renderErrors <- fmt.Errorf("localized render reused voiceover scene %s language %s failed: %w", sceneID, lang, err)
					}
				})
			}
		}
	}

	// Fixed intro/outro sections have no TTS work item, so dispatch their
	// render matrix from this phase after caption translation is complete.
	for i := range result.Scenes {
		if !result.Scenes[i].ExecutionMode.IsFixedMedia() {
			continue
		}
		renderClock.start(time.Now())
		r.launchFixedMediaRenders(renderCtx, runID, req, routing, exec, result.Scenes[i], renderWg, renderErrors, fixedMediaRenderSink{
			OnRendered: func(rendered contract.LocalizedRenderResult) error {
				return r.recordLocalizedRender(renderCtx, runID, exec, result, rendered)
			},
			OnFailed: func(failure contract.LocalizedRenderFailure) error {
				r.localizedRenderMu.Lock()
				result.LocalizedRenderFailures = append(result.LocalizedRenderFailures, failure)
				r.localizedRenderMu.Unlock()
				return nil
			},
		})
	}

	// Join render callbacks before projecting links and making the final durable
	// snapshot. With overlap enabled, defer that barrier to AudioCompilePhase:
	// the audio compiler receives an isolated result snapshot while render
	// callbacks own the live render projection, so there is no shared-result race.
	renderDone := make(chan struct{})
	concurrent.SafeGo("internal/capabilities/scripts/runner_phase_voiceover_metrics.go:173", func() { renderWg.Wait(); close(renderErrors); close(renderDone) })
	// Freeze the plan identity BEFORE the audio branch starts on its isolated
	// snapshot. Render callbacks may still be appending receipts, so read the
	// live projection under the same mutex they write with (ticket #146).
	r.localizedRenderMu.Lock()
	binding := freezeDAGJoinBinding(result)
	r.localizedRenderMu.Unlock()
	join := &localizedRenderJoin{done: renderDone, errors: renderErrors, cancel: renderCancel, clock: renderClock, runID: runID, exec: exec, voiceoverStep: voiceoverStep, result: result, binding: binding}
	if r.audioRenderOverlap && deferred != nil {
		r.pendingRenderMu.Lock()
		if r.pendingRenderJoins == nil {
			r.pendingRenderJoins = make(map[string]*localizedRenderJoin)
		}
		r.pendingRenderJoins[runID] = join
		r.pendingRenderMu.Unlock()
		*deferred = true
		return true
	}
	return r.finishLocalizedRenderJoin(ctx, join, false)
}

// appendFinalJobPostSegmentScenes mirrors the final-job audio projection for rendering.
func appendFinalJobPostSegmentScenes(result *contract.GenerateResult, req contract.GenerateRequest) {
	if result == nil || !req.FinalJob || len(req.MediaPlan.PostSegments) == 0 {
		return
	}
	projected := finalJobAudioInput(*result, primaryVoiceoverLanguage(req), req.MediaPlan.PostSegments)
	originalByID := make(map[string]contract.Scene, len(result.Scenes))
	for _, scene := range result.Scenes {
		originalByID[scene.ID] = scene
	}
	ordered := make([]contract.Scene, 0, len(projected.Scenes))
	seen := make(map[string]struct{}, len(projected.Scenes))
	for _, scene := range projected.Scenes {
		id := strings.TrimSpace(scene.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if strings.HasPrefix(id, "finaljob-post-segment-") {
			// Keep each clip-only coda in the position projected by
			// finalJobAudioInput, directly after its narration scene. Appending
			// every coda to the end moved all original clip audio after the
			// final epilogue, so the measured editorial gate saw a zero-minute
			// epilogue and rejected otherwise complete longform audio.
			ordered = append(ordered, scene)
			continue
		}
		if original, ok := originalByID[id]; ok {
			// Projection rewrites audio fields for compilation. The render phase
			// needs the original base scene, so use projection for ordering only.
			ordered = append(ordered, original)
		} else {
			ordered = append(ordered, scene)
		}
	}
	for _, scene := range result.Scenes {
		id := strings.TrimSpace(scene.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, scene)
	}
	result.Scenes = ordered
	for i := range result.Scenes {
		result.Scenes[i].Index = i
	}
}

// localizedRenderClock tracks the earliest localized render dispatch in one
// voiceover phase. It is safe for concurrent use by the per-scene enqueue
// goroutines.
type localizedRenderClock struct {
	mu    sync.Mutex
	first time.Time
	last  time.Time
}

func (c *localizedRenderClock) finish(at time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if at.After(c.last) {
		c.last = at
	}
	c.mu.Unlock()
}

func (c *localizedRenderClock) FinishedAt() time.Time {
	if c == nil {
		return time.Time{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

// start records the dispatch instant, keeping the earliest one.
func (c *localizedRenderClock) start(at time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.first.IsZero() || at.Before(c.first) {
		c.first = at
	}
}

// StartedAt returns the earliest recorded dispatch instant, or zero.
func (c *localizedRenderClock) StartedAt() time.Time {
	if c == nil {
		return time.Time{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.first
}

// recordLocalizedRenderStage appends the owner-measured localized_render stage
// when at least one render was dispatched. The stage is marked Independent so
// Breakdown treats it as a sibling of voiceover (overlap is measured, never
// summed as sequential wall).
func recordLocalizedRenderStage(ctx context.Context, clock *localizedRenderClock, finished time.Time, err error) {
	if clock == nil {
		return
	}
	started := clock.StartedAt()
	if started.IsZero() {
		return
	}
	if finished.IsZero() || finished.Before(started) {
		finished = started
	}
	clock.finish(finished)
	kernobs.RecordStage(ctx, kernobs.StageInfo{
		Stage:       kernobs.StageLocalizedRender,
		Independent: true,
	}, started, finished, err)
}

type localizedRenderJoin struct {
	done          <-chan struct{}
	errors        <-chan error
	cancel        context.CancelFunc
	clock         *localizedRenderClock
	runID         string
	exec          ExecutionContext
	voiceoverStep ExecutionStep
	result        *contract.GenerateResult
	binding       dagJoinBinding
}

func (r *Runner) takeLocalizedRenderJoin(runID string) *localizedRenderJoin {
	r.pendingRenderMu.Lock()
	defer r.pendingRenderMu.Unlock()
	join := r.pendingRenderJoins[runID]
	delete(r.pendingRenderJoins, runID)
	return join
}

func (r *Runner) finishLocalizedRenderJoin(ctx context.Context, join *localizedRenderJoin, cancelExpected bool) bool {
	if join == nil {
		return true
	}
	select {
	case <-join.done:
	case <-ctx.Done():
		join.cancel()
		<-join.done // always join child work before releasing run-owned state
	}
	join.cancel()
	var joinErr error
	var renderFailures []error
	for renderErr := range join.errors {
		if cancelExpected {
			continue
		}
		if renderErr != nil {
			renderFailures = append(renderFailures, renderErr)
		}
	}
	if len(renderFailures) > 0 {
		// A render fan-out is one execution attempt. Preserve every failed unit
		// in the diagnostic, but select one stable primary cause and persist one
		// step/run transition. Otherwise N parallel callbacks spend N run retries.
		sort.SliceStable(renderFailures, func(i, j int) bool {
			iCancelled, jCancelled := errors.Is(renderFailures[i], context.Canceled), errors.Is(renderFailures[j], context.Canceled)
			if iCancelled != jCancelled {
				return !iCancelled
			}
			iTransient, jTransient := retry.IsTransient(renderFailures[i]), retry.IsTransient(renderFailures[j])
			if iTransient != jTransient {
				return !iTransient // deterministic causes take precedence over retryable siblings
			}
			return renderFailures[i].Error() < renderFailures[j].Error()
		})
		primary := summarizeRenderFailures(renderFailures)
		for _, failure := range renderFailures {
			if r.log != nil {
				r.log.Warn("localized render unit failed", zap.String("run_id", join.runID), zap.Error(failure))
			}
		}
		joinErr = errors.Join(ErrLocalizedRenderFailure, primary)
		r.failExecutionStepBestEffort(ctx, join.exec, join.voiceoverStep, joinErr)
		r.failRunWithRetry(ctx, join.runID, StageRenderingVideo, joinErr)
	}
	if ctx.Err() != nil && joinErr == nil && !cancelExpected {
		joinErr = ctx.Err()
	}
	if !cancelExpected && joinErr == nil {
		r.localizedRenderMu.Lock()
		receiptErr := join.binding.validateRenderReceipts(join.result)
		r.localizedRenderMu.Unlock()
		if receiptErr != nil {
			joinErr = receiptErr
			r.failRunWithRetry(ctx, join.runID, StageRenderingVideo, receiptErr)
		}
	}
	if cancelExpected && joinErr == nil {
		joinErr = context.Canceled
	}
	recordLocalizedRenderStage(ctx, join.clock, time.Now(), joinErr)
	if run := kernobs.FromContext(ctx); run != nil && join.result != nil {
		join.result.LocalizedRenderAudioOverlapMS = stageOverlapMilliseconds(
			run.Report(), string(kernobs.StageLocalizedRender), string(kernobs.StageRunAudioCompile))
	}
	if cancelExpected {
		return true
	}
	if joinErr != nil {
		return false
	}
	r.localizedRenderMu.Lock()
	for _, rendered := range join.result.LocalizedRenders {
		applyLocalizedRenderLinkLocked(join.result, rendered)
	}
	snapshot, snapshotErr := detachCheckpointResult(join.result)
	r.localizedRenderMu.Unlock()
	if snapshotErr != nil {
		r.log.Warn("voiceover final checkpoint snapshot failed", zap.String("run_id", join.runID), zap.Error(snapshotErr))
	} else if snapshot != nil {
		recordCheckpointFlush()
		_ = r.checkpoint(ctx, join.runID, snapshot)
	}
	return true
}

func stageOverlapMilliseconds(report *kernobs.RunReport, firstName, secondName string) int64 {
	if report == nil {
		return 0
	}
	var first, second *kernobs.StageReport
	for i := range report.Stages {
		stage := &report.Stages[i]
		if stage.Name == firstName {
			first = stage
		}
		if stage.Name == secondName {
			second = stage
		}
	}
	if first == nil || second == nil || first.StartedAt.IsZero() || first.FinishedAt.IsZero() || second.StartedAt.IsZero() || second.FinishedAt.IsZero() {
		return 0
	}
	start := first.StartedAt
	if second.StartedAt.After(start) {
		start = second.StartedAt
	}
	end := first.FinishedAt
	if second.FinishedAt.Before(end) {
		end = second.FinishedAt
	}
	if !end.After(start) {
		return 0
	}
	return end.Sub(start).Milliseconds()
}

const parallelFailureDelimiter = " (parallel render failures: "

type renderFailureSummary struct {
	primary error
	text    string
}

func (e *renderFailureSummary) Error() string { return e.text }
func (e *renderFailureSummary) Unwrap() error { return e.primary }

// Keep the original error chain for policy decisions and cap the durable
// display string. The full per-unit diagnoses are logged before persistence.
func summarizeRenderFailures(failures []error) error {
	const limit = 4096
	primary := failures[0]
	text := primary.Error()
	if len(failures) == 1 && len(text) <= limit {
		return primary
	}
	suffix := fmt.Sprintf("… (%d additional failures)", len(failures)-1)
	if len(text) > limit-len(suffix) {
		end := limit - len(suffix)
		for end > 0 && text[end]&0xc0 == 0x80 {
			end--
		}
		return &renderFailureSummary{primary, text[:end] + suffix}
	}
	var details strings.Builder
	for i, err := range failures[1:] {
		msg := err.Error()
		if len(text)+len(parallelFailureDelimiter)+details.Len()+len(msg)+40 > limit {
			if details.Len() == 0 {
				return &renderFailureSummary{primary, text + suffix}
			}
			fmt.Fprintf(&details, "; … %d omitted", len(failures)-1-i)
			break
		}
		if i > 0 {
			details.WriteString("; ")
		}
		details.WriteString(msg)
	}
	return &renderFailureSummary{primary, text + parallelFailureDelimiter + details.String() + ")"}
}
