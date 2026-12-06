package cliprender

// sound_effect.go owns the clip sound-effect contract: the indexed library
// the random pick draws from, the deterministic selection rule, and the
// normalisation that freezes a request's cue set before fingerprinting.
//
// The mix itself runs in the worker BEFORE the render (worker_sound_effect.go):
// the cues are baked into a derived source artifact, so the render boundary
// keeps copying the audio stream and every certification fact stays valid.
// That is deliberate — a post-render remux would invalidate the certified
// artifact and require a second certification pass.

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// indexedSoundEffectPool is the curated slice of the indexed SFX library the
// random pick draws from. Every entry is an indexed sound_effect media asset
// (verified through /api/media/search). The pool is explicit rather than a
// live query for two reasons: the pick must be deterministic across retries
// and cache lookups, and a random request must never depend on whichever rows
// a search happened to rank first at render time.
var indexedSoundEffectPool = []string{
	"1T7TJuqrwtvR3se1nlvY2k19lA5zAOODs", // whoosh clean fast swoosh
	"1NQyz3d5JPcLrA6NtM2TMIKdmlTKqepNg", // whoosh long cinematic
	"1rNnmb3if98M3aSpj2O9EtuvSNJ4AdSen", // whoosh cinematic wind deep
	"1hHMV6dc4yC2EsC5nTBg3mgqOtUAgw9t2", // whoosh arrow fast
	"1Fgr2jWQC1G6EHo-jhBAwjGtdcZo1PfaX", // whoosh zoom sweep
	"1joPGUccrhAxJq1-LyFNp27xDuCjPwZhK", // whoosh cinematic wind
	"1rZmroLS1ec9A7xswJvQl8HnRhZfFbT_L", // whoosh cutscene swishes
	"1P1CbjRkOjPXxZR9reAwijtP-W9wXY5kC", // whoosh jump swish
}

// IndexedSoundEffectPool returns a copy of the random-pick pool. Exported for
// tests and documentation tooling; callers cannot mutate the package pool.
func IndexedSoundEffectPool() []string {
	out := make([]string, len(indexedSoundEffectPool))
	copy(out, indexedSoundEffectPool)
	return out
}

// resolveSoundEffectRandom picks a pool entry deterministically from the
// request identity: the same source, cue index and cue parameters always
// select the same asset, so the request fingerprint (and therefore the cache
// key) never depends on wall-clock randomness.
func resolveSoundEffectRandom(sourceAssetID string, index int, spec SoundEffectSpec) string {
	seed := fmt.Sprintf("%s|%d|%d|%d|%.3f", sourceAssetID, index, spec.AtMS, spec.DurationMS, spec.GainDB)
	sum := digest.SHA256Sum([]byte(seed))
	return indexedSoundEffectPool[int(binary.BigEndian.Uint64(sum[:8])%uint64(len(indexedSoundEffectPool)))]
}

// normalizeSoundEffects applies the cue defaults and freezes an empty asset_id
// into its deterministic pick. Called from RenderRequest.Normalize after the
// source id is known.
func (r *RenderRequest) normalizeSoundEffects() {
	if r == nil || r.Audio == nil {
		return
	}
	for i := range r.Audio.SoundEffects {
		se := &r.Audio.SoundEffects[i]
		if se.DurationMS == 0 {
			se.DurationMS = DefaultSoundEffectMS
		}
		if se.AssetID == "" {
			se.AssetID = resolveSoundEffectRandom(r.SourceAssetID, i, *se)
		}
	}
}

// validateSoundEffectSpec validates one cue. Duration 0 is the documented
// default, so validation accepts it; Normalize promotes it before the plan.
func validateSoundEffectSpec(i int, se SoundEffectSpec) error {
	if se.AtMS < 0 {
		return fmt.Errorf("%w: audio.sound_effects[%d].at_ms must be >= 0 (got %d)", ErrInvalidRequest, i, se.AtMS)
	}
	if se.DurationMS < 0 || se.DurationMS > MaxSoundEffectMS {
		return fmt.Errorf("%w: audio.sound_effects[%d].duration_ms must be within (0,%d] (got %d)", ErrInvalidRequest, i, MaxSoundEffectMS, se.DurationMS)
	}
	if math.IsNaN(se.GainDB) || math.IsInf(se.GainDB, 0) {
		return fmt.Errorf("%w: audio.sound_effects[%d].gain_db must be finite", ErrInvalidRequest, i)
	}
	if se.GainDB < MinSoundEffectGainDB || se.GainDB > MaxSoundEffectGainDB {
		return fmt.Errorf("%w: audio.sound_effects[%d].gain_db must be within [%.0f,0] (got %.2f)", ErrInvalidRequest, i, MinSoundEffectGainDB, se.GainDB)
	}
	return nil
}
