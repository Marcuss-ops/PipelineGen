package scriptgeneration

import (
	"context"
	"errors"
	"fmt"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"strings"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

func (c *sceneReadyCoordinator) wait(ctx context.Context, scenes []contract.Scene) ([]contract.Scene, *contract.TranslationPipelineMetrics, *contract.AudioPipelineMetrics, error) {
	// Some direct unit tests construct the coordinator literal without the
	// constructor. Give them the same cancellable context the runner wires.
	if c.ctx == nil {
		c.ctx = ctx
	}
	if c.cancel == nil {
		c.ctx, c.cancel = context.WithCancel(c.ctx)
	}
	defer c.cancel()
	c.mu.Lock()
	if plan := renderunits.ExpectedRenderUnits(c.req, scenes); plan > c.plannedRenders {
		c.plannedRenders = plan
	}
	c.mu.Unlock()
	// The three barriers below have completely different owners and failure
	// modes (TTS provider, NLP analysis, GPU render fan-out). Report each one
	// by name so an operator watching the heartbeat knows which wait is
	// blocked without reconstructing it from other processes' logs.
	c.observeWait("scene_ready_wait_tts", 0, len(scenes))
	// Wait for all scene processors (translation + TTS) to finish.
	done := make(chan struct{})
	concurrent.SafeGo("internal/capabilities/scripts/scene_ready_coordinator_split.go:40", func() { c.wg.Wait(); close(done) })
	select {
	case <-done:
	case <-ctx.Done():
		return nil, nil, nil, ctx.Err()
	}
	c.observeWait("scene_ready_wait_nlp", 0, len(scenes))
	nlpDone := make(chan struct{})
	concurrent.SafeGo("internal/capabilities/scripts/scene_ready_coordinator_split.go:48", func() { c.nlpWg.Wait(); close(nlpDone) })
	select {
	case <-nlpDone:
	case <-ctx.Done():
		return nil, nil, nil, ctx.Err()
	}
	// Streaming scene workers may finish in any order. Do not let a successful
	// early scene submit render work while a later scene's TTS/source gate is
	// still unresolved or has failed.
	c.mu.Lock()
	var gateErr error
	if len(c.errors) > 0 {
		gateErr = c.errors[0]
	} else if len(c.nlpErrors) > 0 {
		gateErr = c.nlpErrors[0]
	}
	c.mu.Unlock()
	if gateErr != nil {
		return nil, nil, nil, gateErr
	}
	c.dispatchPendingRenders()
	// Wait for all async render goroutines to finish so renderedVideos()
	// and renderFailures() are complete when the caller collects them.
	// Report the render barrier once on entry, on every tick while blocked,
	// and once with the terminal count. A repeated (completed,total) pair is
	// suppressed so an idle barrier does not emit duplicate lines.
	lastCompleted, lastTotal := -1, -1
	reportRenders := func() {
		completed, total := c.renderProgress()
		if completed == lastCompleted && total == lastTotal {
			return
		}
		lastCompleted, lastTotal = completed, total
		c.observeWait("scene_ready_wait_localized_renders", completed, total)
	}
	reportRenders()
	renderDone := make(chan struct{})
	concurrent.SafeGo("internal/capabilities/scripts/scene_ready_coordinator_split.go:85", func() { c.renderWg.Wait(); close(renderDone) })
	ticker := time.NewTicker(sceneReadyRenderWaitReportInterval)
	defer ticker.Stop()
renderWait:
	for {
		select {
		case <-renderDone:
			break renderWait
		case <-c.ctx.Done():
			// An internal fail-fast cancel must surface the first definitive
			// unit failure, not the cancellation it triggered.
			if c.hasFatal() {
				c.mu.Lock()
				err := c.errors[0]
				c.mu.Unlock()
				return nil, nil, nil, err
			}
			return nil, nil, nil, c.ctx.Err()
		case <-ticker.C:
			reportRenders()
		}
	}
	reportRenders()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.errors) > 0 {
		return nil, nil, nil, c.errors[0]
	}
	if len(c.nlpErrors) > 0 {
		return nil, nil, nil, c.nlpErrors[0]
	}
	ordered := make([]contract.Scene, len(scenes))
	for i := range scenes {
		value, ok := c.results[scenes[i].Index]
		if !ok {
			return nil, nil, nil, fmt.Errorf("scene ready coordinator missing scene %d", scenes[i].Index)
		}
		ordered[i] = value
		if byLanguage := c.localized[scenes[i].Index]; len(byLanguage) > 0 {
			ordered[i].LocalizedAnnotations = byLanguage
		}
	}
	var translation, voiceover kernobs.OperationSummary
	dbCacheHits := 0
	for i := range ordered {
		for _, ref := range ordered[i].Voiceover {
			if ref.Cached {
				dbCacheHits++
			}
		}
	}
	if run := kernobs.FromContext(ctx); run != nil {
		report := run.Report()
		translation = kernobs.SummarizeOperations(report, "translation", "translate")
		voiceover = kernobs.SummarizeOperations(report, "voiceover", "synthesize")
		// Cache-hit acquisitions still emit a synthesize observation but
		// never reach the TTS provider: subtract them so TTSCalls counts
		// real provider synthesis calls.
		if fresh := voiceover.Calls - int64(dbCacheHits); fresh > 0 {
			voiceover.Calls = fresh
		} else {
			voiceover.Calls = 0
		}
	}
	if translation.Calls == 0 {
		translation.Calls = int64(c.transCalls)
	}
	if voiceover.Calls == 0 && dbCacheHits < c.ttsCalls {
		// Unbound run fallback: count only the fresh (non-cached)
		// acquisitions so a fully-served warm stream reports 0.
		voiceover.Calls = int64(c.ttsCalls - dbCacheHits)
	}
	// Make the streamed fan-out legible: a run's TTS count is
	// (scenes that requested TTS × voiceover languages), NOT a duplicated
	// fan-out. The batch voiceover phase logs its own grid; the streaming path
	// owns the runs that actually overlap the LLM, so it must state the same
	// fact — otherwise "N scenes but 2N syntheses" reads as a phantom double
	// dispatch during a cost investigation instead of the languages the caller
	// requested.
	c.runner.log.Info("voiceover dispatch audit (streaming scene-ready)",
		zap.String("run_id", c.runID),
		zap.Int("scenes", len(ordered)),
		zap.Int("accepted_voiceovers", c.ttsCalls),
		zap.Int("tts_calls", int(voiceover.Calls)),
		zap.Int("voiceover_db_cache_hits", dbCacheHits),
	)
	return ordered, &contract.TranslationPipelineMetrics{Calls: int(translation.Calls), Concurrency: c.runner.translationConcurrency, WallMS: translation.WallMs}, &contract.AudioPipelineMetrics{TTSCalls: int(voiceover.Calls), TTSMS: voiceover.TotalMs, VoiceoverDBCacheHits: dbCacheHits}, nil
}

// observeWait notifies the current barrier without coupling the coordinator
// to the runner's stageHeartbeat. A nil observer is a no-op.
func (c *sceneReadyCoordinator) observeWait(operation string, completed, total int) {
	if c == nil || c.waitObserver == nil {
		return
	}
	c.waitObserver(operation, completed, total)
}

// renderProgress returns the render barrier's (completed, dispatched) pair
// under the coordinator mutex. Failures count as completed: the barrier is
// about work that reached a terminal outcome, not about success.
func (c *sceneReadyCoordinator) renderProgress() (int, int) {
	snap := c.renderProgressSnapshot()
	return snap.Terminal(), snap.Total
}

// renderProgressSnapshot is the structured SG-41 view of the fan-out. The
// denominator is max(full initial plan, real dispatches, terminal units): a
// coalesced fan-out can certify more callbacks than the dispatcher counted,
// but it can never make the display claim completed > total.
func (c *sceneReadyCoordinator) renderProgressSnapshot() renderProgressSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	reused := 0
	for _, rendered := range c.rendered {
		if rendered.Reused {
			reused++
		}
	}
	snap := renderProgressSnapshot{
		Completed: len(c.rendered) - reused,
		Reused:    reused,
		Failed:    len(c.failures),
		Total:     c.plannedRenders,
	}
	if c.rendersDispatched > snap.Total {
		snap.Total = c.rendersDispatched
	}
	if snap.Terminal() > snap.Total {
		snap.Total = snap.Terminal()
	}
	return snap
}

// renderedVideos returns the certified produced videos accumulated from the
// streaming fan-out, in submission order. The runner merges them into the run
// result once the stream joins so the produced MP4s are never orphaned from
// the run that produced them.
func (c *sceneReadyCoordinator) renderedVideos() []contract.LocalizedRenderResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]contract.LocalizedRenderResult(nil), c.rendered...)
}

func (c *sceneReadyCoordinator) renderFailures() []contract.LocalizedRenderFailure {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]contract.LocalizedRenderFailure(nil), c.failures...)
}

// sealedSceneDurationMS seals one scene after TTS. A bound clip owns the
// visual span: the explicit editorial duration wins and the voiceover is
// mixed inside it, so a full-length clip is never truncated by a short
// lead-in (CODEX-07). A scene without a clip has no visual span to protect:
// the measured voiceover is the timeline, but a supplied window within the
// editorial-silence allowance is preserved and a 4-5s tail is discarded
// (CODEX-09).
func sealedSceneDurationMS(explicitMS int64, mode capabilityaudio.AudioMode, clipPresent bool, voiceoverSeconds float64) int64 {
	if clipPresent {
		if explicitMS > 0 {
			return explicitMS
		}
		if voiceoverSeconds > 0 && mode == capabilityaudio.AudioModeCombinedTimeline {
			return int64(voiceoverSeconds*1000 + 0.5)
		}
		return explicitMS
	}
	if voiceoverSeconds > 0 && (mode == capabilityaudio.AudioModeCombinedTimeline || !clipPresent) {
		measuredMS := int64(voiceoverSeconds*1000 + 0.5)
		if explicitMS <= 0 || measuredMS > explicitMS {
			return measuredMS
		}
		if explicitMS-measuredMS > sceneEditorialSilenceAllowanceUS/1000 {
			return measuredMS
		}
		return explicitMS
	}
	return explicitMS
}

// ErrSceneReadyRenderEnqueueFailed marks a render unit that the coordinator
// could not hand to the renderer at all. It is distinct from a render that was
// accepted and then failed: no dependent work may be dispatched after this
// verdict, and the parent must see it without waiting for a manual cancel.
var ErrSceneReadyRenderEnqueueFailed = errors.New("LOCALIZED_RENDER_ENQUEUE_FAILED")

// stable code for the durable run ledger. The concrete cause stays in the
// wrapped message so the classifier can still separate deterministic plan
// defects from renderer transport faults.
type sceneReadyRenderEnqueueError struct{ cause error }

func newSceneReadyRenderEnqueueError(cause error) error {
	if cause == nil {
		return ErrSceneReadyRenderEnqueueFailed
	}
	return &sceneReadyRenderEnqueueError{cause: cause}
}

func (e *sceneReadyRenderEnqueueError) Error() string {
	return ErrSceneReadyRenderEnqueueFailed.Error() + ": " + e.cause.Error()
}

func (e *sceneReadyRenderEnqueueError) Unwrap() []error {
	if e == nil || e.cause == nil {
		return []error{ErrSceneReadyRenderEnqueueFailed}
	}
	return []error{ErrSceneReadyRenderEnqueueFailed, e.cause}
}
func (e *sceneReadyRenderEnqueueError) StableFailureCode() string {
	if e != nil && e.cause != nil {
		var transient *retry.TransientInfrastructureError
		message := strings.ToLower(e.cause.Error())
		// A renderer transport fault is infrastructure and stays retryable
		// under the historic code. Only a deterministic enqueue verdict gets
		// the new stable identity (SG-11).
		if errors.As(e.cause, &transient) || strings.Contains(message, "ipc dial") ||
			strings.Contains(message, "ipc timeout") || strings.Contains(message, "connection refused") {
			return "LOCALIZED_RENDER_FAILED"
		}
	}
	return "LOCALIZED_RENDER_ENQUEUE_FAILED"
}
