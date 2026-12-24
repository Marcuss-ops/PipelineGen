package script

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"

	"go.uber.org/zap"
)

func (g *SceneTextGenerator) resolveSceneWorkers(req scriptgen.GenerateRequest, segmentCount int) int {
	workers := g.segmentConcurrency
	if workers <= 0 {
		workers = 1
	}
	// An explicit request concurrency is also the ceiling for the outer
	// segment fan-out. Without this cap, each streaming scene starts its own
	// Engine call before the Engine's internal concurrency gate can apply the
	// requested limit, causing avoidable model contention on long scripts.
	if requested := req.ScriptParams.Concurrency; requested > 0 && workers > requested {
		workers = requested
	}
	if g.Engine != nil && g.Engine.GenerationConcurrency() > 0 && workers > g.Engine.GenerationConcurrency() {
		workers = g.Engine.GenerationConcurrency()
	}
	if workers > segmentCount {
		workers = segmentCount
	}
	return workers
}

// checkGenerationHealth reports an unavailable model before scheduling calls.
func (g *SceneTextGenerator) checkGenerationHealth(ctx context.Context) error {
	healthCtx, healthCancel := context.WithTimeout(ctx, 3*time.Second)
	healthErr := g.Engine.CheckGenerationHealth(healthCtx)
	healthCancel()
	if healthErr != nil {
		return fmt.Errorf("scenetext: model unavailable before generation: %w", healthErr)
	}
	return nil
}

// emitBatchScenes runs the batch path for requests without explicit segments
// and emits every generated scene.
func (g *SceneTextGenerator) emitBatchScenes(ctx context.Context, req scriptgen.GenerateRequest, emit func(scriptgen.Scene) error) (scriptpkg.SourceTrace, error) {
	scenes, trace, batchErr := g.GenerateSceneTextWithTrace(ctx, req)
	if batchErr != nil {
		return scriptpkg.SourceTrace{}, batchErr
	}
	for _, scene := range scenes {
		if err := emit(scene); err != nil {
			return scriptpkg.SourceTrace{}, err
		}
	}
	return trace, nil
}

// runEngineGeneration probes the model and runs the whole-plan generation.
func (g *SceneTextGenerator) runEngineGeneration(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan) (*gencore.EngineResult, error) {
	healthCtx, healthCancel := context.WithTimeout(ctx, 3*time.Second)
	healthErr := g.Engine.CheckGenerationHealth(healthCtx)
	healthCancel()
	if healthErr != nil {
		return nil, fmt.Errorf("scenetext: model unavailable before generation: %w", healthErr)
	}
	generationBudget := sceneGenerationDeadline(plan.Model)
	generationCtx, cancelGeneration := context.WithTimeout(ctx, generationBudget)
	defer cancelGeneration()
	engineResult, err := g.Engine.Generate(generationCtx, plan)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("scenetext: generation stalled for %s (model %q, no reply within the budget; model request or admission queue): %w", generationBudget, plan.Model, err)
		}
		return nil, fmt.Errorf("scenetext: engine generate failed: %w", err)
	}
	return engineResult, nil
}

// persistGeneratedScript saves fresh output to the canonical memory gate so an
// identical replay is served from cache. Exact hits are never re-persisted.
func (g *SceneTextGenerator) persistGeneratedScript(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, engineResult *gencore.EngineResult) {
	if g.Memory == nil || !plan.UseMemory || engineResult.CacheStatus != "generated" || engineResult.Output.Text == "" {
		return
	}
	if _, saveErr := g.Memory.SaveAfterGeneration(ctx, processor.SaveGenerationInput{
		ChannelID: "default",
		Mode:      plan.Mode,
		Language:  plan.Language,
		Title:     plan.Title,
		Prompt:    plan.RenderedPrompt,
		Model:     engineResult.Model,
		WordCount: engineResult.WordCount,
		CacheKey:  plan.CacheKey,
	}, engineResult.Output.Text); saveErr != nil && g.Log != nil {
		g.Log.Warn("scenetext: failed to save script cache",
			zap.String("title", plan.Title),
			zap.Error(saveErr))
	}
}

// resolveGeneratedScenes converts structured output, falling back to the
// canonical prose planner for the plain-text clip contract.
func (g *SceneTextGenerator) resolveGeneratedScenes(ctx context.Context, req scriptgen.GenerateRequest, plan *scriptpkg.ResolvedGenerationPlan, engineResult *gencore.EngineResult) ([]scriptgen.Scene, error) {
	scenes, err := g.convertScenes(ctx, engineResult, req.SourceLanguage, req.Audio, false)
	if err != nil {
		return nil, fmt.Errorf("scenetext: enrich generated scenes: %w", err)
	}
	if len(scenes) == 0 {
		// Fresh clip generation uses a plain-text model contract. The
		// canonical scene planner/postprocessor is responsible for
		// partitioning that prose and binding the resolved clips; failing
		// here would discard the valid model output before that boundary.
		prose := strings.TrimSpace(engineResult.Output.Text)
		if req.Source.Type == scriptgen.SourceClips && len(strings.Fields(prose)) < 35*req.Source.NumClips {
			if grounded := explicitClipBriefProse(plan.SourceText, req.Source.NumClips); grounded != "" {
				prose = grounded
				if g.Log != nil {
					g.Log.Warn("scenetext: model prose below clip contract; using explicit grounded clip briefs")
				}
			}
		}
		if prose == "" {
			return nil, fmt.Errorf("scenetext: engine returned zero scenes and empty prose")
		}
		scenes, err = g.convertClipProseScenes(ctx, plan, prose, req)
		if err != nil {
			return nil, fmt.Errorf("scenetext: resolve prose scenes: %w", err)
		}
		if len(scenes) == 0 {
			return nil, fmt.Errorf("scenetext: prose scene planner returned zero scenes")
		}
		if g.Log != nil {
			g.Log.Info("scenetext: passing prose to canonical scene planner",
				zap.Int("prose_words", len(strings.Fields(prose))))
		}
	}
	return scenes, nil
}

// applyPlanSegmentBindings attaches plan-owned clips and the caller's stock
// marking when the engine returned one scene per planned segment.
func (g *SceneTextGenerator) applyPlanSegmentBindings(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, scenes []scriptgen.Scene) error {
	if len(scenes) == 0 || len(plan.Segments) != len(scenes) {
		return nil
	}
	for i := range scenes {
		scenes[i].Index = i
		if segmentID := strings.TrimSpace(plan.Segments[i].ID); segmentID != "" {
			scenes[i].ID = segmentID
		}
		if len(scenes[i].Clips) == 0 && scenes[i].Clip == nil && len(plan.Segments[i].ClipIDs) > 0 {
			for _, clipID := range plan.Segments[i].ClipIDs {
				clip, err := g.resolveEvidenceClip(ctx, plan, clipID, true)
				if err != nil {
					return err
				}
				ensureClipPlanningDuration(clip, scenes[i].DurationMS)
				scenes[i].Clips = append(scenes[i].Clips, clip)
				if scenes[i].Clip == nil {
					scenes[i].Clip = clip
				}
			}
		}
		// Apply the caller's per-clip stock marking to every clip of this
		// segment's scene, whether it was attached here or resolved from
		// the model's own bindings.
		markSegmentStockClips(scenes[i].Clips, plan.Segments[i])
	}
	return nil
}

// GenerateSceneTextStream is the no-trace compatibility surface.
func (g *SceneTextGenerator) GenerateSceneTextStream(ctx context.Context, req scriptgen.GenerateRequest, emit func(scriptgen.Scene) error) error {
	_, err := g.GenerateSceneTextStreamWithTrace(ctx, req, emit)
	return err
}

// GenerateSceneTextWithTrace preserves source provenance produced while the
// plan is resolved. This is consumed by the durable runner and avoids losing
// web-research evidence at the capability boundary.
func (g *SceneTextGenerator) GenerateSceneTextWithTrace(
	ctx context.Context,
	req scriptgen.GenerateRequest,
) ([]scriptgen.Scene, scriptpkg.SourceTrace, error) {
	plan, err := g.buildPlan(ctx, req)
	if err != nil {
		return nil, scriptpkg.SourceTrace{}, err
	}

	if g.Log != nil {
		g.Log.Info("scenetext: generating scene text",
			zap.String("title", plan.Title),
			zap.String("source_type", string(req.Source.Type)),
			zap.String("language", string(req.SourceLanguage)),
		)
	}

	engineResult, err := g.runEngineGeneration(ctx, plan)
	if err != nil {
		return nil, scriptpkg.SourceTrace{}, err
	}

	g.persistGeneratedScript(ctx, plan, engineResult)

	scenes, err := g.resolveGeneratedScenes(ctx, req, plan, engineResult)
	if err != nil {
		return nil, scriptpkg.SourceTrace{}, err
	}

	if err := g.applyPlanSegmentBindings(ctx, plan, scenes); err != nil {
		return nil, scriptpkg.SourceTrace{}, err
	}

	if g.Log != nil {
		g.Log.Info("scenetext: scene text generated",
			zap.Int("scene_count", len(scenes)),
			zap.Int("word_count", engineResult.WordCount),
		)
	}

	return scenes, researchTrace(plan), nil
}
