package script

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"

	"go.uber.org/zap"
)

// SceneTextGenerator wraps the canonical script-generation Engine and
// converts its structured output into the runner's []Scene contract.
type ClipAssetResolver interface {
	ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error)
}

// ensureClipPlanningDuration keeps planning metadata useful without claiming
// that a Drive-only asset is renderable. Binary identity and materialized
// duration are certified later at the render boundary.
func ensureClipPlanningDuration(clip *scriptgen.ClipReference, fallbackMS int64) {
	if clip == nil {
		return
	}
	if clip.SourceOutMS > clip.SourceInMS {
		if clip.Duration <= 0 {
			clip.Duration = float64(clip.SourceOutMS-clip.SourceInMS) / 1000.0
		}
		if clip.DurationUS <= 0 {
			clip.DurationUS = (clip.SourceOutMS - clip.SourceInMS) * 1000
		}
		if clip.FrameCount <= 0 {
			clip.FrameCount = int64(math.Round(clip.Duration * 30))
		}
		return
	}
	if clip.Duration <= 0 {
		if fallbackMS <= 0 {
			fallbackMS = 1000
		}
		clip.Duration = float64(fallbackMS) / 1000
	}
	clip.SourceInMS = 0
	clip.SourceOutMS = int64(math.Round(clip.Duration * 1000))
	clip.DurationUS = (clip.SourceOutMS - clip.SourceInMS) * 1000
	clip.FrameCount = int64(math.Round(clip.Duration * 30))
}

// scopeSegmentPlan isolates one segment's generation plan. A narration-only
// segment in a clip-source run must not inherit clip-native identity: its
// accepted clip list is empty by design, and the engine would reject the plan
// before generation. Convert it to a text plan using the segment brief, then
// keep clip-native evidence only for segments that actually own clips.
func scopeSegmentPlan(plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, index int) scriptpkg.ResolvedGenerationPlan {
	if plan == nil {
		return scriptpkg.ResolvedGenerationPlan{}
	}
	out := *plan
	if len(segment.ClipIDs) == 0 {
		out.ClipEvidence = nil
		out.SourceKind = string(scriptpkg.SourceText)
		out.Mode = scriptpkg.ModeForSource(scriptpkg.SourceText)
		if text := strings.TrimSpace(segment.SourceText); text != "" {
			out.SourceText = text
			out.SourceFingerprint = scriptpkg.BuildFingerprint(scriptpkg.FingerprintInputFromSource(scriptpkg.SourceSpec{Type: scriptpkg.SourceText, SourceText: text}, nil))
		}
		return out
	}
	if plan.ClipEvidence == nil {
		return out
	}
	scoped := scriptpkg.NewClipEvidence(*plan.ClipEvidence)
	var owned scriptpkg.SegmentClipEvidence
	found := false
	if id := strings.TrimSpace(segment.ID); id != "" {
		for _, candidate := range plan.ClipEvidence.SegmentEvidence {
			if strings.TrimSpace(candidate.SegmentID) == id && len(candidate.ClipIDs) > 0 {
				owned = candidate
				found = true
				break
			}
		}
	}
	if !found && index >= 0 && index < len(plan.ClipEvidence.SegmentEvidence) && len(plan.ClipEvidence.SegmentEvidence[index].ClipIDs) > 0 {
		owned = plan.ClipEvidence.SegmentEvidence[index]
		found = true
	}
	if !found {
		details := make(map[string]scriptpkg.ClipDetail, len(segment.ClipIDs))
		for _, clipID := range segment.ClipIDs {
			if detail, ok := plan.ClipEvidence.ClipDetails[clipID]; ok {
				details[clipID] = detail
			}
		}
		owned = scriptpkg.SegmentClipEvidence{
			SegmentID: segment.ID, Kind: segment.Kind, Topic: segment.Topic,
			SourceText: segment.SourceText, ClipIDs: append([]string(nil), segment.ClipIDs...), Clips: details,
		}
	}
	scoped.SegmentEvidence = []scriptpkg.SegmentClipEvidence{owned}
	scoped.AcceptedClipIDs = append([]string(nil), segment.ClipIDs...)
	scoped.ClipCount = len(segment.ClipIDs)
	out.ClipEvidence = scoped
	return out
}

type SceneTextGenerator struct {
	Engine             *gencore.Engine
	Registry           *processor.SourceRegistry
	ClipAssets         ClipAssetResolver
	Probe              ClipProber
	Memory             *processor.Service
	Log                *zap.Logger
	segmentConcurrency int
}

const (
	defaultSceneGenerationTimeout = 3 * time.Minute
	// defaultSmallModelGenerationTimeout bounds one small-local-model scene.
	// payloadcheck caps a gemma e2b/e4b scene at 220 words, which is ~300
	// tokens: 60s is generous for a healthy GPU run and short enough that a
	// wedged model fails while the operator is still watching (LF-05). The
	// 2026-12-09 job sat 10m37s on script 1/6 because nothing bounded the small
	// model tighter than the generic 3 minute wait (and retries multiplied it).
	defaultSmallModelGenerationTimeout = 60 * time.Second
)

// sceneGenerationDeadline resolves the per-call budget: explicit operator
// override first, then a small-local-model ceiling, then the historical
// three-minute window. The Ollama chat call IS streamed (ticket 07), so the
// token-level idle watchdog owns "model stalled"; this budget is the wall-clock
// ceiling on ONE attempt, sized to the word contract the payload gate already
// enforces rather than to a generic number.
func sceneGenerationDeadline(model string) time.Duration {
	if raw := strings.TrimSpace(os.Getenv("VELOX_SCENE_GENERATION_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed >= 10*time.Second {
			return parsed
		}
	}
	m := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(m, "gemma") && (strings.Contains(m, "e2b") || strings.Contains(m, "e4b")) {
		return defaultSmallModelGenerationTimeout
	}
	return defaultSceneGenerationTimeout
}

// defaultRunGenerationBudget bounds one item's whole scene-text phase. Ticket
// 07: retries and several long segments could each stay inside their own
// deadline while the run itself never ended (the 2026-12-09 session watched
// 10m37s on script 1/6). The cap is on the RUN, not on a call: 45 minutes is
// the documented contractual window for a 30-minute piece.
const defaultRunGenerationBudget = 45 * time.Minute

// runGenerationBudget resolves the whole-run text budget from
// VELOX_SCRIPT_TOTAL_TIMEOUT, refusing a value below one minute so a typo
// cannot abort every run instantly.
func runGenerationBudget() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("VELOX_SCRIPT_TOTAL_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed >= time.Minute {
			return parsed
		}
	}
	return defaultRunGenerationBudget
}

// SetSegmentConcurrency configures the bounded fan-out used by streaming
// scene generation. The Engine's GenerationGate remains the hard Ollama
// ceiling; this controls how many scene jobs can be in flight locally.
func (g *SceneTextGenerator) SetSegmentConcurrency(concurrency int) {
	if g == nil {
		return
	}
	if concurrency <= 0 {
		concurrency = 1
	}
	g.segmentConcurrency = concurrency
}

// NewSceneTextGenerator constructs the generator; nil engine panics.
func NewSceneTextGenerator(engine *gencore.Engine, log *zap.Logger) *SceneTextGenerator {
	if engine == nil {
		panic("app: SceneTextGenerator requires a non-nil engine")
	}
	return &SceneTextGenerator{
		Engine: engine,
		Log:    log,
	}
}

// GenerateSceneText converts the request to a plan, invokes the engine, and
// converts its SpecScene output to []Scene.
func (g *SceneTextGenerator) GenerateSceneText(
	ctx context.Context,
	req scriptgen.GenerateRequest,
) ([]scriptgen.Scene, error) {
	scenes, _, err := g.GenerateSceneTextWithTrace(ctx, req)
	return scenes, err
}

// RepairSceneText expands one existing scene without regenerating the other
// scenes. It is the compatibility entry point; the bidirectional contract is
// RepairSceneTextWithinBounds.
func (g *SceneTextGenerator) RepairSceneText(
	ctx context.Context,
	req scriptgen.GenerateRequest,
	scene scriptgen.Scene,
	minimumWords int,
	attempt int,
) (scriptgen.Scene, error) {
	return g.RepairSceneTextWithinBounds(ctx, req, scene, minimumWords, 0, nil, attempt)
}

// RepairSceneTextWithinBounds expands OR compresses one existing scene without
// regenerating the others. The brief preserves every fact, name, date and
// quotation: the repair may change length, never invent a new claim. A draft
// above max_words is compressed into the declared range; a draft below
// min_words is expanded. The runner owns the bounded attempt policy and the
// final verdict; this adapter performs one focused model call and refuses an
// answer outside the declared bounds.
func (g *SceneTextGenerator) RepairSceneTextWithinBounds(
	ctx context.Context,
	req scriptgen.GenerateRequest,
	scene scriptgen.Scene,
	minimumWords, maximumWords int,
	requiredFacts []string,
	attempt int,
) (scriptgen.Scene, error) {
	if g == nil || g.Engine == nil {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair requires a configured engine")
	}
	if minimumWords < 1 {
		minimumWords = 1
	}
	if maximumWords > 0 && minimumWords > maximumWords {
		minimumWords = maximumWords
	}
	if attempt < 1 {
		attempt = 1
	}
	language := req.SourceLanguage
	current := strings.TrimSpace(scene.Text[language])
	if current == "" {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: scene %q has no source-language text to repair", scene.ID)
	}
	topic := strings.TrimSpace(req.Source.Topic)
	var segmentFacts []string
	for _, segment := range req.ScriptParams.Segments {
		if strings.TrimSpace(segment.ID) != scene.ID {
			continue
		}
		if candidate := strings.TrimSpace(segment.Topic); candidate != "" {
			topic = candidate
		}
		segmentFacts = segment.Anchors()
		break
	}
	if len(requiredFacts) == 0 {
		requiredFacts = segmentFacts
	}
	if topic == "" {
		topic = scene.ID
	}
	currentWords := scriptpkg.WordCount(current)
	compress := maximumWords > 0 && currentWords > maximumWords
	target := 0
	var brief string
	if compress {
		target = maximumWords
		brief = fmt.Sprintf("Compress only the existing scene narration below from %d words into between %d and %d words. Keep every fact, name, date and quotation unchanged; remove repetition, filler and redundant phrasing; do not add new facts. Attempt %d of 2. Existing narration:\n\n%s",
			currentWords, minimumWords, maximumWords, attempt, current)
	} else {
		target = minimumWords + minimumWords/10
		if target < minimumWords+25 {
			target = minimumWords + 25
		}
		if req.ScriptParams.SegmentWords > target && (maximumWords <= 0 || req.ScriptParams.SegmentWords <= maximumWords) {
			target = req.ScriptParams.SegmentWords
		}
		if maximumWords > 0 && target > maximumWords {
			target = maximumWords
		}
		brief = fmt.Sprintf("Expand only the existing scene narration below. Keep every fact, name, date and quotation unchanged; do not add new facts. Attempt %d of 2 must reach at least %d words and should read as natural spoken prose. Existing narration:\n\n%s",
			attempt, minimumWords, current)
	}
	if len(requiredFacts) > 0 {
		brief += fmt.Sprintf("\nEvery required fact must appear verbatim: %s.", strings.Join(requiredFacts, "; "))
	}
	repairReq := req
	repairReq.Source = scriptgen.Source{Type: scriptgen.SourceText, Topic: topic, SourceText: brief}
	repairReq.Intro = nil
	repairReq.Outro = nil
	repairReq.ScriptParams.Segments = nil
	repairReq.ScriptParams.SegmentTopics = nil
	repairReq.ScriptParams.SingleScene = true
	repairReq.ScriptParams.TargetWords = target
	repairReq.ScriptParams.SegmentWords = target
	repairReq.ScriptParams.MinWords = minimumWords
	repairReq.ScriptParams.SourceTextVerbatim = false
	repairReq.ScriptParams.UseMemory = false
	repairReq.ScriptParams.ForceRefresh = true

	scenes, err := g.GenerateSceneText(ctx, repairReq)
	if err != nil {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair scene %q: %w", scene.ID, err)
	}
	var repaired *scriptgen.Scene
	for i := range scenes {
		if strings.TrimSpace(scenes[i].ID) == scene.ID {
			repaired = &scenes[i]
			break
		}
	}
	if repaired == nil && len(scenes) > 0 {
		repaired = &scenes[0]
	}
	if repaired == nil {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair scene %q returned no scenes", scene.ID)
	}
	newText := strings.TrimSpace(repaired.Text[language])
	if newText == "" {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair scene %q returned empty text", scene.ID)
	}
	words := scriptpkg.WordCount(newText)
	if words < minimumWords {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair scene %q returned %d words, want at least %d", scene.ID, words, minimumWords)
	}
	if maximumWords > 0 && words > maximumWords {
		return scriptgen.Scene{}, fmt.Errorf("scenetext: repair scene %q returned %d words, want at most %d", scene.ID, words, maximumWords)
	}
	out := scene
	out.Text = make(map[scriptgen.Language]string, len(scene.Text)+1)
	for key, value := range scene.Text {
		out.Text[key] = value
	}
	out.Text[language] = newText
	return out, nil
}

// GenerateSceneTextStreamWithTrace generates explicit editorial segments one
// at a time. Each completed segment is emitted immediately, allowing the
// runner's downstream SceneTextReady fan-out to begin while the next model
// call is still running. Requests without explicit segments keep the batch
// path because prose has no safe scene boundary until the full response is
// available.
func (g *SceneTextGenerator) GenerateSceneTextStreamWithTrace(
	ctx context.Context,
	req scriptgen.GenerateRequest,
	emit func(scriptgen.Scene) error,
) (scriptpkg.SourceTrace, error) {
	if emit == nil {
		return scriptpkg.SourceTrace{}, fmt.Errorf("scenetext: stream emit callback is required")
	}
	// One budget for the whole item: per-call deadlines bound a model, this
	// bounds the run. Every per-call context derives from it.
	ctx, cancelRun := context.WithTimeout(ctx, runGenerationBudget())
	defer cancelRun()
	plan, err := g.buildPlan(ctx, req)
	if err != nil {
		return scriptpkg.SourceTrace{}, err
	}
	segments := append([]scriptpkg.ScriptSegment(nil), plan.Segments...)
	if len(segments) == 0 {
		return g.emitBatchScenes(ctx, req, emit)
	}
	// Probe liveness before scheduling segment calls. The probe does not
	// consume an inference slot and reports an unavailable model distinctly.
	if err := g.checkGenerationHealth(ctx); err != nil {
		return scriptpkg.SourceTrace{}, err
	}
	// One warm for the whole stream, one unload at its end (also on error or
	// cancellation). Per-segment Engine.Generate calls keep the model
	// resident, otherwise each scene pays a 12–20s cold reload.
	g.Engine.WarmGenerationModel(ctx, plan.Model)
	defer g.Engine.UnloadGenerationModel(ctx, plan.Model)

	generateOne := func(index int, segment scriptpkg.ScriptSegment) sceneSegmentResult {
		return g.generateStreamSegment(ctx, req, plan, segments, index, segment)
	}
	results := g.runSceneSegmentWorkers(ctx, segments, g.resolveSceneWorkers(req, len(segments)), generateOne)
	for output := range results {
		if output.err != nil {
			return scriptpkg.SourceTrace{}, output.err
		}
		if err := emit(output.scene); err != nil {
			return scriptpkg.SourceTrace{}, err
		}
	}
	return researchTrace(plan), nil
}

// sceneSegmentResult is one completed (or failed) streaming segment.
type sceneSegmentResult struct {
	index int
	scene scriptgen.Scene
	err   error
}

// generateStreamSegment builds and runs the isolated generation plan for one
// explicit segment. It is the body previously inlined in the streaming worker
// closure: same prompt isolation, same word-budget aim, same intro shortcut.
func (g *SceneTextGenerator) generateStreamSegment(
	ctx context.Context,
	req scriptgen.GenerateRequest,
	plan *scriptpkg.ResolvedGenerationPlan,
	segments []scriptpkg.ScriptSegment,
	index int,
	segment scriptpkg.ScriptSegment,
) sceneSegmentResult {
	segmentReq := req
	gen := req.Generation()
	// Each provider call owns exactly one topic. Keep it on the legacy
	// single-topic surface so the multi-segment paragraph validator does
	// not expect a five-paragraph envelope inside one call.
	segmentReq.ScriptParams.Segments = nil
	segmentReq.ScriptParams.SingleScene = true
	segmentTarget := segment.TargetWords
	if segmentTarget <= 0 {
		segmentTarget = gen.ScriptParams.SegmentWords
	}
	if segmentTarget <= 0 && gen.ScriptParams.TargetWords > 0 && len(segments) > 0 {
		segmentTarget = gen.ScriptParams.TargetWords / len(segments)
	}
	// The live Mike Tyson run measured 14% under the requested whole-script
	// target with this local model. For generated text with a near-target
	// minimum and no explicit maximum, use a modestly larger writing aim to
	// compensate. The requested target remains unchanged and this adds no cap.
	if plan.ClipEvidence == nil && segment.MaxWords <= 0 && segment.MinWords > 0 &&
		segmentTarget >= 100 && segment.MinWords*100 >= segmentTarget*90 {
		segmentTarget = (segmentTarget*115 + 99) / 100
	}
	if segmentTarget > 0 {
		segmentReq.ScriptParams.TargetWords = segmentTarget
		segment.TargetWords = segmentTarget
	}
	// Text-backed segments own their own editorial brief. Passing the
	// whole-script source_text into every model call repeats other scenes'
	// cities and phrases, dilutes the per-scene prompt, and can shorten the
	// generated narration. Keep global style/guidelines, but isolate source.
	if plan.ClipEvidence == nil && req.Source.Type == scriptgen.SourceText && strings.TrimSpace(segment.SourceText) != "" {
		segmentReq.Source.Topic = textutil.FirstNonEmpty(segment.Topic, segmentReq.Source.Topic)
		segmentReq.Source.SourceText = segment.SourceText
		segmentReq.Source.Query = ""
	}

	if len(segment.ClipIDs) == 0 {
		segmentReq.Source.Type = scriptgen.SourceText
		segmentReq.Source.Topic = textutil.FirstNonEmpty(segment.Topic, segmentReq.Source.Topic)
		segmentReq.Source.SourceText = segment.SourceText
		segmentReq.Source.Query = ""
	}
	segmentPlan := scopeSegmentPlan(plan, segment, index)
	// Ticket 51: the per-segment scope replaces SourceText with the brief so a
	// model call cannot see other scenes' wording. That isolation also removed
	// the only factual context a short epilogue brief had, so the plan-level
	// source travels separately and still reaches the prompt header.
	if len(segment.ClipIDs) == 0 && plan != nil {
		segmentPlan.PlanBackground = strings.TrimSpace(plan.SourceText)
	}
	if plan.ClipEvidence == nil && req.Source.Type == scriptgen.SourceText && strings.TrimSpace(segmentReq.Source.SourceText) != "" {
		segmentPlan.SourceText = segmentReq.Source.SourceText
		segmentPlan.SourceFingerprint = scriptpkg.BuildFingerprint(scriptpkg.FingerprintInputFromSource(genSourceToSourceSpec(segmentReq.Source), nil))
	}
	// Isolate the model context to this segment. The resolver keeps the
	// complete evidence pack for provenance, but a per-clip generation call
	// must not expose other segments' transcripts or narrative text; small
	// models otherwise merge the intro clips or drift into unrelated facts.
	// Keep the segment on the Engine plan so its word-budget validator is
	// active. The old nil value silently routed this call through the
	// unvalidated whole-script path, which is why 500-word targets could
	// become 900+ words.
	if segment.TargetWords > 0 || segment.MinWords > 0 || segment.MaxWords > 0 || segmentReq.ScriptParams.SegmentWords > 0 || segmentReq.ScriptParams.TargetWords > 0 {
		segmentPlan.Segments = []scriptpkg.ScriptSegment{segment}
	} else {
		segmentPlan.Segments = nil
	}
	segmentPlan.SingleScene = true
	segmentPlan.KeepModelResident = true
	segmentPlan.Topic = strings.TrimSpace(segment.Topic)
	segmentPlan.TargetWords = segmentReq.ScriptParams.TargetWords
	// The aggregate key is not safe for a segment replay, but the segment
	// plan now carries its own topic/source/target fingerprint. Reuse the
	// caller's memory policy so warm multi-segment runs do not regenerate
	// identical narration; force_refresh still bypasses the gate.
	segmentPlan.UseMemory = plan.UseMemory
	segmentPlan.RenderedPrompt = buildEditorialPromptFromGenReq(segmentReq)
	segmentPlan.CacheKey = scriptpkg.BuildCacheKey(&segmentPlan)
	// An explicitly authored intro is already the final editorial line.
	// Sending it through a generative model repeatedly expanded short clip
	// cues into long explanations (or failed the one-paragraph word gate).
	// Preserve the caller's concise sentence exactly; downstream translation,
	// voiceover, stock binding, and rendering still run through the normal path.
	if intro, ok := authoredIntroScene(segment, index, gen.SourceLanguage); ok {
		return intro
	}

	generationBudget := sceneGenerationDeadline(segmentReq.Model)
	var result *gencore.EngineResult
	var genErr error
	// Ticket 07: a segment above the small-model comfort ceiling is generated
	// as consecutive beats when the payload opts in (auto_beats). Each beat is
	// one model call with its own deadline; a beat failure fails the segment,
	// so a truncated narration is never delivered. Every other shape keeps the
	// single-call path untouched.
	if beats := segmentBeats(segmentPlan, generationTargetForBeats(segmentReq, segment, segmentTarget)); len(beats) > 1 {
		result, genErr = g.generateBeatSegment(ctx, segmentPlan, segment, beats)
	} else {
		segmentCtx, cancelSegment := context.WithTimeout(ctx, generationBudget)
		defer cancelSegment()
		result, genErr = g.Engine.Generate(segmentCtx, &segmentPlan)
	}
	if genErr != nil {
		if errors.Is(genErr, context.DeadlineExceeded) {
			return sceneSegmentResult{index: index, err: fmt.Errorf("scenetext: segment %d generation stalled for %s (model %q, no reply within the budget; model request or admission queue): %w", index, generationBudget, segmentReq.Model, genErr)}
		}
		return sceneSegmentResult{index: index, err: fmt.Errorf("scenetext: segment %d generate failed: %w", index, genErr)}
	}
	if g.Memory != nil && segmentPlan.UseMemory && result.CacheStatus == "generated" && result.Output.Text != "" {
		if _, saveErr := g.Memory.SaveAfterGeneration(ctx, processor.SaveGenerationInput{
			ChannelID: "default",
			Mode:      segmentPlan.Mode,
			Language:  segmentPlan.Language,
			Title:     segmentPlan.Title,
			Prompt:    segmentPlan.RenderedPrompt,
			Model:     result.Model,
			WordCount: result.WordCount,
			CacheKey:  segmentPlan.CacheKey,
		}, result.Output.Text); saveErr != nil && g.Log != nil {
			g.Log.Warn("scenetext: failed to save segment script cache",
				zap.String("segment_id", segment.ID), zap.Error(saveErr))
		}
	}
	scenes, convertErr := g.convertScenes(ctx, result, req.SourceLanguage, req.Audio, false)
	if convertErr != nil {
		return sceneSegmentResult{index: index, err: convertErr}
	}
	if len(scenes) == 0 && strings.TrimSpace(result.Output.Text) != "" {
		// Single-topic calls may legitimately return plain prose without a
		// structured SpecScene envelope. Reuse the canonical prose planner
		// instead of treating that valid narration as an empty segment.
		scenes, convertErr = g.convertClipProseScenes(ctx, &segmentPlan, result.Output.Text, segmentReq)
		if convertErr != nil {
			return sceneSegmentResult{index: index, err: fmt.Errorf("scenetext: segment %d prose planning failed: %w", index, convertErr)}
		}
	}
	if len(scenes) != 1 {
		return sceneSegmentResult{index: index, err: fmt.Errorf("scenetext: segment %d produced %d scenes; want exactly one", index, len(scenes))}
	}
	scenes[0].Index = index
	sceneID := strings.TrimSpace(segment.ID)
	if sceneID == "" {
		sceneID = fmt.Sprintf("scene-%d", index)
	}
	scenes[0].ID = sceneID
	if len(scenes[0].Clips) == 0 && scenes[0].Clip == nil && len(segment.ClipIDs) > 0 {
		for _, clipID := range segment.ClipIDs {
			clip, err := g.resolveEvidenceClip(ctx, &segmentPlan, clipID, true)
			if err != nil {
				return sceneSegmentResult{index: index, err: err}
			}
			ensureClipPlanningDuration(clip, scenes[0].DurationMS)
			scenes[0].Clips = append(scenes[0].Clips, clip)
			if scenes[0].Clip == nil {
				scenes[0].Clip = clip
			}
		}
	}
	// Apply the caller's per-clip stock marking to every attached clip
	// (streaming path: one segment, one scene).
	markSegmentStockClips(scenes[0].Clips, segment)
	return sceneSegmentResult{index: index, scene: scenes[0]}
}

// generationTargetForBeats returns the word budget the segment's narration aims
// at. The caller's declared target wins over the plan-derived one so a beat
// plan never shrinks the episode.
func generationTargetForBeats(req scriptgen.GenerateRequest, segment scriptpkg.ScriptSegment, segmentTarget int) int {
	if target := req.Generation().ScriptParams.TargetWords; target > 0 && target > segmentTarget {
		return target
	}
	return segmentTarget
}

// segmentBeats returns the beat plan for a segment that opts into auto_beats,
// or nil when the single-call path must run. Verbatim narration is authored
// prose and clip-evidence plans are transcript-bound: neither is a small-model
// text problem, so neither is split.
func segmentBeats(plan scriptpkg.ResolvedGenerationPlan, target int) []int {
	if !plan.AutoBeats || plan.SourceTextVerbatim || plan.ClipEvidence != nil {
		return nil
	}
	if target <= scriptpkg.DefaultBeatWords {
		return nil
	}
	return scriptpkg.PlanBeats(target, scriptpkg.DefaultBeatWords)
}

// generateBeatSegment writes one segment as consecutive beats and returns the
// concatenated narration as a single engine result, so the normal conversion,
// scene-id and clip-attachment path runs unchanged.
func (g *SceneTextGenerator) generateBeatSegment(
	ctx context.Context,
	plan scriptpkg.ResolvedGenerationPlan,
	segment scriptpkg.ScriptSegment,
	beats []int,
) (*gencore.EngineResult, error) {
	parts := make([]string, 0, len(beats))
	narrated := ""
	for i, words := range beats {
		beatPlan := plan
		beatSegment := segment
		beatSegment.TargetWords = words
		// The caller's bounds describe the whole scene, not one beat; keeping
		// them here would reject every beat for being "too short".
		beatSegment.MinWords = 0
		beatSegment.MaxWords = 0
		beatPlan.Segments = []scriptpkg.ScriptSegment{beatSegment}
		beatPlan.TargetWords = words
		if i > 0 && narrated != "" {
			// Progressive state: the next beat sees where the narration arrived
			// and is told to advance the story instead of restating it. Putting
			// it in Guidelines keeps it inside both the rendered prompt and the
			// cache fingerprint, so two beats with the same word budget never
			// collide on one cache key.
			beatPlan.Guidelines = strings.TrimSpace(plan.Guidelines +
				"\n\nDo not repeat facts already narrated; advance the story. Already narrated (for continuity only):\n" + narrated)
		}
		beatPlan.CacheKey = scriptpkg.BuildCacheKey(&beatPlan)
		beatCtx, cancelBeat := context.WithTimeout(ctx, sceneGenerationDeadline(plan.Model))
		beatResult, err := g.Engine.Generate(beatCtx, &beatPlan)
		cancelBeat()
		if err != nil {
			return nil, fmt.Errorf("BEAT_GENERATION_FAILED: segment %q beat %d/%d: %w", segment.ID, i+1, len(beats), err)
		}
		text := strings.TrimSpace(beatResult.Output.Text)
		if text == "" {
			return nil, fmt.Errorf("BEAT_GENERATION_FAILED: segment %q beat %d/%d returned no text", segment.ID, i+1, len(beats))
		}
		parts = append(parts, text)
		narrated = trailingSentences(text, 2)
	}
	combined := strings.Join(parts, "\n\n")
	words := len(strings.Fields(combined))
	return &gencore.EngineResult{
		Output: scriptpkg.ModelScriptOutputV1{
			SchemaVersion: 1,
			Text:          combined,
			WordCount:     words,
		},
		WordCount:   words,
		Model:       plan.Model,
		CacheStatus: "generated",
	}, nil
}

// trailingSentences returns the last n sentences of text (whitespace collapsed),
// which is the shortest useful continuity handoff between beats.
func trailingSentences(text string, n int) string {
	text = strings.TrimSpace(text)
	if text == "" || n <= 0 {
		return ""
	}
	sentences := make([]string, 0, 4)
	start := 0
	for i, r := range text {
		switch r {
		case '.', '!', '?':
			sentences = append(sentences, strings.TrimSpace(text[start:i+1]))
			start = i + 1
		}
	}
	if tail := strings.TrimSpace(text[start:]); tail != "" {
		sentences = append(sentences, tail)
	}
	if len(sentences) == 0 {
		return text
	}
	if len(sentences) > n {
		sentences = sentences[len(sentences)-n:]
	}
	return strings.Join(sentences, " ")
}

// authoredIntroScene returns the caller's intro verbatim when the segment is an
// explicitly authored intro.
//
// An explicitly authored intro is already the final editorial line. Sending it
// through a generative model repeatedly expanded short clip cues into long
// explanations (or failed the one-paragraph word gate); the caller's concise
// sentence is preserved exactly, while translation, voiceover, stock binding
// and rendering still run through the normal path.
func authoredIntroScene(segment scriptpkg.ScriptSegment, index int, language scriptgen.Language) (sceneSegmentResult, bool) {
	if !strings.EqualFold(strings.TrimSpace(segment.Kind), "intro") {
		return sceneSegmentResult{}, false
	}
	intro := strings.TrimSpace(segment.SourceText)
	if intro == "" {
		return sceneSegmentResult{}, false
	}
	sceneID := strings.TrimSpace(segment.ID)
	if sceneID == "" {
		sceneID = fmt.Sprintf("scene-%d", index)
	}
	return sceneSegmentResult{index: index, scene: scriptgen.Scene{
		ID:         sceneID,
		Index:      index,
		DurationMS: segment.DurationMS,
		Text:       map[scriptgen.Language]string{language: intro},
	}}, true
}

// runSceneSegmentWorkers runs the bounded segment fan-out. Results are
// delivered in completion order, exactly as the previous inline pool did.
func (g *SceneTextGenerator) runSceneSegmentWorkers(ctx context.Context, segments []scriptpkg.ScriptSegment, workers int, generate func(int, scriptpkg.ScriptSegment) sceneSegmentResult) <-chan sceneSegmentResult {
	jobs := make(chan int)
	results := make(chan sceneSegmentResult, len(segments))
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				results <- generate(index, segments[index])
			}
		}()
	}
	go func() {
		for index := range segments {
			select {
			case jobs <- index:
			case <-ctx.Done():
				close(jobs)
				wg.Wait()
				close(results)
				return
			}
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()
	return results
}

// resolveSceneWorkers applies the request and Engine concurrency ceilings.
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
