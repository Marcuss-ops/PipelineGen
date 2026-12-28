package script

import (
	"context"
	"fmt"
	"math"
	"strings"

	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scenepkg "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/scene"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

func researchTrace(plan *scriptpkg.ResolvedGenerationPlan) scriptpkg.SourceTrace {
	var trace scriptpkg.SourceTrace
	if plan == nil || plan.ResearchEvidence == nil {
		return trace
	}
	trace.ResearchEvidence = plan.ResearchEvidence.Clone()
	if plan.ResearchReport != nil {
		report := *plan.ResearchReport
		report.Evidence = trace.ResearchEvidence.Clone()
		trace.ResearchReport = &report
	} else {
		trace.ResearchReport = &scriptpkg.ResearchReport{Status: "SUCCEEDED", Mode: "multi_candidate", SearchEnabled: true, Searched: true, QualityGatePassed: true, Evidence: trace.ResearchEvidence.Clone()}
	}
	return trace
}

// explicitClipBriefProse extracts caller-provided CLIP N briefs. This is a
// deterministic, source-grounded recovery for a transient/empty model reply;
// it never fabricates scene text or invents a placeholder.
func explicitClipBriefProse(source string, count int) string {
	if strings.TrimSpace(source) == "" || count <= 0 {
		return ""
	}
	briefs := make([]string, 0, count)
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "CLIP ") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon < 0 || strings.TrimSpace(line[colon+1:]) == "" {
			continue
		}
		briefs = append(briefs, strings.TrimSpace(line[colon+1:]))
		if len(briefs) == count {
			break
		}
	}
	if len(briefs) != count {
		return ""
	}
	return strings.Join(briefs, "\n\n")
}

// convertClipProseScenes is the canonical bridge for the plain-text clip
// contract. The model owns narrative prose; PipelineGen owns scene count,
// clip binding, source ranges and audio intents. In particular, the first
// declared segment is an unbound short intro and accepted clips bind to the
// following scenes one-to-one.
func (g *SceneTextGenerator) convertClipProseScenes(
	ctx context.Context,
	plan *scriptpkg.ResolvedGenerationPlan,
	prose string,
	req scriptgen.GenerateRequest,
) ([]scriptgen.Scene, error) {
	if plan == nil {
		return nil, fmt.Errorf("prose scene conversion requires a generation plan")
	}
	if plan.ClipEvidence == nil || len(plan.ClipEvidence.AcceptedClipIDs) == 0 {
		return convertTextProseScenes(plan, prose, req)
	}
	clipIDs := plan.ClipEvidence.AcceptedClipIDs
	count := len(clipIDs)
	if len(plan.Segments) > 0 {
		count = len(plan.Segments)
	}
	if count <= 0 {
		return nil, fmt.Errorf("clip prose requires accepted clips")
	}
	draft := scenepkg.NewSceneSynthesizer().FromProse(prose, count)
	if len(draft) != count {
		return nil, fmt.Errorf("planned %d scenes, synthesized %d", count, len(draft))
	}

	scenes := make([]scriptgen.Scene, 0, count)
	for i, raw := range draft {
		text := strings.TrimSpace(raw.Text)
		if text == "" {
			return nil, fmt.Errorf("scene %d has empty prose", i)
		}
		durationMS := int64(math.Max(1000, float64(len(strings.Fields(text))*60000/150)))
		out := scriptgen.Scene{
			ID:         fmt.Sprintf("scene-%d", i),
			Index:      i,
			DurationMS: durationMS,
			DurationUS: durationMS * 1000,
			TextSource: scriptgen.SceneTextSourceGenerated,
			Text:       map[scriptgen.Language]string{req.SourceLanguage: text},
			Audio:      capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover},
		}

		ownedIDs := []string(nil)
		var ownedSegment scriptpkg.ScriptSegment
		if len(plan.Segments) > 0 && i < len(plan.Segments) {
			ownedIDs = plan.Segments[i].ClipIDs
			ownedSegment = plan.Segments[i]
		} else {
			clipIndex := i
			if len(plan.Segments) == len(clipIDs)+1 {
				clipIndex = i - 1
			}
			if clipIndex >= 0 && clipIndex < len(clipIDs) {
				ownedIDs = []string{clipIDs[clipIndex]}
			}
		}
		var offsetUS int64
		if len(ownedIDs) > 0 {
			out.DurationUS = 0
		}
		for _, clipID := range ownedIDs {
			clip, err := g.resolveEvidenceClip(ctx, plan, clipID, true)
			if err != nil {
				return nil, err
			}
			// A Drive-only clip without recorded start/end metadata carries no
			// usable source range yet. Fall back to the narration estimate so
			// the canonical timeline can still be planned; the real duration
			// is certified at render time from the materialized binary.
			ensureClipPlanningDuration(clip, durationMS)
			clipDurationUS := (clip.SourceOutMS - clip.SourceInMS) * 1000
			// Stock-marked clips are audio-only: they are never rendered and
			// never shown, while their original audio joins the generated
			// voiceover at full original volume.
			stockMarked := scriptpkg.SegmentClipIsStock(ownedSegment, clipID)
			if stockMarked {
				clip.AsStock = true
			}
			out.Clips = append(out.Clips, clip)
			if out.Clip == nil {
				out.Clip = clip
			}
			out.DurationUS += clipDurationUS
			if stockMarked {
				out.AudioIntents = append(out.AudioIntents, stockClipAudioIntent(clipID, clip.SourceInMS*1000, clipDurationUS, offsetUS))
			} else {
				out.AudioIntents = append(out.AudioIntents, capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioClip, ClipAssetID: clipID, SourceInUS: clip.SourceInMS * 1000, SourceDurationUS: clipDurationUS, TimelineOffsetUS: offsetUS, TimelineDurationUS: clipDurationUS, UseOriginalAudio: true})
			}
			offsetUS += clipDurationUS
		}
		if len(out.Clips) > 0 {
			out.DurationMS = out.DurationUS / 1000
			out.Audio = out.AudioIntents[0]
			out.AudioIntents = append(out.AudioIntents, capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover})
		}
		scenes = append(scenes, out)
	}
	return scenes, nil
}

// SetSourceRegistry injects the source registry used to resolve
// non-text sources (clips, catalog, search, curate). The registry is
// built later in the composition root than the SceneTextGenerator,
// so it is supplied via this setter.
func (g *SceneTextGenerator) SetSourceRegistry(reg *processor.SourceRegistry) {
	g.Registry = reg
}

// SetClipAssetResolver supplies the canonical media-registry lookup used to
// enrich model bindings with the local path, byte hash, duration, and source
// range required by the sealed RenderPlan. The model only emits a logical ID;
// renderable file identity must come from the registry, never from the model.
func (g *SceneTextGenerator) SetClipAssetResolver(resolver ClipAssetResolver) {
	g.ClipAssets = resolver
}

// SetClipProber supplies the canonical media probe port used to measure
// asset durations when the catalog duration is absent.
func (g *SceneTextGenerator) SetClipProber(prober ClipProber) {
	g.Probe = prober
}

// SetMemoryService wires the canonical gemmamemory service used to cache
// successfully generated scene text. The durable runner path calls the
// engine directly (not through the legacy finalizer), so the save must
// happen here to make COLD→WARM replay deterministic. Optional: when nil,
// caching is a no-op.
func (g *SceneTextGenerator) SetMemoryService(svc *processor.Service) {
	if g != nil {
		g.Memory = svc
	}
}

// ResolveVidRushPlan resolves the per-run generation plan used by the
// incremental VidRush coordinator. It is the same plan buildPlan produces for
// text generation, so the coordinator enriches with the caller's language,
// title, segments and media policy.
func (g *SceneTextGenerator) ResolveVidRushPlan(ctx context.Context, req scriptgen.GenerateRequest) (*scriptpkg.ResolvedGenerationPlan, error) {
	return g.buildPlan(ctx, req)
}

// buildPlan converts a scriptgeneration.GenerateRequest into a
// ResolvedGenerationPlan consumable by the engine. For text sources
// it assembles the topic/source_text directly. For non-text sources
// it delegates to the injected SourceRegistry to fetch clip evidence
// and the canonical source text.
func (g *SceneTextGenerator) buildPlan(ctx context.Context, req scriptgen.GenerateRequest) (*scriptpkg.ResolvedGenerationPlan, error) {
	gen := req.Generation()
	topic := req.Source.Topic
	if topic == "" && req.Source.SourceText != "" {
		topic = firstLine(req.Source.SourceText)
	}
	title := gen.Title
	if title == "" {
		title = topic
		if title == "" {
			title = "Untitled Script"
		}
	}

	renderedPrompt := buildEditorialPromptFromGenReq(req)
	plan := newResolvedGenerationPlan(req, topic, title, renderedPrompt)

	// Non-text sources require source resolution to populate clip
	// evidence and the canonical source text.
	if strings.TrimSpace(string(req.Source.Type)) == "" {
		return nil, fmt.Errorf("scenetext: source.type is required for source lookup (empty discriminator is a contract error)")
	}
	if !scriptpkg.IsKnownSourceType(req.Source.Type) {
		return nil, fmt.Errorf("scenetext: unsupported source type %q", req.Source.Type)
	}
	if req.Source.Type != scriptgen.SourceText {
		if g.Registry == nil {
			return nil, fmt.Errorf("scenetext: source registry not wired for source type %q", req.Source.Type)
		}
		resolved, err := g.Registry.Resolve(ctx, genSourceToSourceSpec(req.Source), genRequestToResolutionContext(req))
		if err != nil {
			return nil, fmt.Errorf("scenetext: source resolution failed for type %q: %w", req.Source.Type, err)
		}
		if resolved.Topic != "" {
			plan.Topic = resolved.Topic
		}
		if resolved.Title != "" {
			plan.Title = resolved.Title
		}
		// An explicit source_text is the caller's editorial brief for Gemma.
		// Resolver evidence enriches the plan but must not replace that brief.
		if plan.SourceText == "" && resolved.SourceText != "" {
			plan.SourceText = resolved.SourceText
		}
		if resolved.Segments != nil {
			plan.Segments = scriptpkg.CloneScriptSegments(resolved.Segments)
		}
		if resolved.ClipEvidence != nil {
			plan.ClipEvidence = resolved.ClipEvidence
		}
		if resolved.ResearchEvidence != nil {
			plan.ResearchEvidence = resolved.ResearchEvidence.Clone()
		}
		if resolved.ResearchReport != nil {
			report := *resolved.ResearchReport
			if report.Evidence != nil {
				report.Evidence = report.Evidence.Clone()
			}
			plan.ResearchReport = &report
		}
		if resolved.Fingerprint != "" {
			plan.SourceFingerprint = resolved.Fingerprint
		}
		if resolved.Type != "" {
			plan.SourceKind = string(resolved.Type)
		}
		// Re-render the prompt from the resolved source text so the
		// engine actually sees the clip evidence.
		plan.RenderedPrompt = buildEditorialPrompt(plan.Topic, plan.SourceText, gen.Title, req.Source.Query, gen.ScriptParams.TargetWords, gen.ScriptParams.MinWords, gen.ScriptParams.Style, gen.ScriptParams.Guidelines, string(gen.SourceLanguage), gen.ScriptParams.PromptVersion)
	}

	// Text sources do not go through a resolver; derive the canonical
	// source fingerprint directly so the memory-gate cache key is
	// content-aware and deterministic across COLD/WARM replays.
	if plan.SourceFingerprint == "" && req.Source.Type == scriptgen.SourceText {
		plan.SourceFingerprint = scriptpkg.BuildFingerprint(scriptpkg.FingerprintInputFromSource(genSourceToSourceSpec(req.Source), nil))
	}
	plan.CacheKey = scriptpkg.BuildCacheKey(plan)

	return plan, nil
}

// newResolvedGenerationPlan builds the plan skeleton (including the media
// requirements) before source resolution enriches it.
func newResolvedGenerationPlan(req scriptgen.GenerateRequest, topic, title, renderedPrompt string) *scriptpkg.ResolvedGenerationPlan {
	gen := req.Generation()
	itemID := strings.TrimSpace(req.GenerationItemID)
	if itemID == "" {
		itemID = strings.TrimSpace(req.IdempotencyKey)
	}
	episodeID := strings.TrimSpace(req.EpisodeID)
	if episodeID == "" {
		episodeID = scriptpkg.EpisodeID(gen.Project, itemID)
	}
	plan := &scriptpkg.ResolvedGenerationPlan{
		ID:                         req.IdempotencyKey,
		Title:                      title,
		GenerationItemID:           itemID,
		EpisodeID:                  episodeID,
		EpisodeRevision:            scriptpkg.NormalizeEpisodeRevision(req.EpisodeRevision),
		AllowScriptOverlap:         req.AllowScriptOverlap,
		ScriptOverlapAuthorization: req.ScriptOverlapAuthorization,
		// DriveFolderID is the run-scoped artifact root shared by entity-image
		// materialization and overlay publication. Generated media belongs
		// under this explicit render/artifact root, never under the script
		// JSON tree.
		DriveFolderID:      strings.TrimSpace(gen.Render.DriveFolderID),
		Project:            gen.Project,
		Model:              gen.Model,
		Tone:               gen.Tone,
		Topic:              topic,
		Language:           string(gen.SourceLanguage),
		SourceText:         req.Source.SourceText,
		RenderedPrompt:     renderedPrompt,
		Mode:               scriptpkg.ModeForSource(scriptpkg.SourceType(req.Source.Type)),
		SaveToDB:           req.SaveToDB,
		SourceKind:         string(req.Source.Type),
		MediaMode:          req.MediaMode,
		TargetWords:        gen.ScriptParams.TargetWords,
		SingleScene:        gen.ScriptParams.SingleScene,
		Duration:           gen.ScriptParams.Duration,
		MinWords:           gen.ScriptParams.MinWords,
		SegmentWords:       gen.ScriptParams.SegmentWords,
		Segments:           append([]scriptpkg.ScriptSegment(nil), gen.ScriptParams.Segments...),
		SourceTextVerbatim: gen.ScriptParams.SourceTextVerbatim,
		AutoBeats:          gen.ScriptParams.AutoBeats,
		SentencesPerImage:  gen.ScriptParams.SentencesPerImage,
		ImagesPerScene:     gen.ScriptParams.ImagesPerScene,
		Style:              textutil.FirstNonEmpty(gen.Style, gen.ScriptParams.Style),
		Guidelines:         gen.ScriptParams.Guidelines,
		NumClips:           req.Source.NumClips,
		MediaPlan:          req.MediaPlan.Clone(),
		// The incremental VidRush coordinator needs the same fixed sections
		// as the runner: applyFixedSections commits each non-empty intro/outro
		// as an additional scene around the generated body.
		Intro: scriptpkg.CloneFixedSection(gen.Intro),
		Outro: scriptpkg.CloneFixedSection(gen.Outro),
		// The direct stock-binding gate (search + materialization) runs in the
		// incremental VidRush coordinator against THIS plan, so the caller's
		// stock bindings — explicit stock_bindings AND the per-segment
		// stock_folder shorthand, already expanded at ingress — must reach it.
		StockBindings:       append([]scriptpkg.StockBindingInput(nil), req.StockBindings...),
		GroundingPolicy:     req.Source.GroundingPolicy,
		FallbackPolicy:      req.Source.FallbackPolicy,
		PromptVersion:       gen.ScriptParams.PromptVersion,
		EditorPromptVersion: gen.ScriptParams.EditorPromptVersion,
		QAPromptVersion:     gen.ScriptParams.QAPromptVersion,
		UseMemory:           gen.ScriptParams.UseMemory,
		ForceRefresh:        req.ForceRefresh || req.ScriptParams.ForceRefresh,
		PromptProfile:       "default-v1",
		// Postprocessors left empty — the engine generates raw
		// narrative prose. Downstream phases handle translation
		// and voiceover.
	}
	plan.MediaRequirements = scriptpkg.ResolveMediaRequirements(
		req.MediaMode,
		req.GenerateSceneImages,
		req.ScriptParams.ImagesPerScene,
		req.OverlayCategories,
		req.MediaPlan.Extraction.EntityImages,
	)
	return plan
}

// convertTextProseScenes handles plans without clip evidence: the model prose
// is partitioned into the planned text scenes.
func convertTextProseScenes(plan *scriptpkg.ResolvedGenerationPlan, prose string, req scriptgen.GenerateRequest) ([]scriptgen.Scene, error) {
	count := len(plan.Segments)
	if count == 0 {
		count = 1
	}
	// source_text is editorial context for generation, not the finished
	// narration. The engine has already produced (or explicitly recovered)
	// prose for this segment, so always materialize scenes from that prose.
	if len(plan.Segments) > 0 {
		generated := scenepkg.NewSceneSynthesizer().FromProse(prose, count)
		if len(generated) != count {
			return nil, fmt.Errorf("planned %d text scenes, synthesized %d from generated prose", count, len(generated))
		}
		scenes := make([]scriptgen.Scene, 0, count)
		for i, seg := range plan.Segments {
			text := strings.TrimSpace(generated[i].Text)
			if text == "" {
				return nil, fmt.Errorf("text scene %d has empty source_text/topic", i)
			}
			segID := strings.TrimSpace(seg.ID)
			if segID == "" {
				segID = fmt.Sprintf("scene-%d", i)
			}
			scenes = append(scenes, scriptgen.Scene{
				ID:         segID,
				Index:      i,
				TextSource: scriptgen.SceneTextSourceGenerated,
				Text:       map[scriptgen.Language]string{req.SourceLanguage: text},
				Audio:      capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover},
				AudioIntents: []capabilityaudio.AudioIntent{{
					Mode: capabilityaudio.AudioVoiceover,
				}},
			})
		}
		return scenes, nil
	}
	draft := scenepkg.NewSceneSynthesizer().FromProse(prose, count)
	if len(draft) != count {
		return nil, fmt.Errorf("planned %d text scenes, synthesized %d", count, len(draft))
	}
	scenes := make([]scriptgen.Scene, 0, count)
	for i, raw := range draft {
		text := strings.TrimSpace(raw.Text)
		if text == "" {
			return nil, fmt.Errorf("text scene %d has empty prose", i)
		}
		scenes = append(scenes, scriptgen.Scene{
			ID:         fmt.Sprintf("scene-%d", i),
			Index:      i,
			TextSource: scriptgen.SceneTextSourceGenerated,
			Text:       map[scriptgen.Language]string{req.SourceLanguage: text},
			Audio:      capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover},
			AudioIntents: []capabilityaudio.AudioIntent{{
				Mode: capabilityaudio.AudioVoiceover,
			}},
		})
	}
	return scenes, nil
}

// convertScenes maps the engine's structured SpecScene output into
// the simple Scene type consumed by the scriptgeneration runner.
func (g *SceneTextGenerator) convertScenes(
	ctx context.Context,
	result *gencore.EngineResult,
	sourceLang scriptgen.Language,
	requestedAudio capabilityaudio.AudioMode,
	requireLocalMedia bool,
) ([]scriptgen.Scene, error) {
	scenes := make([]scriptgen.Scene, 0, len(result.Output.SpecScene.Scenes))
	for _, s := range result.Output.SpecScene.Scenes {
		scene := scriptgen.Scene{
			ID:         s.ID,
			Index:      s.Index,
			TextSource: scriptgen.SceneTextSourceGenerated,
			Text: map[scriptgen.Language]string{
				sourceLang: s.Text,
			},
		}
		// The model emits only a logical clip ID. Resolve all render-critical
		// fields from the canonical media registry before a RenderPlan can be
		// built; accepting model-supplied paths or hashes would break the
		// registry/CAS ownership boundary.
		bindings := append([]scriptpkg.ClipBinding(nil), s.Bindings.Clips...)
		if len(bindings) == 0 && s.Bindings.Clip != nil {
			bindings = []scriptpkg.ClipBinding{*s.Bindings.Clip}
		}
		var totalDurationUS int64
		var timelineOffsetUS int64
		for _, binding := range bindings {
			if strings.TrimSpace(binding.ClipID) == "" {
				continue
			}
			clip, err := g.resolveRenderClip(ctx, binding)
			if err != nil {
				if requireLocalMedia {
					return nil, err
				}
				clip = &scriptgen.ClipReference{ID: binding.ClipID, Title: binding.ClipTitle, DriveLink: binding.DriveLink}
			}
			clip.SourceInMS, clip.SourceOutMS = binding.StartMs, binding.EndMs
			if binding.DurationMs > 0 && clip.Duration == 0 {
				clip.Duration = float64(binding.DurationMs) / 1000
				clip.FrameCount = int64(math.Round(clip.Duration * 30))
			}
			// Drive-only clips (render not requested) may carry no recorded
			// source range or duration. Fall back to the narration estimate so
			// the canonical timeline can still be planned.
			ensureClipPlanningDuration(clip, int64(math.Max(1000, float64(len(strings.Fields(s.Text))*60000/150))))
			durationUS := int64(math.Round(clip.Duration * 1_000_000))
			sourceInUS := int64(0)
			if clip.SourceOutMS > clip.SourceInMS {
				sourceInUS = clip.SourceInMS * 1000
				durationUS = int64(clip.SourceOutMS-clip.SourceInMS) * 1000
			}
			totalDurationUS += durationUS
			scene.Clips = append(scene.Clips, clip)
			if requestedAudio == capabilityaudio.AudioModeCombinedTimeline && durationUS > 0 {
				scene.AudioIntents = append(scene.AudioIntents, capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioClip, ClipAssetID: clip.ID, SourceInUS: sourceInUS, SourceDurationUS: durationUS, TimelineOffsetUS: timelineOffsetUS, TimelineDurationUS: durationUS, UseOriginalAudio: true})
			}
			timelineOffsetUS += durationUS
		}
		if len(scene.Clips) > 0 {
			scene.Clip = scene.Clips[0]
			scene.DurationUS, scene.DurationMS = totalDurationUS, totalDurationUS/1000
			if len(scene.AudioIntents) > 0 {
				scene.Audio = scene.AudioIntents[0]
			} else {
				scene.Audio = capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioSilence}
			}
		}
		scenes = append(scenes, scene)
	}
	// Non-clip scenes have no source media duration yet. Use the engine's
	// deterministic estimate as the initial timeline duration; the voiceover
	// stage replaces it with the certified TTS duration before compilation.
	fallbackMS := int64(1000)
	if result.EstDuration > 0 && len(scenes) > 0 {
		fallbackMS = int64(result.EstDuration) * 1000 / int64(len(scenes))
		if fallbackMS <= 0 {
			fallbackMS = 1000
		}
	}
	for i := range scenes {
		if scenes[i].DurationMS <= 0 {
			scenes[i].DurationMS = fallbackMS
		}
		if scenes[i].DurationUS <= 0 {
			scenes[i].DurationUS = scenes[i].DurationMS * 1000
		}
	}
	return scenes, nil
}

// Compile-time connection lock: the production adapter must keep satisfying
// the streaming seams so the runner's SceneTextReady fan-out (per-scene emit
// while later scenes are still generating) can never silently fall back to a
// batch-only TextGenerator after a refactor.
var (
	_ scriptgen.SceneTextStreamer      = (*SceneTextGenerator)(nil)
	_ scriptgen.SceneTextTraceStreamer = (*SceneTextGenerator)(nil)
	_ scriptgen.TextGenerator          = (*SceneTextGenerator)(nil)
)

// resolveRenderClip is the only binding-to-render-asset bridge. Paths, hashes,
// durations, and Drive links are always read from the canonical registry.
func (g *SceneTextGenerator) resolveRenderClip(ctx context.Context, binding scriptpkg.ClipBinding) (*scriptgen.ClipReference, error) {
	if g.ClipAssets == nil {
		return nil, fmt.Errorf("resolve clip %s: canonical asset registry is not configured", binding.ClipID)
	}
	canonical, err := g.ClipAssets.ResolveByMediaAssetID(ctx, binding.ClipID)
	if err != nil {
		return nil, fmt.Errorf("resolve clip %s: %w", binding.ClipID, err)
	}
	if canonical == nil {
		return nil, fmt.Errorf("resolve clip %s: canonical asset not found", binding.ClipID)
	}
	sha256Hex, err := renderAssetSHA256(canonical)
	if err != nil {
		return nil, fmt.Errorf("resolve clip %s binary sha256: %w", binding.ClipID, err)
	}
	duration, err := g.renderAssetDurationSeconds(ctx, canonical)
	if err != nil {
		return nil, fmt.Errorf("resolve clip %s duration: %w", binding.ClipID, err)
	}
	return &scriptgen.ClipReference{
		ID: binding.ClipID, Title: binding.ClipTitle, DriveLink: canonical.DriveLink(),
		Path: canonical.LocalPath(), AudioPath: canonical.LocalPath(), SHA256: sha256Hex,
		Duration:       duration,
		DurationUS:     int64(math.Round(duration * 1_000_000)),
		DurationSource: resolveClipDurationSource(canonical),
		FrameCount:     int64(math.Round(duration * 30)),
		// Subject identity threads the canonical asset metadata onto the clip
		// reference so the scene↔clip identity gate can certify the clip
		// actually features the subject its scene narrates.
		Speakers:        canonical.Speakers(),
		MentionedPeople: canonical.MentionedPeople(),
		Subject:         canonical.GetMetadataString("subject"),
	}, nil
}
