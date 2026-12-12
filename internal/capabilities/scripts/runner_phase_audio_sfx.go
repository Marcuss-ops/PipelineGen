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
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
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
	// substituted maps a cue's selected asset onto the pool asset that was
	// actually materialized when the selected one had no bytes. The mapping is
	// per run, so the plan and the asset table always agree on the id.
	substituted := make(map[string]string, len(intents))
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
		selectedID := strings.TrimSpace(intent.AssetID)
		publicID := selectedID
		if target, ok := substituted[selectedID]; ok {
			publicID = target
		}
		if _, ok := resolvedByID[publicID]; !ok {
			resolved, resolvedID, err := r.resolveOverlaySFXCue(ctx, source, pool, selectedID, runID)
			if err != nil {
				return plan, assets, err
			}
			publicID = resolvedID
			if publicID != selectedID {
				substituted[selectedID] = publicID
			}
			resolvedByID[publicID] = struct{}{}
			naturalDurationUS[publicID] = resolved.DurationUS
			if _, exists := known[publicID]; !exists {
				merged = append(merged, resolved)
				known[publicID] = struct{}{}
			}
		}
		layer, err := overlaySFXLayer(intent, naturalDurationUS[publicID], timeline.DurationUS-startUS)
		if err != nil {
			return plan, assets, err
		}
		layer.AssetID = publicID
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

// overlaySFXCueCandidateLimit bounds how many pool assets one dead cue probes.
// Each probe may reach the object store or Drive, so the substitution is
// deterministic but deliberately short.
const overlaySFXCueCandidateLimit = 8

// resolveOverlaySFXCue resolves the cue's selected asset and, when that asset
// cannot be materialized (no local bytes and no Drive source — the catalog and
// the published files disagree), substitutes the next deterministic candidate
// from the same selection pool. A run with images or entity cards keeps its
// accents instead of failing on one missing file; the substitution is logged
// with both ids so the catalog drift stays visible.
func (r *Runner) resolveOverlaySFXCue(ctx context.Context, source contract.AudioAssetSource, pool []string, assetID, runID string) (capabilityaudio.ResolvedAudioAsset, string, error) {
	var lastErr error
	for index, candidate := range overlaySFXCueCandidates(pool, assetID) {
		resolved, err := source.ResolveAudioAsset(ctx, capabilityaudio.CanonicalAssetID(candidate))
		if err == nil && strings.TrimSpace(resolved.Path) != "" {
			if candidate != assetID && r != nil && r.log != nil {
				r.log.Warn("overlay SFX asset is not materializable; substituted another pool cue",
					zap.String("run_id", runID),
					zap.String("selected_asset_id", assetID),
					zap.String("substituted_asset_id", candidate),
					zap.Int("candidate_index", index))
			}
			resolved.AssetID = candidate
			return resolved, candidate, nil
		}
		if err != nil {
			lastErr = err
			continue
		}
		lastErr = fmt.Errorf("audio asset %q resolved to an empty path", candidate)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("the selection pool is empty")
	}
	return capabilityaudio.ResolvedAudioAsset{}, assetID, fmt.Errorf("overlay SFX: no materializable cue for %q: %w", assetID, lastErr)
}

// overlaySFXCueCandidates lists the ids one dead cue may probe: the selected
// asset first, then the pool rotated by a digest of its id, so a retry of the
// same plan substitutes the same cue.
func overlaySFXCueCandidates(pool []string, assetID string) []string {
	candidates := make([]string, 0, overlaySFXCueCandidateLimit)
	seen := make(map[string]struct{}, overlaySFXCueCandidateLimit)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || len(candidates) >= overlaySFXCueCandidateLimit {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		candidates = append(candidates, id)
	}
	add(assetID)
	if len(pool) == 0 {
		return candidates
	}
	digest := digest.SHA256Sum([]byte(assetID))
	start := int(digest[0]) % len(pool)
	for offset := 0; offset < len(pool) && len(candidates) < overlaySFXCueCandidateLimit; offset++ {
		add(pool[(start+offset)%len(pool)])
	}
	return candidates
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
