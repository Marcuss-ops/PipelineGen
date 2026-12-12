package scriptgeneration

// runner_phase_audio_sfx.go wires the overlay-SFX projection into the master
// audio compile. The overlay plan is final at this point, so its image/phrase windows
// become absolute cues on the plan the Rust renderer receives. This is the ONE
// place that resolves those cue assets: the same AudioAssetSource that serves
// audio.sound_effects, so an overlay cue can never come from a private
// manifest.

import (
	"context"
	"fmt"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// extendAudioPlanWithOverlaySFX appends the overlay plan's image cues to the
// compiled master plan and returns the re-sealed plan plus the merged asset
// table. A cue past the master timeline is inaudible and skipped with a
// warning; every other failure is fail-closed.
func (r *Runner) extendAudioPlanWithOverlaySFX(
	ctx context.Context,
	runID string,
	req contract.GenerateRequest,
	result *contract.GenerateResult,
	timeline capabilityaudio.CanonicalTimeline,
	plan capabilityaudio.CompiledAudioPlan,
	assets capabilityaudio.ResolvedAudioAssets,
) (capabilityaudio.CompiledAudioPlan, capabilityaudio.ResolvedAudioAssets, error) {
	if result == nil {
		return plan, assets, nil
	}
	pool, familyPools := r.soundEffectPools(ctx, runID)
	r.warnUnindexedSFXFamilies(runID, req.OverlayGroupSFX, familyPools, len(pool))
	intents, err := overlaySFXGroupIntentsForPlan(req, result.OverlayPlan, pool, familyPools)
	if err != nil {
		return plan, assets, err
	}
	if len(intents) == 0 {
		return plan, assets, nil
	}
	source := r.audioAssetSource
	if result.AudioPrefetch != nil && result.AudioPrefetch.AudioSource != nil {
		source = result.AudioPrefetch.AudioSource
	}
	if source == nil {
		return plan, assets, fmt.Errorf("overlay SFX requires the audio asset resolver, which is not wired")
	}
	merged := append(capabilityaudio.ResolvedAudioAssets(nil), assets...)
	known := make(map[string]struct{}, len(merged))
	for _, asset := range merged {
		known[asset.AssetID] = struct{}{}
	}
	resolvedByID := make(map[string]struct{}, len(intents))
	// naturalDurationUS is the probed length of each resolved cue file. A cue
	// may never outlive the file it plays, so the layer is clamped to it
	// instead of reading past the end into silence.
	naturalDurationUS := make(map[string]int64, len(intents))
	layers := make([]capabilityaudio.AudioLayer, 0, len(intents))
	for _, intent := range intents {
		startUS := intent.AtMS * 1000
		if startUS >= timeline.DurationUS {
			r.log.Warn("overlay SFX cue starts after the master audio timeline; cue skipped",
				zap.String("run_id", runID),
				zap.String("asset_id", intent.AssetID),
				zap.Int64("at_ms", intent.AtMS),
				zap.Int64("master_duration_us", timeline.DurationUS))
			continue
		}
		if intent.DurationMS <= 0 {
			continue
		}
		publicID := strings.TrimSpace(intent.AssetID)
		if _, ok := resolvedByID[publicID]; !ok {
			resolved, err := source.ResolveAudioAsset(ctx, capabilityaudio.CanonicalAssetID(publicID))
			if err != nil {
				return plan, assets, fmt.Errorf("overlay SFX: resolve audio asset %q: %w", publicID, err)
			}
			if strings.TrimSpace(resolved.Path) == "" {
				return plan, assets, fmt.Errorf("overlay SFX: audio asset %q resolved to an empty path", publicID)
			}
			// The plan references the caller-visible alias, exactly like the
			// audio intent resolver: the registry identity stays physical.
			resolved.AssetID = publicID
			naturalDurationUS[publicID] = resolved.DurationUS
			if _, exists := known[publicID]; !exists {
				merged = append(merged, resolved)
				known[publicID] = struct{}{}
			}
			resolvedByID[publicID] = struct{}{}
		}
		layer, err := overlaySFXLayer(intent, naturalDurationUS[publicID], timeline.DurationUS-startUS)
		if err != nil {
			return plan, assets, err
		}
		layers = append(layers, layer)
	}
	if err := plan.AppendSFXLayers(timeline, layers); err != nil {
		return plan, assets, err
	}
	return plan, merged, nil
}

// overlaySFXLayer projects one resolved cue onto the master plan. The declared
// source trim is honoured instead of dropped (an asset with a slow attack is
// skipped, not played and truncated), and the window is clamped to the
// remaining timeline and to the resolved file, so a cue can never read past the
// end of its own source.
func overlaySFXLayer(intent scriptpkg.SoundEffectIntent, naturalDurationUS, timelineRemainingUS int64) (capabilityaudio.AudioLayer, error) {
	startUS := intent.AtMS * 1000
	if startUS < 0 {
		return capabilityaudio.AudioLayer{}, fmt.Errorf("overlay SFX %q: cue at %dms is before the timeline start", intent.AssetID, intent.AtMS)
	}
	if timelineRemainingUS <= 0 {
		return capabilityaudio.AudioLayer{}, fmt.Errorf("overlay SFX %q: cue at %dms has no remaining timeline", intent.AssetID, intent.AtMS)
	}
	sourceInUS := intent.SourceInMS * 1000
	if sourceInUS < 0 {
		return capabilityaudio.AudioLayer{}, fmt.Errorf("overlay SFX %q: source_in_ms must be >= 0", intent.AssetID)
	}
	durationUS := intent.DurationMS * 1000
	if durationUS > timelineRemainingUS {
		durationUS = timelineRemainingUS
	}
	if naturalDurationUS > 0 {
		if sourceInUS >= naturalDurationUS {
			return capabilityaudio.AudioLayer{}, fmt.Errorf("overlay SFX %q: source_in_ms %d is past the resolved %dus source", intent.AssetID, intent.SourceInMS, naturalDurationUS)
		}
		if remaining := naturalDurationUS - sourceInUS; durationUS > remaining {
			durationUS = remaining
		}
	}
	if durationUS <= 0 {
		return capabilityaudio.AudioLayer{}, fmt.Errorf("overlay SFX %q: cue has no positive duration", intent.AssetID)
	}
	return capabilityaudio.AudioLayer{
		AssetID:         strings.TrimSpace(intent.AssetID),
		TimelineStartUS: startUS,
		DurationUS:      durationUS,
		SourceInUS:      sourceInUS,
		GainDB:          intent.GainDB,
	}, nil
}

// warnUnindexedSFXFamilies reports a requested family that has no indexed
// asset. The projection falls back to the flat editorial pool (and the built-in
// whoosh aliases when even that is empty), so the run still carries sound; the
// warning is what tells an operator the payload asked for a family the catalog
// does not hold yet.
func (r *Runner) warnUnindexedSFXFamilies(runID string, policies map[string]scriptpkg.GroupSFXPolicy, familyPools map[string][]string, flatPoolSize int) {
	if r == nil || r.log == nil || len(policies) == 0 {
		return
	}
	for group, policy := range policies {
		if policy.Mode != "random" {
			continue
		}
		family := strings.ToLower(strings.TrimSpace(policy.Family))
		if family == "" || len(familyPools[family]) > 0 {
			continue
		}
		r.log.Warn("overlay SFX family has no indexed asset; using the flat SFX pool",
			zap.String("run_id", runID),
			zap.String("group", group),
			zap.String("family", family),
			zap.Int("flat_pool_size", flatPoolSize))
	}
}

// soundEffectPools resolves the indexed one-shots ONCE per run and returns
// both views of that one listing: the flat pool and the per-family pools.
// They used to be two separate queries (four per run across both callers), so
// the selection could receive two candidate sets that disagree while paying
// for the listing twice. The families come from the kernel vocabulary, never
// from a local list.
func (r *Runner) soundEffectPools(ctx context.Context, runID string) ([]string, map[string][]string) {
	if r == nil || r.audioAssetSource == nil {
		return nil, nil
	}
	source, ok := r.audioAssetSource.(scriptaudio.SoundEffectPoolSource)
	if !ok {
		return nil, nil
	}
	candidates, err := source.ListSoundEffectCandidates(ctx)
	if err != nil {
		if r.log != nil {
			r.log.Warn("sound-effect pool unavailable; falling back to built-in whoosh aliases",
				zap.String("run_id", runID), zap.Error(err))
		}
		return nil, nil
	}
	familyPools := make(map[string][]string, len(scriptpkg.SFXFamilyNames()))
	for _, family := range scriptpkg.SFXFamilyNames() {
		familyPools[family] = scriptaudio.FilterSoundEffectCandidatesByFamily(candidates, family)
	}
	return scriptaudio.FilterSoundEffectCandidates(candidates), familyPools
}

// soundEffectPool is the host's flat-pool accessor. It shares the single
// listing above instead of repeating the query, so the host and the compile
// always see the same candidates. It stays here because it is the only part
// that needs the Runner's narrow AudioAssetSource field; the filtering itself
// belongs to the audio target package.
func (r *Runner) soundEffectPool(ctx context.Context, runID string) []string {
	pool, _ := r.soundEffectPools(ctx, runID)
	return pool
}
