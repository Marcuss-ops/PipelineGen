// Package scriptgeneration — runner_overlay_plan_branch.go owns the P1
// overlay-plan overlap of the certified-timing pipeline. The phrase / entity
// timing projections and the sealed OverlayPlan compile on a detached
// snapshot WHILE the master-audio branch (clip-audio prepare, canonical audio
// plan, Rust render) is still running, instead of after them.
//
// Why it is safe:
//   - At audio-phase entry every plan input is already final: the certified
//     word timings arrive per TTS unit on the AudioReference, scene durations
//     are applied per unit by the voiceover workers, and the SceneTextReady
//     annotations were applied at the prepare join.
//   - The branch consumes a typed immutable OverlayPlanningInput, so it
//     shares no writable field with the master compile. Its projections are
//     copied onto the durable result at the join, which keeps the durable
//     result single-writer (the phase goroutine).
//   - The only master-side mutation that changes plan inputs is the
//     fixed-media timing rebuild (rebuildFixedMediaTiming seals the scene
//     duration from the materialized fixed windows). The branch re-runs that
//     exact step on its own detached copy before projecting the canonical
//     scene windows, so its windows are identical to the master's (the same
//     ResolveScenes → compileResolvedSceneTimeline pair, on the same prepared
//     state). Every other prepare mutation (clip audio paths, audio-intent
//     clamps) never reaches a plan fact.
//   - The branch derives its canonical timeline with the same
//     compileResolvedSceneTimeline the master uses (equal segment windows),
//     so every window the planner consumes — including the clip-start
//     light-leak placements — matches the serial path byte for byte. The
//     editing-timeline preflight still runs fail-closed at the join.
//
// computeOverlayPlanProjection is the SSOT the serial compileAudioOverlayPlan
// wrapper and this branch share: one projection, two schedulings.
package scriptgeneration

import (
	"context"
	"fmt"
	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/planlint"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/clips"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialgate"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlayplan"
	overlaystatus "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlaystatus"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
	"strings"
	"sync"
)

// overlayOutputProfileID is the ONE request-to-profile mapping for the overlay
// plan. A final job and an overlays-only run both produce opaque H.264
// video-only artifacts; every other overlay is an alpha-bearing intermediate
// and keeps the empty profile that selects the alpha default. Keeping the
// mapping in one function is what pins the wire `output_profile_id` to the
// same answer the plan's media contract is derived from.
func overlayOutputProfileID(req contract.GenerateRequest) string {
	if req.FinalJob || req.Render.OverlaysOnly {
		return kernelmedia.OverlayVideoOnlyProfileID
	}
	return ""
}

func enableEditorialCompositions(plan *capmodel.OverlayPlan) error {
	if plan == nil {
		return nil
	}
	plan.EditorialCompositionsEnabled = true
	// A progressive summary names a scene member, not an item. Materialize its
	// host item before the plan is sealed so the summary has a render clip and
	// the final-job manifest can account for its artifact. RenderingGen expands
	// the sidecar and skips the host, so the host itself draws nothing.
	if err := capmodel.MaterializeEditorialSummaryItems(plan); err != nil {
		return err
	}
	plan.Fingerprint = ""
	return plan.Validate()
}

func (r *Runner) computeOverlayPlanProjection(ctx context.Context, runID string, req contract.GenerateRequest, jobID string, result *contract.GenerateResult) error {
	planLanguage := req.SourceLanguage
	// Each final-job language child keeps SourceLanguage as the language of
	// the supplied script (the translation source), while its only voiceover
	// and final render use the child target. Overlay timing and entity
	// projection must follow that rendered track or the planner sees no
	// matching word timings and silently produces a map-only plan.
	if req.FinalJob {
		if language := primaryVoiceoverLanguage(req); language != "" {
			planLanguage = language
		}
	}
	// Image treatments are validated here as well as at the payload boundary:
	// this is the single plan choke point, so a bad effect/grid stack fails
	// with an actionable error before any render work is queued.
	if req.OverlayStyle != nil {
		if err := capabilityoverlay.ValidateImageTreatments(req.OverlayStyle.Image); err != nil {
			return fmt.Errorf("overlay style: %w", err)
		}
	}
	result.OverlayImages = append([]scriptpkg.OverlayImageAsset(nil), req.OverlayImages...)
	reportTimingSkip := func(skip timingProjectionSkip) {
		observability.ScriptTimingProjectionSkipTotal.WithLabelValues(skip.SceneID, skip.Surface).Inc()
		if result != nil {
			cause := ""
			if skip.Cause != nil {
				cause = skip.Cause.Error()
			}
			result.TimingProjectionSkips = append(result.TimingProjectionSkips, contract.TimingProjectionSkip{
				SceneID: skip.SceneID, Surface: skip.Surface, Cause: cause,
			})
		}
		r.log.Warn("voiceover timing projection skipped an unanchored surface",
			zap.String("scene_id", skip.SceneID), zap.String("surface", skip.Surface), zap.Error(skip.Cause))
	}
	if err := compileResultPhraseTimings(ctx, r.phraseAligner, result, planLanguage, reportTimingSkip); err != nil {
		cause := fmt.Errorf("phrase timing compilation failed: %w", err)
		return cause
	}
	if err := compileResultEntityTimeline(ctx, r.phraseAligner, result, planLanguage, reportTimingSkip); err != nil {
		cause := fmt.Errorf("entity timeline compilation failed: %w", err)
		return cause
	}
	overlayBackground := req.OverlayBackground
	if overlayBackground == nil {
		overlayBackground = singleClipOverlayBackground(req, result)
	}
	requestedBackground := ""
	if overlayBackground != nil {
		requestedBackground = overlayBackground.AssetID
	}
	overlaystatus.Update(runID, func(status *overlaystatus.Status) {
		status.JobID = jobID
		status.Stage = "background_resolving"
		status.Requested = overlayStatusRequest(req)
	})
	background, bgErr := r.resolveOverlayBackground(ctx, overlayBackground)
	if bgErr != nil {
		cause := fmt.Errorf("resolve overlay background failed: %w", bgErr)
		overlaystatus.Update(runID, func(status *overlaystatus.Status) {
			status.Stage = "background_failed"
			status.Background = overlayStatusBackground(requestedBackground, nil, bgErr)
			status.Error = cause.Error()
		})
		return cause
	}
	overlaystatus.Update(runID, func(status *overlaystatus.Status) {
		status.Stage = "background_resolved"
		status.Background = overlayStatusBackground(requestedBackground, background, nil)
		status.Error = ""
	})
	canvas := r.overlayCanvas
	canvas.ForegroundScalePercent = req.Render.ForegroundScalePercent
	canvas.Background = overlayBackgroundFromPayload(background)
	canvas.RequireEntityImages = finalJobImageRequested(req) && req.MediaPlan.Extraction.EntityImages.Enabled
	canvas.StrictEntityImageRequirement = finalJobImageRequested(req) && req.MediaPlan.Extraction.EntityImages.Required
	canvas.EntityImagesRequireDrive = canvas.RequireEntityImages && req.MediaPlan.Extraction.EntityImages.UploadToDrive
	canvas.RequiredEntityTypes = append([]string(nil), req.MediaPlan.Extraction.EntityImages.EntityTypes...)
	// The final job composites this plan onto the source video and encodes it
	// opaque (H.264/yuv420p, no audio); an overlays-only run renders the same
	// opaque per-item videos without the source layer. Both are certified
	// against the video-only profile, so that is the profile declared HERE,
	// with the other output-shape facts and before the plan is sealed, so the
	// plan's media contract is derived from the same answer and no consumer has
	// to re-derive it. An intermediate overlay keeps the alpha default.
	canvas.OutputProfileID = overlayOutputProfileID(req)
	canvas.Style = req.OverlayStyle
	canvas.ShortPhraseMotion = req.ShortPhraseMotion
	canvas.PhraseMotionFamily = req.PhraseMotionFamily
	canvas.EditorialBulletStyles = req.EditorialBulletStyles
	canvas.DateMotionFamily = req.DateMotionFamily
	canvas.MetricMotionFamily = req.MetricMotionFamily
	canvas.MotionSeed = strings.TrimSpace(req.MotionSeed)
	// Goal E2: the phrases the semantic profile grounded as most relevant take
	// the prominent entrance, the rest keep the calm rotation. The canvas may
	// already carry an explicit override (zero = unset).
	if canvas.HeavyPhrasePriority <= 0 {
		canvas.HeavyPhrasePriority = heavyPhrasePriorityDefault
	}
	// An explicit operator threshold wins over the default: catalog runs pin
	// it unreachable so heavy-boosted phrases stay inside the requested
	// caller-pool rotation instead of leaving it.
	if req.HeavyPhrasePriority > 0 {
		canvas.HeavyPhrasePriority = req.HeavyPhrasePriority
	}
	canvas.ImageMotions = req.ImageMotions
	canvas.ImageWithTextMotions = req.ImageWithTextMotions
	canvas.EntityImageMotions = resolveEntityImageMotionPool(req.EntityImageMotions)
	canvas.EntityCaptionMotions = resolveEntityCaptionMotionPool(req.EntityCaptionMotions)
	canvas.ClipEffects = req.ClipEffects
	canvas.RandomLightLeakOnClipStart = req.RandomLightLeakOnClipStart
	canvas.RandomLightLeakOnOverlayStart = req.RandomLightLeakOnOverlayStart
	canvas.RandomLightLeakOnOverlayEnd = req.RandomLightLeakOnOverlayEnd
	canvas.RandomImageEffects = req.RandomImageEffects
	canvas.MapType = req.MapType
	canvas.MapCameraAnimation = req.MapCameraAnimation
	canvas.MapLabelAnimation = req.MapLabelAnimation
	canvas.MapAnimation = req.MapAnimation
	canvas.MapLevel = req.MapLevel
	canvas.MapPresentation = req.MapPresentation
	canvas.EditorialDensity = strings.TrimSpace(req.EditorialDensity)
	canvas.MaxPhraseOverlays = req.MaxPhraseOverlays
	canvas.MaxPhrasesPerScene = req.MaxPhrasesPerScene
	canvas.MaxShortPhrasesPerScene = req.MaxShortPhrasesPerScene
	canvas.MaxLongPhrasesPerScene = req.MaxLongPhrasesPerScene
	canvas.PhraseMotionFamilyPolicy = req.PhraseMotionFamilyPolicy
	canvas.MaxOverlaysPerScene = req.MaxOverlaysPerScene
	canvas.MaxMapOverlays = req.MaxMapOverlays
	canvas.MapsOnly = req.MapsOnly
	canvas.MaxImageOverlays = req.MaxImageOverlays
	canvas.EditorialGatePolicy = req.EditorialGatePolicy
	canvas.EditorialAcceptanceProfile = req.EditorialAcceptanceProfile
	canvas.MinVisualMomentsPerScene = req.MinVisualMomentsPerScene
	canvas.AnimationCounts = cloneAnimationCounts(req.AnimationCounts)
	canvas.AnimationContractVersion = req.AnimationContractVersion
	canvas.AnimationDirectives = append([]scriptpkg.AnimationDirective(nil), req.AnimationDirectives...)
	canvas.OverlayGroupLimits = cloneOverlayGroupLimits(req.OverlayGroupLimits)
	canvas.OverlayCategories = scriptpkg.CloneOverlayCategories(req.OverlayCategories)
	canvas.OverlayCategorySegments = scriptpkg.CloneScriptSegments(req.ScriptParams.Segments)
	canvas.EntityStyleID = req.EntityStyleID
	canvas.EntityBadgeColor = req.EntityBadgeColor
	canvas.DisableNumberOverlays = req.DisableNumberOverlays
	canvas.DisableRecapOverlays = req.DisableRecapOverlays
	canvas.DisableChartOverlays = req.DisableChartOverlays
	canvas.DisableEditorialOverlays = req.DisableEditorialOverlays
	canvas.EnableCharts = req.EnableCharts
	if canvas.Style == nil && background != nil {
		canvas.Style = background.Style
	}
	driveFolderID := strings.TrimSpace(req.Render.DriveFolderID)
	plates := r.mapPlates
	if !r.shouldGeocodeScriptLocations(req) {
		plates = nil
	}
	// Context stills are rendered from already-bound assets (including local,
	// offline-verified manifest pins); image-provider policy controls discovery,
	// not whether those available bytes may appear in the overlay plan.
	// Context stills and identity portraits are separate overlay lanes. The
	// shared run image budget and content-hash dedupe prevent duplicate bytes.
	genericSceneImagesEnabled := req.MaxImageOverlays > 0
	r.log.Info("runner: overlay canvas motion inputs",
		zap.String("run_id", runID),
		zap.String("phrase_motion_family", canvas.PhraseMotionFamily),
		zap.String("short_phrase_motion", canvas.ShortPhraseMotion),
		zap.Float64("heavy_phrase_priority", canvas.HeavyPhrasePriority),
		zap.Any("animation_counts", canvas.AnimationCounts),
	)
	overlaystatus.Update(runID, func(status *overlaystatus.Status) { status.Stage = "planning" })
	if err := compileResultOverlayPlan(ctx, result, planLanguage, runID, req.Project, driveFolderID, canvas, plates, r.overlayPlanCompiler, overlayPlanImageOptions{PerSceneEntityCards: req.MediaPlan.Extraction.EntityImages.PerScene(), DisableSceneImages: !genericSceneImagesEnabled}); err != nil {
		cause := fmt.Errorf("overlay plan compilation failed: %w", err)
		return cause
	}
	// Layout lint on the compiled plan (ticket 12): a card that is too short,
	// overflows its window or repeats one position in every scene is a planning
	// defect, and it must be caught before materialization, not by watching a
	// 30-minute render. Errors block the run; warnings are reported and kept.
	if result.OverlayPlan != nil {
		// Report at compile time; enforce at the final-job gate. A blocking
		// error here would abort the overlay branch after the audio branch is
		// already waiting on the join barrier, which turns a layout defect into
		// a hung run instead of a clear failure.
		lintPolicy := planlint.LintPolicy{Required: req.MaxImageOverlays > 0, WarnOnly: true}.WithDefaults()
		issues := planlint.LintOverlayPlan(result.OverlayPlan, lintPolicy)
		if blocking := planlint.LintErrors(issues); len(blocking) > 0 {
			details := make([]string, 0, len(blocking))
			for i, issue := range blocking {
				if i == 5 {
					details = append(details, fmt.Sprintf("and %d more", len(blocking)-5))
					break
				}
				details = append(details, fmt.Sprintf("%s item=%s scene=%s: %s", issue.Code, issue.ItemID, issue.SceneID, issue.Detail))
			}
			return fmt.Errorf("overlay plan lint: %s", strings.Join(details, "; "))
		}
		if len(issues) > 0 && r.log != nil {
			r.log.Warn("overlay plan lint warnings",
				zap.String("run_id", runID),
				zap.Any("codes", planlint.LintCodes(issues)),
				zap.Int("issues", len(issues)))
		}
	}
	if req.EnableEditorialCompositions {
		if result.OverlayPlan != nil {
			if err := enableEditorialCompositions(result.OverlayPlan); err != nil {
				return fmt.Errorf("enable editorial compositions on overlay plan: %w", err)
			}
		}
		for _, localized := range result.LocalizedOverlayPlans {
			if localized != nil {
				if err := enableEditorialCompositions(localized); err != nil {
					return fmt.Errorf("enable editorial compositions on localized overlay plan: %w", err)
				}
			}
		}
	}
	// Places the scene names but the map window cannot cover are declared on
	// the item, so the Map Decision Report explains the gap between the
	// detected places and the pins instead of silently showing fewer places.
	overlayplan.AnnotateMapPlaceExclusions(result)
	// Per-pin styles are applied before the random draw: a pin that declares
	// its own effect stack has authored that photo's look, and the draw must
	// leave it alone.
	var runImageStyle *scriptpkg.OverlayImageStyleSpec
	if canvas.Style != nil {
		runImageStyle = canvas.Style.Image
	}
	if err := applyImageAssetStylesForResult(result, req.OverlayImages, runImageStyle); err != nil {
		return fmt.Errorf("apply image-overlay style: %w", err)
	}
	// Random image decorations are a visual policy, and an item carrying an
	// explicit effects stack (including overlay_style.image.effects) is left
	// untouched: authored intent always wins over the draw.
	if req.RandomImageEffects {
		attachRandomImageEffectsToPlan(result.OverlayPlan)
		for _, plan := range result.LocalizedOverlayPlans {
			attachRandomImageEffectsToPlan(plan)
		}
	}
	// Image-bound SFX are master-audio events: project the sealed plan's
	// windows into absolute cues here so an invalid explicit cue fails at plan
	// compile, not at the audio render. The cues are appended to the
	// CompiledAudioPlan after the overlay projection (overlay_sfx_projection.go).
	// Nothing is written into item.sound_effect: RenderingGen stays video-only
	// and chains stay fused.
	// Early validation only: the master-audio projection is applied later with
	// the run's selection pool (runner_phase_audio_sfx.go).
	sfxCues, err := overlaySFXIntentsForPlan(req, result.OverlayPlan, nil)
	if err != nil {
		return fmt.Errorf("overlay SFX projection: %w", err)
	}
	if result.OverlayPlan != nil {
		fields := []zap.Field{
			zap.String("run_id", runID),
			zap.Int("scenes", len(result.Scenes)),
			zap.Int("timed_scenes", result.OverlayPlan.TimedScenes),
			zap.Int("items", len(result.OverlayPlan.Items)),
			zap.Int("gpu_render_items", len(result.OverlayPlan.Items)),
			zap.Int("effective_visual_moments", effectiveVisualMoments(result.OverlayPlan.Items)),
			zap.Int("recap_placements", result.OverlayPlan.RecapPlacements),
			zap.Int("recap_cards", result.OverlayPlan.RecapCards),
			zap.Int("chart_placements", result.OverlayPlan.ChartPlacements),
			zap.Int("chart_cards", result.OverlayPlan.ChartCards),
			zap.Int("sfx_cues", len(sfxCues)),
		}
		if intake := result.OverlayPlanIntake; intake != nil {
			fields = append(fields,
				zap.Int("candidate_items", intake.Candidates),
				zap.Int("planned_items", intake.Planned),
				zap.Any("planned_by_kind", intake.PlannedByKind),
				zap.Any("dropped_by_reason", intake.DroppedByReason),
			)
		}
		r.log.Info("runner: overlay plan compiled", fields...)
	}
	r.logPhraseMotionSelections(runID, result.OverlayPlan)
	r.logPhraseAnchoringDiagnostics(ctx, runID, result, req.SourceLanguage)
	setOverlayDriveJobID(result, jobID)
	if err := validatePlannedEditingSpans(result); err != nil {
		return fmt.Errorf("editing timeline preflight failed: %w", err)
	}
	if _, err := BuildEditingTimeline(result); err != nil {
		return fmt.Errorf("editing timeline preflight failed: %w", err)
	}
	return nil
}

// overlayPlanBranch carries the P1 detached plan computation. The branch is
// launched once and joined by whichever consumer reaches the plan boundary
// first (the OnPlanReady hand-off or the serial prevalidation tail); the join
// is idempotent, so both call sites can request it without double work or a
// double apply.
type overlayPlanBranch struct {
	input *contract.GenerateResult
	// clipAudio is the single producer/consumer join for physical clip audio.
	// The phase goroutine produces the facts once; this branch applies the same
	// facts to its detached document instead of resolving them again.
	clipAudio *clips.ClipAudioLatch
	done      chan overlayPlanBranchOutcome
	once      sync.Once
	stored    overlayPlanBranchOutcome
}

// overlayPlanBranchOutcome is the branch's single outcome: the detached
// projection (already carrying every overlay-facing field) and its error.
type overlayPlanBranchOutcome struct {
	input *contract.GenerateResult
	err   error
}

// startOverlayPlanBranch launches the P1 plan branch on a typed immutable
// input copied from the durable result. The copy is taken on the phase
// goroutine before the master clip-audio prepare starts mutating scenes.
func (r *Runner) startOverlayPlanBranch(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, result *contract.GenerateResult, mode capabilityaudio.AudioMode) *overlayPlanBranch {
	branch := &overlayPlanBranch{done: make(chan overlayPlanBranchOutcome, 1), clipAudio: clips.NewClipAudioLatch()}
	if result == nil {
		branch.done <- overlayPlanBranchOutcome{err: fmt.Errorf("overlay plan branch: no result")}
		return branch
	}
	input := newOverlayPlanningInput(runID, exec.JobID, req.Project, result)
	branch.input = input.document()
	concurrent.SafeGo("internal/capabilities/scripts/runner_overlay_plan_branch.go:400", func() {
		document, err := r.computeOverlayPlanBranchProjection(ctx, req, mode, input, branch.clipAudio)
		if document != nil {
			branch.input = document
		}
		branch.done <- overlayPlanBranchOutcome{input: branch.input, err: err}
	})
	return branch
}

// computeOverlayPlanBranchProjection projects the certified scene windows on
// the typed immutable input and then runs the SSOT plan projection on the
// branch-private document built from it.
func (r *Runner) computeOverlayPlanBranchProjection(ctx context.Context, req contract.GenerateRequest, mode capabilityaudio.AudioMode, planning OverlayPlanningInput, clipAudio *clips.ClipAudioLatch) (*contract.GenerateResult, error) {
	runID, jobID := planning.RunID, planning.JobID
	input := planning.document()
	// Fixed-media timing is the one plan input the master-side prepare can
	// still rebuild: consume the SAME facts the master resolved instead of
	// materializing and probing every clip a second time.
	fixedMedia := hasFixedMediaScene(input.Scenes)
	if fixedMedia {
		if err := clipAudio.ApplyTo(input); err != nil {
			return nil, fmt.Errorf("plan branch fixed-media timing: %w", err)
		}
	}
	// Resolve only after the fixed-media snapshot is applied: a full-clip
	// sentinel has no editorial window until the physical clip probe seals it.
	if len(input.ResolvedScenes) == 0 || fixedMedia {
		resolved, err := ResolveScenes(input.Scenes, primaryVoiceoverLanguage(req), mode, false)
		if err != nil {
			return nil, fmt.Errorf("resolve scenes for the plan branch failed: %w", err)
		}
		input.ResolvedScenes = resolved
	}
	// Equal windows by construction: the same resolved projection and the
	// same pure compile the master's canonical timeline comes from.
	timeline, err := compileResolvedSceneTimeline(input.ResolvedScenes)
	if err != nil {
		return nil, fmt.Errorf("compile canonical timeline for the plan branch: %w", err)
	}
	input.CanonicalTimeline = &timeline
	if err := r.computeOverlayPlanProjection(ctx, runID, req, jobID, input); err != nil {
		return nil, err
	}
	return input, nil
}

// outcome delivers the branch's single outcome (projection input + error),
// waiting for the compute goroutine. It is safe from every goroutine, idempotent
// across consumers and the primitive both joins build on: joinOverlayPlanProjection
// (durable-result writer) and the P2 render barrier (detached reader).
func (branch *overlayPlanBranch) outcome() overlayPlanBranchOutcome {
	branch.once.Do(func() {
		branch.stored = <-branch.done
	})
	return branch.stored
}

// joinOverlayPlanProjection joins the branch, fails the run closed through the
// owning audio-compile step on error, and applies the detached projection to
// the durable result on this (single-writer) goroutine.
func (r *Runner) joinOverlayPlanProjection(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, step ExecutionStep, result *contract.GenerateResult, branch *overlayPlanBranch) bool {
	outcome := branch.outcome()
	if outcome.err != nil {
		return r.failAudioCompileStep(ctx, runID, exec, step, outcome.err)
	}
	applyOverlayPlanProjection(result, outcome.input)
	return true
}

// applyOverlayPlanProjection copies the overlay-facing fields the SSOT plan
// projection certified on the detached snapshot onto the durable result.
// Every field is what computeOverlayPlanProjection writes on its receiver;
// the copies keep the durable result the only authoritative record while the
// master compile kept mutating its own projection.
func applyOverlayPlanProjection(result *contract.GenerateResult, branchInput *contract.GenerateResult) {
	if result == nil || branchInput == nil {
		return
	}
	result.PhraseTimings = branchInput.PhraseTimings
	result.SceneSpeechTimings = branchInput.SceneSpeechTimings
	result.EntityTimeline = branchInput.EntityTimeline
	result.OverlayPlan = branchInput.OverlayPlan
	result.OverlayPlanIntake = branchInput.OverlayPlanIntake
	result.PhraseOverlayBudget = branchInput.PhraseOverlayBudget
	result.TimingProjectionSkips = branchInput.TimingProjectionSkips
	result.LocalizedOverlayPlans = branchInput.LocalizedOverlayPlans
	result.SemanticRenderBundle = branchInput.SemanticRenderBundle
	result.OverlayAudit = branchInput.OverlayAudit
	result.ResolvedOverlayIntents = branchInput.ResolvedOverlayIntents
}

// hasFixedMediaScene reports whether any scene is fixed media: the only case
// where the master-side clip-audio prepare can change plan facts (the
// fixed-media timing rebuild seals the scene duration).
func hasFixedMediaScene(scenes []contract.Scene) bool {
	for i := range scenes {
		if scenes[i].ExecutionMode.IsFixedMedia() {
			return true
		}
	}
	return false
}

// OverlayPlanningInput is the immutable input of the detached overlay-plan
// branch (DEMOL-07). It replaces the former full-result JSON clone with the
// exact plan facts the projection reads: the branch owns this value, works on
// its own GenerateResult document built from it, and never touches the
// durable result.
//
// The fields are copied on the phase goroutine at audio-phase entry, before
// the master clip-audio prepare starts mutating clip/audio-intent state. Every
// slice/map that the projection can write through is freshly allocated here;
// read-only pointer documents (plans, bundles, annotations) are shared because
// nothing mutates them during the audio phase.
type OverlayPlanningInput struct {
	RunID                    string
	JobID                    string
	Project                  string
	Scenes                   []contract.Scene
	ResolvedScenes           []contract.ResolvedScene
	Audio                    contract.AudioOutput
	Title                    string
	SourceLanguage           contract.Language
	Output                   contract.GenerateOutput
	Summary                  string
	BulletPoints             []string
	HeavySentences           []scriptpkg.ImportantSentence
	ChapterManifest          *scriptpkg.ChapterManifest
	SceneHighlights          []scriptpkg.SceneHighlight
	Editorial                *scriptpkg.EditorialManifest
	EditorialQualityGate     *editorialgate.Report
	SemanticBindingIssues    []contract.SemanticBindingIssue
	EntityImageDecisionOwner contract.EntityImageDecisionOwner
	Segments                 []scriptpkg.VidRushSegmentResult
	OverlayImages            []scriptpkg.OverlayImageAsset
	Artifacts                *contract.GenerateArtifacts
	Entities                 *scriptpkg.EntityResult
	SemanticConsolidation    *contract.SemanticVisualConsolidation
	SemanticProductionPlan   *contract.SemanticProductionPlan
	SemanticRenderBundle     *capabilityoverlay.SemanticRenderBundleV1
	OverlayPlan              *capmodel.OverlayPlan
	LocalizedOverlayPlans    map[contract.Language]*capmodel.OverlayPlan
	OverlayPlanIntake        *capmodel.OverlayPlanIntake
	PhraseOverlayBudget      *capabilityoverlay.PhraseOverlayBudget
	TimingProjectionSkips    []contract.TimingProjectionSkip
	OverlayAudit             *contract.OverlayAudit
	OverlayIntents           []capmodel.OverlayIntent
	ResolvedOverlayIntents   []capmodel.OverlayIntent
}

// newOverlayPlanningInput copies the plan facts out of the durable result.
// Callers must invoke it on the single-writer phase goroutine.
func newOverlayPlanningInput(runID, jobID, project string, result *contract.GenerateResult) OverlayPlanningInput {
	in := OverlayPlanningInput{RunID: runID, JobID: jobID, Project: project}
	if result == nil {
		return in
	}
	in.Scenes = cloneScenesForPlanning(result.Scenes)
	in.ResolvedScenes = append([]contract.ResolvedScene(nil), result.ResolvedScenes...)
	in.Audio = cloneAudioOutputForPlanning(result.AudioOutput)
	in.Title = result.Title
	in.SourceLanguage = result.SourceLanguage
	in.Output = result.Output
	in.Summary = result.Summary
	in.BulletPoints = append([]string(nil), result.BulletPoints...)
	in.HeavySentences = append([]scriptpkg.ImportantSentence(nil), result.HeavySentences...)
	in.ChapterManifest = result.ChapterManifest
	in.SceneHighlights = append([]scriptpkg.SceneHighlight(nil), result.SceneHighlights...)
	in.Editorial = result.Editorial
	in.EditorialQualityGate = result.EditorialQualityGate
	in.SemanticBindingIssues = append([]contract.SemanticBindingIssue(nil), result.SemanticBindingIssues...)
	in.EntityImageDecisionOwner = result.EntityImageDecisionOwner
	in.Segments = append([]scriptpkg.VidRushSegmentResult(nil), result.Segments...)
	in.OverlayImages = append([]scriptpkg.OverlayImageAsset(nil), result.OverlayImages...)
	in.Artifacts = result.Artifacts
	in.Entities = result.Entities
	in.SemanticConsolidation = result.SemanticConsolidation
	in.SemanticProductionPlan = result.SemanticProductionPlan
	// The freeze pass writes these documents (bundle hash, plan job ids).
	// Value-copying them keeps those writes in the branch instead of reaching
	// the durable result through a shared pointer — the immutability the
	// branch depends on is now guaranteed for every field it actually writes.
	in.SemanticRenderBundle = overlayplan.ClonePlanningBundle(result.SemanticRenderBundle)
	in.OverlayPlan = overlayplan.ClonePlanningPlan(result.OverlayPlan)
	in.OverlayPlanIntake = overlayplan.ClonePlanningIntake(result.OverlayPlanIntake)
	in.PhraseOverlayBudget = overlayplan.ClonePlanningBudget(result.PhraseOverlayBudget)
	in.TimingProjectionSkips = append([]contract.TimingProjectionSkip(nil), result.TimingProjectionSkips...)
	in.OverlayAudit = result.OverlayAudit
	in.OverlayIntents = append([]capmodel.OverlayIntent(nil), result.OverlayIntents...)
	in.ResolvedOverlayIntents = append([]capmodel.OverlayIntent(nil), result.ResolvedOverlayIntents...)
	if result.LocalizedOverlayPlans != nil {
		in.LocalizedOverlayPlans = make(map[contract.Language]*capmodel.OverlayPlan, len(result.LocalizedOverlayPlans))
		for language, plan := range result.LocalizedOverlayPlans {
			in.LocalizedOverlayPlans[language] = plan
		}
	}
	return in
}

// document returns the branch-private working result. The scratch document is
// never the durable result: the join copies the projection back on the
// single-writer goroutine (applyOverlayPlanProjection).
func (in OverlayPlanningInput) document() *contract.GenerateResult {
	return &contract.GenerateResult{
		Scenes:                   in.Scenes,
		ResolvedScenes:           in.ResolvedScenes,
		AudioOutput:              in.Audio,
		Title:                    in.Title,
		SourceLanguage:           in.SourceLanguage,
		Output:                   in.Output,
		Summary:                  in.Summary,
		BulletPoints:             in.BulletPoints,
		HeavySentences:           in.HeavySentences,
		ChapterManifest:          in.ChapterManifest,
		SceneHighlights:          in.SceneHighlights,
		Editorial:                in.Editorial,
		EditorialQualityGate:     in.EditorialQualityGate,
		SemanticBindingIssues:    in.SemanticBindingIssues,
		EntityImageDecisionOwner: in.EntityImageDecisionOwner,
		Segments:                 in.Segments,
		OverlayImages:            in.OverlayImages,
		Artifacts:                in.Artifacts,
		Entities:                 in.Entities,
		SemanticConsolidation:    in.SemanticConsolidation,
		SemanticProductionPlan:   in.SemanticProductionPlan,
		SemanticRenderBundle:     in.SemanticRenderBundle,
		OverlayPlan:              in.OverlayPlan,
		LocalizedOverlayPlans:    in.LocalizedOverlayPlans,
		OverlayPlanIntake:        in.OverlayPlanIntake,
		PhraseOverlayBudget:      in.PhraseOverlayBudget,
		TimingProjectionSkips:    in.TimingProjectionSkips,
		OverlayAudit:             in.OverlayAudit,
		OverlayIntents:           in.OverlayIntents,
		ResolvedOverlayIntents:   in.ResolvedOverlayIntents,
	}
}

func cloneAudioOutputForPlanning(in contract.AudioOutput) contract.AudioOutput {
	out := in
	out.PhraseTimings = append([]capabilityaudio.PhraseTiming(nil), in.PhraseTimings...)
	out.SceneSpeechTimings = append([]capabilityaudio.SceneSpeechTiming(nil), in.SceneSpeechTimings...)
	return out
}

// cloneScenesForPlanning detaches exactly the scene state the audio phase can
// mutate: the scene slice itself, its clip references (clip-audio preparation
// writes audio paths and source windows) and its audio-intent slice (fixed
// media rewrites offsets and clamps durations). Annotations, entities and
// booking maps are read-only for the duration of the plan projection.
func cloneScenesForPlanning(in []contract.Scene) []contract.Scene {
	if len(in) == 0 {
		return nil
	}
	out := make([]contract.Scene, len(in))
	for i := range in {
		out[i] = in[i]
		out[i].AudioIntents = append([]capabilityaudio.AudioIntent(nil), in[i].AudioIntents...)
		out[i].Clip = cloneClipReferenceForPlanning(in[i].Clip)
		if in[i].Clips != nil {
			out[i].Clips = make([]*contract.ClipReference, len(in[i].Clips))
			for j := range in[i].Clips {
				out[i].Clips[j] = cloneClipReferenceForPlanning(in[i].Clips[j])
			}
		}
		if in[i].Text != nil {
			out[i].Text = make(map[contract.Language]string, len(in[i].Text))
			for language, text := range in[i].Text {
				out[i].Text[language] = text
			}
		}
	}
	return out
}

func cloneClipReferenceForPlanning(in *contract.ClipReference) *contract.ClipReference {
	if in == nil {
		return nil
	}
	out := *in
	out.Tags = append([]string(nil), in.Tags...)
	out.Speakers = append([]string(nil), in.Speakers...)
	out.MentionedPeople = append([]string(nil), in.MentionedPeople...)
	return &out
}
