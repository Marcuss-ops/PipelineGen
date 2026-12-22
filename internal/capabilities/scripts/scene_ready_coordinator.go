package scriptgeneration

import (
	"context"
	"errors"
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	"sort"
	"strings"
	"sync"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

// sceneReadyCoordinator owns the asynchronous SceneTextReady downstream
// pipeline. Generation submits immutable scenes and continues; each scene's
// translation and TTS work is joined only when the stream ends.
type sceneReadyCoordinator struct {
	runner  *Runner
	runID   string
	req     contract.GenerateRequest
	routing scriptpkg.ArtifactRoutingContext
	ctx     context.Context
	// cancel is called by the first definitive render-enqueue failure. It
	// stops dependent dispatch and lets wait() surface the real cause instead
	// of a bare context.Canceled.
	cancel context.CancelFunc
	exec   ExecutionContext

	mu             sync.Mutex
	results        map[int]contract.Scene
	errors         []error
	pendingRenders []pendingSceneLocalizedRender
	pendingFixed   []contract.Scene
	wg             sync.WaitGroup
	nlpWg          sync.WaitGroup
	renderWg       sync.WaitGroup
	started        time.Time
	transCalls     int
	ttsCalls       int

	// translationSlots and ttsSlots are the coordinator's own bounded pools.
	// A (scene, language) task acquires a translation slot only for its own
	// target text and a TTS slot only for its own synthesis, never both at
	// once, so the two certified pool widths stay enforced independently
	// while a scene's languages advance independently of each other.
	translationSlots concurrent.Semaphore
	ttsSlots         concurrent.Semaphore

	// rendered accumulates the certified produced videos of the localized
	// render fan-out fired from this coordinator's scene workers. The runner
	// merges them into the run result once the stream joins (the coordinator
	// has no result pointer of its own).
	rendered  []contract.LocalizedRenderResult
	failures  []contract.LocalizedRenderFailure
	localized map[int]map[contract.Language]*scriptpkg.SceneAnnotations
	nlpErrors []error
	nlpSlots  concurrent.Semaphore

	// rendersDispatched counts the localized render units this coordinator
	// spawned (scene fan-out + fixed-media fan-out). Every increment goes
	// through recordRenderDispatched, the same point that binds an OnRendered/
	// OnFailed sink, so the denominator can never be guessed twice (SG-41).
	rendersDispatched int
	// plannedRenders is the full intro+body matrix computed once when wait()
	// starts. The denominator must not jump from 5 to 124 while the fan-out is
	// already running: the initial display is the entire plan.
	plannedRenders int

	// waitObserver receives the barrier the wait is currently parked on.
	// It is nil-safe: tests and callers that do not own a heartbeat leave it
	// unset, and the coordinator stays decoupled from the runner's stage.
	waitObserver func(operation string, completed, total int)
}

type pendingSceneLocalizedRender struct {
	sceneIndex int
	language   contract.Language
	input      LocalizedRenderInput
}

// sceneReadyRenderWaitReportInterval is how often the render barrier
// re-reports its progress while it is blocked. A longform render fan-out can
// last minutes; the stage heartbeat alone cannot say whether the barrier is
// moving, so this cadence is intentionally coarser than the heartbeat and
// never becomes a per-render log line.
//
// It is a var so a test can shorten it; production never assigns it.
var sceneReadyRenderWaitReportInterval = 25 * time.Second

// sceneLanguageOutcome is the per-language result of the fan-out. The
// coordinator applies it to the scene after the join, so the scene's Text and
// Voiceover maps keep exactly one writer.
type sceneLanguageOutcome struct {
	lang       contract.Language
	text       string
	translated bool
	audioRef   contract.AudioReference
}

// poolSize falls back to the certified default when a configured pool width is
// missing. It keeps the semaphore constructor's >= 1 precondition explicit at
// the call site instead of panicking on a zero-width pool.
func poolSize(value, fallback int) int {
	if value < 1 {
		return fallback
	}
	return value
}

func newSceneReadyCoordinator(ctx context.Context, runner *Runner, runID string, req contract.GenerateRequest, routing scriptpkg.ArtifactRoutingContext, exec ExecutionContext) *sceneReadyCoordinator {
	workCtx, cancel := context.WithCancel(ctx)
	return &sceneReadyCoordinator{
		ctx:       workCtx,
		cancel:    cancel,
		runner:    runner,
		runID:     runID,
		req:       req,
		routing:   routing,
		exec:      exec,
		results:   make(map[int]contract.Scene),
		localized: make(map[int]map[contract.Language]*scriptpkg.SceneAnnotations),
		nlpSlots:  concurrent.NewSemaphore(poolSize(runner.nlpConcurrency, DefaultNLPConcurrency)),
		started:   time.Now(),

		translationSlots: concurrent.NewSemaphore(poolSize(runner.translationConcurrency, DefaultTranslationConcurrency)),
		ttsSlots:         concurrent.NewSemaphore(poolSize(runner.ttsConcurrency, DefaultTTSConcurrency)),
	}
}

// languageWorkers sizes the per-scene (scene, language) task pool: one worker
// per translation slot plus one per TTS slot. Both pools can therefore be
// saturated at the same time (which is the point of removing the barrier)
// without any worker holding two slots at once.
func (c *sceneReadyCoordinator) languageWorkers(needsTTS bool) int {
	workers := c.translationSlots.Cap()
	if needsTTS {
		workers += c.ttsSlots.Cap()
	}
	return workers
}

// translateLanguage runs one measured target-language translation under the
// coordinator's translation pool. The slot is released before the caller moves
// on to TTS, so a task never holds two pools at once and no cycle can form.
//
// §7.3 trace: the four instants are the real pool lifecycle — readyAt (the
// scene's text-ready boundary, supplied by the caller), enqueued (task
// dispatch), started (slot acquired), completed (translation returned) — so
// the recorded queue wait is the pool contention, never a guess.
func (c *sceneReadyCoordinator) translateLanguage(ctx context.Context, itemIdx int, sceneID string, lang contract.Language, sourceText string, readyAt time.Time) (string, error) {
	enqueuedAt := time.Now().UTC()
	if err := c.translationSlots.AcquireCtx(ctx); err != nil {
		return "", err
	}
	defer c.translationSlots.Release()
	startedAt := time.Now().UTC()

	var value string
	err := kernobs.MeasureOperation(ctx, kernobs.OperationInfo{
		Stage: "translation", Component: "translator", Operation: "translate", Provider: string(lang),
		WorkerID: fmt.Sprintf("translation-%d", itemIdx), MetadataJSON: fmt.Sprintf("{\"scene_id\":%q,\"language\":%q}", sceneID, lang),
	}, func(measureCtx context.Context) error {
		var err error
		value, err = c.runner.translator.Translate(measureCtx, TranslationInput{SceneID: sceneID, SourceLanguage: c.req.SourceLanguage, TargetLanguage: lang, SourceText: sourceText})
		return err
	})
	recordSceneStage(ctx, sceneID, kernobs.SceneStageTranslation, kernobs.SceneStageTimes{
		ReadyAt: readyAt, EnqueuedAt: enqueuedAt, StartedAt: startedAt, CompletedAt: time.Now().UTC(),
	}, string(lang), err)
	if err != nil {
		return "", fmt.Errorf("translate ready scene %s to %s: %w", sceneID, lang, err)
	}
	return value, nil
}

// synthesizeLanguage runs one measured voiceover synthesis under the
// coordinator's TTS pool. The text is the value produced for THIS language
// (translated or already present), never a shared map read.
//
// §7.3 trace: readyAt is the instant THIS language's text became final (its
// translation for target languages, the scene text-ready boundary for the
// source language) — the TTS lane chains to it in the critical path.
func (c *sceneReadyCoordinator) synthesizeLanguage(ctx context.Context, itemIdx int, sceneID string, lang contract.Language, text string, readyAt time.Time) (contract.AudioReference, error) {
	enqueuedAt := time.Now().UTC()
	if err := c.ttsSlots.AcquireCtx(ctx); err != nil {
		return contract.AudioReference{}, err
	}
	defer c.ttsSlots.Release()
	startedAt := time.Now().UTC()

	var audioRef contract.AudioReference
	err := kernobs.MeasureOperation(ctx, kernobs.OperationInfo{
		Stage: "voiceover", Component: kernobs.ComponentTTS, Operation: kernobs.OperationSynthesize, Provider: string(lang),
		WorkerID: fmt.Sprintf("tts-%d", itemIdx), MetadataJSON: fmt.Sprintf("{\"scene_id\":%q,\"language\":%q}", sceneID, lang),
	}, func(measureCtx context.Context) error {
		var err error
		audioRef, err = c.runner.voiceoverGen.Generate(measureCtx, VoiceoverInput{RunID: c.runID, SceneID: sceneID, Language: lang, Text: text, Project: c.routing.Project, VoiceoverFolderID: c.routing.VoiceoverFolderID, TTSRate: c.req.TTSRate, Timing: c.req.Timing, ForceSynthesis: c.req.ForceRefresh})
		return err
	})
	recordSceneStage(ctx, sceneID, kernobs.SceneStageTTS, kernobs.SceneStageTimes{
		ReadyAt: readyAt, EnqueuedAt: enqueuedAt, StartedAt: startedAt, CompletedAt: time.Now().UTC(),
	}, string(lang), err)
	return audioRef, err
}

func (c *sceneReadyCoordinator) submit(scene contract.Scene) {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		out, err := c.process(scene)
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil {
			c.errors = append(c.errors, err)
			return
		}
		c.results[scene.Index] = out
	}()
}

// processFixedDisplayText translates a fixed-media scene's display text into
// every target language (Intro V2 subtitle surface). It performs translation
// ONLY: no TTS, no voiceover, no audio intents. The render fan-out is launched
// immediately after this translation completes, one unit per bound clip.
type sceneLanguagePipeline struct {
	explicitDurationMS int64
	mode               capabilityaudio.AudioMode
	needsTTS           bool
	sourceText         string
	work               []sceneLanguageWork
	translationWork    int
	voiceoverLanguages []contract.Language
}

func (c *sceneReadyCoordinator) process(scene contract.Scene) (contract.Scene, error) {
	out := scene
	if out.ExecutionMode.IsFixedMedia() {
		translated, err := c.processFixedDisplayText(out)
		if err != nil {
			return contract.Scene{}, err
		}
		c.launchFixedMediaRenders(translated)
		return translated, nil
	}
	if !out.ExecutionMode.AllowsTranslation() || !out.ExecutionMode.AllowsTTS() || !out.ExecutionMode.AllowsGeneratedAudio() {
		return out, nil
	}
	pipeline, err := c.prepareSceneLanguagePipeline(&out)
	if err != nil {
		return contract.Scene{}, err
	}
	outcomes, err := c.runSceneLanguagePipeline(out, pipeline)
	if err != nil {
		return contract.Scene{}, err
	}
	joinStartedAt := time.Now().UTC()
	if err := c.applySceneTranslations(&out, outcomes, pipeline.translationWork); err != nil {
		return contract.Scene{}, err
	}
	if !pipeline.needsTTS {
		return out, nil
	}
	if err := c.applySceneVoiceovers(&out, outcomes, pipeline, joinStartedAt); err != nil {
		return contract.Scene{}, err
	}
	return out, nil
}

func (c *sceneReadyCoordinator) prepareSceneLanguagePipeline(out *contract.Scene) (sceneLanguagePipeline, error) {
	pipeline := sceneLanguagePipeline{
		explicitDurationMS: out.DurationMS,
		voiceoverLanguages: c.req.VoiceoverLanguages,
	}
	if out.Text == nil {
		out.Text = make(map[contract.Language]string)
	}
	langs := requestedSceneLanguages(c.req.SourceLanguage, c.req.Languages)
	pipeline.work = buildSceneLanguageWork(langs, nil, c.req.SourceLanguage)
	for _, item := range pipeline.work {
		if item.NeedsTranslation {
			pipeline.translationWork++
		}
	}
	pipeline.sourceText = out.Text[c.req.SourceLanguage]
	mode, err := capabilityaudio.ResolveAudioMode(c.req.Audio, false)
	if err != nil {
		return sceneLanguagePipeline{}, err
	}
	pipeline.mode = mode
	pipeline.needsTTS = (mode == capabilityaudio.AudioModeChunkedVoiceover || mode == capabilityaudio.AudioModeCombinedTimeline) && c.runner.voiceoverGen != nil
	if pipeline.needsTTS && strings.TrimSpace(c.routing.Project) == "" {
		return sceneLanguagePipeline{}, fmt.Errorf("voiceover publishing requires a resolved Project")
	}
	if pipeline.translationWork > 0 {
		out.TranslationStartedAt = time.Now().UTC()
	}
	if pipeline.needsTTS {
		out.TTSStartedAt = time.Now().UTC()
	}
	return pipeline, nil
}

func (c *sceneReadyCoordinator) runSceneLanguagePipeline(out contract.Scene, pipeline sceneLanguagePipeline) ([]sceneLanguageOutcome, error) {
	voiceoverFilter := newVoiceoverLanguageFilter(pipeline.voiceoverLanguages)
	return concurrent.Map(c.ctx, pipeline.work, c.languageWorkers(pipeline.needsTTS), func(ctx context.Context, itemIdx int, item sceneLanguageWork) (sceneLanguageOutcome, error) {
		res := sceneLanguageOutcome{lang: item.Lang, text: out.Text[item.Lang]}
		textFinalAt := out.TextReadyAt
		if item.Lang != c.req.SourceLanguage {
			translated, err := c.translateLanguage(ctx, itemIdx, out.ID, item.Lang, pipeline.sourceText, out.TextReadyAt)
			if err != nil {
				return sceneLanguageOutcome{}, err
			}
			res.text = translated
			res.translated = true
			textFinalAt = time.Now().UTC()
		}
		c.launchLocalizedNLP(out, item.Lang, res.text)
		if pipeline.needsTTS && voiceoverFilter.Allows(item.Lang) {
			audioRef, err := c.synthesizeLanguage(ctx, itemIdx, out.ID, item.Lang, res.text, textFinalAt)
			if err != nil {
				return sceneLanguageOutcome{}, fmt.Errorf("TTS ready scene %s: %w", out.ID, err)
			}
			res.audioRef = audioRef
		}
		return res, nil
	})
}

func (c *sceneReadyCoordinator) applySceneTranslations(out *contract.Scene, outcomes []sceneLanguageOutcome, translationWork int) error {
	for _, res := range outcomes {
		if res.translated {
			out.Text[res.lang] = res.text
		}
	}
	for _, res := range outcomes {
		if res.lang == c.req.SourceLanguage && res.audioRef.ID != "" {
			resolveEstimatedNarrationWindow(out, ttsDurationMS(res.audioRef.Duration))
			break
		}
	}
	for _, res := range outcomes {
		if !res.translated {
			continue
		}
		if err := c.runner.recordArtifactOperation(c.ctx, c.exec, ArtifactOperation{
			OperationID: artifactOperationID(c.exec.Attempt, OperationTranslation, out.ID, string(res.lang)),
			Kind:        OperationTranslation, SceneID: out.ID, Language: res.lang, Status: "COMPLETED",
		}); err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.transCalls += translationWork
	c.mu.Unlock()
	return nil
}

func (c *sceneReadyCoordinator) applySceneVoiceovers(out *contract.Scene, outcomes []sceneLanguageOutcome, pipeline sceneLanguagePipeline, joinStartedAt time.Time) error {
	// Post-TTS / pre-render gate (postmortem 04): no language may render a
	// narration longer than the fixed source clip it is bound to.
	for _, res := range outcomes {
		if res.audioRef.ID == "" {
			continue
		}
		if err := validateNarrationVisualCoverage(*out, ttsDurationMS(res.audioRef.Duration)); err != nil {
			return fmt.Errorf("scene %s lang %s: %w", out.ID, res.lang, err)
		}
	}
	if out.Voiceover == nil {
		out.Voiceover = make(map[contract.Language]contract.AudioReference)
	}
	// Seal the scene's duration BEFORE dispatching any render. The render
	// window is derived from this duration (`narratedRenderWindowMS`), and a
	// narration scene that still carries DurationMS=0 renders the WHOLE
	// source clip instead of its voiceover window. On the 2026-12-09 longform
	// that made every bridge render the full 60 s clip — byte-identical to
	// the cutaway of the same clip, so the same plan revision was rendered
	// twice (once per scene). Sealing first keeps the bridge at its ~12 s
	// voiceover window and the two scenes distinct.
	if len(outcomes) > 0 {
		explicitDurationMS := pipeline.explicitDurationMS
		if out.Clip != nil && out.Clip.SourceWindowEstimated {
			explicitDurationMS = 0
		}
		sealedAudioDuration := outcomes[0].audioRef.Duration
		for _, res := range outcomes {
			if res.lang == c.req.SourceLanguage && res.audioRef.ID != "" {
				sealedAudioDuration = res.audioRef.Duration
				break
			}
		}
		out.DurationMS = sealedSceneDurationMS(explicitDurationMS, pipeline.mode, out.Clip != nil, sealedAudioDuration)
		if out.DurationMS > 0 && explicitDurationMS <= 0 {
			out.DurationUS = out.DurationMS * 1000
		}
	}
	voiceoverCalls := 0
	for _, res := range outcomes {
		if res.audioRef.ID == "" {
			continue
		}
		voiceoverCalls++
		out.Voiceover[res.lang] = res.audioRef
		if res.lang == c.req.SourceLanguage {
			attachSceneVoiceoverIntent(out, res.audioRef)
		}
		if err := c.dispatchSceneLocalizedRender(*out, res.lang, res.audioRef); err != nil {
			return err
		}
		if err := c.runner.recordArtifactOperation(c.ctx, c.exec, ArtifactOperation{
			OperationID: artifactOperationID(c.exec.Attempt, OperationTTS, out.ID, string(res.lang)),
			Kind:        OperationTTS, SceneID: out.ID, Language: res.lang,
			AssetID: out.Voiceover[res.lang].ID, Status: "COMPLETED",
		}); err != nil {
			return err
		}
	}
	if voiceoverCalls > 0 {
		out.TTSCompletedAt = time.Now().UTC()
		recordSceneStage(c.ctx, out.ID, kernobs.SceneStageAudio, kernobs.SceneStageTimes{
			StartedAt: joinStartedAt, CompletedAt: out.TTSCompletedAt,
		}, string(c.req.SourceLanguage), nil)
	}
	c.mu.Lock()
	c.ttsCalls += voiceoverCalls
	c.mu.Unlock()
	return nil
}

func (c *sceneReadyCoordinator) dispatchSceneLocalizedRender(scene contract.Scene, lang contract.Language, audioRef contract.AudioReference) error {
	if len(RenderUnitsForScene(scene)) == 0 {
		return nil
	}
	renderText := scene.Text[lang]
	if strings.TrimSpace(renderText) == "" {
		renderText = scene.Text[c.req.SourceLanguage]
	}
	renderSourceText := scene.Text[c.req.SourceLanguage]
	if strings.TrimSpace(renderSourceText) == "" {
		renderSourceText = renderText
	}
	if strings.TrimSpace(renderSourceText) == "" {
		renderSourceText = c.req.Source.SourceText
		renderText = renderSourceText
	}
	clipID, clipAssetID, clipSHA256, clipDurationMS := localizedRenderClipFields(scene)
	units := RenderUnitsForScene(scene)
	maxDurationMS := timeline.NarratedRenderWindowMS(scene)
	if len(units) == 1 && renderunits.LocalizedRenderUnitWindowIsEstimated(units[0]) && audioRef.Duration > 0 && !scene.ExecutionMode.IsFixedMedia() {
		measuredScene := scene
		measuredMS := ttsDurationMS(audioRef.Duration)
		measuredScene.DurationMS = measuredMS
		measuredScene.DurationUS = measuredMS * 1000
		maxDurationMS = timeline.NarratedRenderWindowMS(measuredScene)
	}
	sourceInMS, sourceOutMS, placementIndex := int64(0), int64(0), 0
	if len(units) > 0 {
		sourceInMS, sourceOutMS, _ = renderunits.LocalizedRenderUnitWindowForNarration(units[0], maxDurationMS)
		placementIndex = units[0].ClipIndex
	}
	renderSpec := sceneRenderSpec(c.req, scene)
	sceneID, sceneIndex := scene.ID, scene.Index
	// Build the immutable render request now, while this scene's measured TTS
	// and source window are available, but defer dispatch until every streamed
	// scene has passed its post-TTS gate.
	input := LocalizedRenderInput{
		RunID: c.runID, InvalidateCache: c.req.Invalidates("render"), FinalJob: c.req.FinalJob, RequiredExtradataSHA256: finalJobRequiredExtradataSHA256(c.req), ParentJobID: c.exec.JobID, JobID: c.exec.JobID,
		SceneID: sceneID, SceneIndex: sceneIndex, Language: lang, Text: renderText,
		Voiceover: audioRef, SourceLanguage: c.req.SourceLanguage, SourceText: renderSourceText,
		ClipID: clipID, ClipAssetID: clipAssetID, ClipSHA256: clipSHA256, ClipDurationMS: clipDurationMS,
		SourceInMS: sourceInMS, SourceOutMS: sourceOutMS, PlacementIndex: placementIndex,
		MaxDurationMS: maxDurationMS,
		Render:        renderSpec,
		FixedMedia:    scene.ExecutionMode.IsFixedMedia(),
		OnRendered: func(rendered contract.LocalizedRenderResult) error {
			c.mu.Lock()
			c.rendered = append(c.rendered, rendered)
			c.mu.Unlock()
			return c.runner.recordLocalizedRender(c.ctx, c.runID, c.exec, nil, rendered)
		},
		OnFailed: func(failure contract.LocalizedRenderFailure) error {
			c.mu.Lock()
			c.failures = append(c.failures, failure)
			c.mu.Unlock()
			return nil
		},
	}
	c.mu.Lock()
	c.pendingRenders = append(c.pendingRenders, pendingSceneLocalizedRender{sceneIndex: sceneIndex, language: lang, input: input})
	c.mu.Unlock()
	return nil
}

// launchFixedMediaRenders starts the localized render matrix for a fixed
// intro/outro after its display text has been translated, and collects the
// outcomes into the coordinator's own slices. The matrix itself is owned by
// Runner.launchFixedMediaRenders: this method only supplies the collector, so
// the streaming path and the batch voiceover phase cannot drift into two
// different fan-outs (one of which used to dispatch nothing at all).
func (c *sceneReadyCoordinator) launchFixedMediaRenders(scene contract.Scene) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pendingFixed = append(c.pendingFixed, scene)
	c.mu.Unlock()
}

// recordFatal stores the FIRST definitive failure and cancels the remaining
// dependent work. Later cancellations cannot overwrite the useful cause.
func (c *sceneReadyCoordinator) recordFatal(err error) {
	if c == nil || err == nil {
		return
	}
	c.mu.Lock()
	if len(c.errors) == 0 {
		c.errors = append(c.errors, err)
	}
	c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
}

func (c *sceneReadyCoordinator) hasFatal() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.errors) > 0
}

func (c *sceneReadyCoordinator) dispatchPendingRenders() {
	if c.hasFatal() {
		// The first failed enqueue already canceled the work context. Do not
		// send any further unit to the renderer after a definitive failure.
		return
	}
	c.mu.Lock()
	regular := append([]pendingSceneLocalizedRender(nil), c.pendingRenders...)
	fixed := append([]contract.Scene(nil), c.pendingFixed...)
	c.pendingRenders = nil
	c.pendingFixed = nil
	c.mu.Unlock()
	sort.SliceStable(regular, func(i, j int) bool {
		if regular[i].sceneIndex != regular[j].sceneIndex {
			return regular[i].sceneIndex < regular[j].sceneIndex
		}
		return regular[i].language < regular[j].language
	})
	sort.SliceStable(fixed, func(i, j int) bool { return fixed[i].Index < fixed[j].Index })
	for _, scene := range fixed {
		if c.hasFatal() {
			break
		}
		c.launchFixedMediaRenderNow(scene)
	}
	for _, pending := range regular {
		if c.hasFatal() {
			break
		}
		c.enqueueSceneLocalizedRender(pending.input)
	}
}

// recordRenderDispatched is the SINGLE counter increment for the render
// fan-out. Both the regular enqueue path and the fixed-media sink call it at
// the moment an OnRendered/OnFailed sink is bound, so one dispatched unit
// always accounts for exactly one terminal callback (SG-41).
func (c *sceneReadyCoordinator) recordRenderDispatched() {
	c.mu.Lock()
	c.rendersDispatched++
	c.mu.Unlock()
}

func (c *sceneReadyCoordinator) enqueueSceneLocalizedRender(input LocalizedRenderInput) {
	c.recordRenderDispatched()
	// Enqueue synchronously: a definitive refusal must be known before the
	// next unit is handed to the renderer. The enqueue call only publishes
	// work (the GPU wait happens in the render barrier), so this does not
	// serialize the expensive part of the fan-out.
	c.renderWg.Add(1)
	err := c.runner.enqueueLocalizedRender(c.ctx, input)
	c.renderWg.Done()
	if err == nil {
		return
	}
	c.runner.log.Error("streaming localized render enqueue failed", zap.String("scene_id", input.SceneID), zap.String("clip_id", input.ClipID), zap.Error(err))
	c.mu.Lock()
	c.failures = append(c.failures, contract.LocalizedRenderFailure{
		SceneID: input.SceneID, Language: input.Language, ClipID: input.ClipID,
		ErrorCode: "LOCALIZED_RENDER_ENQUEUE_FAILED", Error: err.Error(),
	})
	c.mu.Unlock()
	c.recordFatal(&sceneReadyRenderEnqueueError{cause: fmt.Errorf(
		"scene %s language %s clip %s: %w", input.SceneID, input.Language, input.ClipID, err)})
}

func (c *sceneReadyCoordinator) launchFixedMediaRenderNow(scene contract.Scene) {
	c.runner.launchFixedMediaRenders(c.ctx, c.runID, c.req, c.routing, c.exec, scene, &c.renderWg, nil, fixedMediaRenderSink{
		OnDispatched: c.recordRenderDispatched,
		OnRendered: func(rendered contract.LocalizedRenderResult) error {
			c.mu.Lock()
			c.rendered = append(c.rendered, rendered)
			c.mu.Unlock()
			return c.runner.recordLocalizedRender(c.ctx, c.runID, c.exec, nil, rendered)
		},
		OnFailed: func(failure contract.LocalizedRenderFailure) error {
			c.mu.Lock()
			c.failures = append(c.failures, failure)
			c.mu.Unlock()
			if failure.ErrorCode == "LOCALIZED_RENDER_ENQUEUE_FAILED" {
				c.recordFatal(&sceneReadyRenderEnqueueError{cause: fmt.Errorf(
					"fixed scene %s language %s clip %s: %s", failure.SceneID, failure.Language, failure.ClipID, failure.Error)})
			}
			return nil
		},
	})
}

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
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		return nil, nil, nil, ctx.Err()
	}
	c.observeWait("scene_ready_wait_nlp", 0, len(scenes))
	nlpDone := make(chan struct{})
	go func() { c.nlpWg.Wait(); close(nlpDone) }()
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
	go func() { c.renderWg.Wait(); close(renderDone) }()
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
