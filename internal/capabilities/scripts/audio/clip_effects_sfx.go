package audio

import (
	"fmt"
	"sort"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ClipEffectsSFXIntents resolves the clip_effects.sfx channel over the real
// cut windows. The selection pool is the certified catalog projection: a
// payload ID outside it is an error, never a silent fallback to an unrelated
// effect (CF-04). The effective duration is adaptive: it never crosses the
// next cut or the timeline end and always stays within the 100..1000ms window.
func ClipEffectsSFXIntents(windows []ClipStartWindow, cfg *scriptpkg.ClipEffectsConfig, pool []string, excludedClipIDs []string) ([]scriptpkg.SoundEffectIntent, error) {
	if cfg == nil || cfg.SFX == nil || !cfg.SFX.Enabled {
		return nil, nil
	}
	allowed := intersectCertifiedIDs(cfg.SFX.AssetIDs, pool)
	if len(allowed) == 0 {
		return nil, fmt.Errorf("clip_effects.sfx: none of the requested asset_ids is in the certified SFX catalog")
	}
	excluded := make(map[string]struct{}, len(excludedClipIDs))
	for _, id := range excludedClipIDs {
		if id = strings.TrimSpace(id); id != "" {
			excluded[id] = struct{}{}
		}
	}
	ordered := append([]ClipStartWindow(nil), windows...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].StartUS < ordered[j].StartUS })
	intents := make([]scriptpkg.SoundEffectIntent, 0, len(ordered))
	for _, w := range ordered {
		if w.Freeze || strings.TrimSpace(w.AssetID) == "" {
			continue
		}
		if _, skip := excluded[strings.TrimSpace(w.AssetID)]; skip {
			continue
		}
		policy := effectiveSFXPolicy(cfg, w)
		if policy == nil || !policy.Enabled {
			continue
		}
		channelAllowed := allowed
		if len(policy.AssetIDs) > 0 {
			channelAllowed = intersectCertifiedIDs(policy.AssetIDs, pool)
		}
		assetID, selected := scriptpkg.SelectClipEffectWithPolicy(cfg, policy, "sfx", w.SceneID, w.PlacementIndex, channelAllowed)
		if !selected {
			continue
		}
		atMS := usToSFXMS(w.StartUS)
		durationMS := policy.EffectiveDurationMS(cfg.EffectiveSeed(), "sfx", w.SceneID, w.PlacementIndex)
		if durationMS < 100 {
			durationMS = 100
		}
		if durationMS > 1000 {
			durationMS = 1000
		}
		// Adaptive duration from the QUANTIZED start: the cue ends on or before
		// the next real cut and the timeline end.
		quantStartUS := atMS * 1000
		availableMS := (w.EndUS - quantStartUS) / 1000
		if availableMS <= 0 {
			continue
		}
		if durationMS > availableMS {
			durationMS = availableMS
		}
		gain := scriptpkg.DefaultClipStartSFXGainDB
		if policy.GainDB != nil {
			gain = *policy.GainDB
		}
		sourceInMS, durationMS := clipEffectSourceWindow(assetID, durationMS)
		if durationMS <= 0 {
			continue
		}
		fadeMS := policy.EffectiveFadeOutMS()
		if fadeMS > durationMS/3 {
			fadeMS = durationMS / 3 // never swallow most of a short cue
		}
		intent := scriptpkg.SoundEffectIntent{
			AssetID: assetID, AtMS: atMS, DurationMS: durationMS, GainDB: gain,
			FadeOutMS: fadeMS, SourceInMS: sourceInMS,
		}
		intents = append(intents, intent)
	}
	return intents, nil
}

// clipEffectSourceWindow skips the silent lead-in of catalog assets whose
// first audible transient starts later, and clamps the requested window to the
// material that remains. Without this a short random window would play only
// pre-roll silence and fail the decoded audibility gate, or overrun the file.
// clipEffectSourceMeta is the verified metadata of one catalog source file.
// It replaces the historical hard-coded literals inside clipEffectSourceWindow
// and can be refreshed from probed asset metadata before selection.
type clipEffectSourceMeta struct {
	SourceDurationMS int64
	AttackSkipMS     int64
}

var clipEffectSourceMetadata = map[string]clipEffectSourceMeta{
	"1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe": {SourceDurationMS: 383, AttackSkipMS: 40},
	"1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI": {SourceDurationMS: 938, AttackSkipMS: 90},
	"1Xxsi56Zb11BIf8kcmsxGwWe11jmSYGUq": {SourceDurationMS: 938, AttackSkipMS: 90},
}

func clipEffectSourceWindow(assetID string, durationMS int64) (int64, int64) {
	meta, ok := clipEffectSourceMetadata[strings.TrimSpace(assetID)]
	if !ok {
		meta.AttackSkipMS = clipStartAttackSkipMS(assetID, durationMS)
	}
	if durationMS <= 0 {
		return 0, 0
	}
	if meta.SourceDurationMS > 0 {
		if meta.AttackSkipMS >= meta.SourceDurationMS {
			return 0, 0
		}
		if durationMS > meta.SourceDurationMS {
			durationMS = meta.SourceDurationMS
		}
	}
	if meta.AttackSkipMS > 0 {
		remaining := durationMS
		if meta.SourceDurationMS > 0 {
			max := meta.SourceDurationMS - meta.AttackSkipMS
			if max <= 0 {
				return 0, 0
			}
			if remaining > max {
				remaining = max
			}
		}
		return meta.AttackSkipMS, remaining
	}
	if meta.SourceDurationMS > 0 && durationMS > meta.SourceDurationMS {
		durationMS = meta.SourceDurationMS
	}
	return 0, durationMS
}

func intersectCertifiedIDs(requested, certified []string) []string {
	set := make(map[string]struct{}, len(certified))
	for _, id := range certified {
		id = strings.TrimSpace(id)
		if id != "" {
			set[id] = struct{}{}
		}
	}
	out := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, id := range requested {
		id = strings.TrimSpace(id)
		if _, ok := set[id]; !ok || id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// effectiveSFXPolicy merges an override with the global channel rule. List
// fields in the override replace the global list; scalar fields inherit.
func effectiveSFXPolicy(cfg *scriptpkg.ClipEffectsConfig, w ClipStartWindow) *scriptpkg.ClipEffectPolicy {
	global := cfg.SFX
	override := cfg.OverrideFor(w.SceneID, w.PlacementIndex)
	if override == nil || override.SFX == nil {
		return global
	}
	merged := *override.SFX
	if merged.Mode == "" {
		merged.Mode = global.Mode
	}
	if merged.Probability == nil {
		merged.Probability = global.Probability
	}
	if merged.GainDB == nil {
		merged.GainDB = global.GainDB
	}
	if merged.MinMS == nil {
		merged.MinMS = global.MinMS
	}
	if merged.MaxMS == nil {
		merged.MaxMS = global.MaxMS
	}
	if merged.DurationMS == nil {
		merged.DurationMS = global.DurationMS
	}
	if len(merged.AssetIDs) == 0 {
		merged.AssetIDs = global.AssetIDs
	}
	return &merged
}
