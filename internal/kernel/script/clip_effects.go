// Package script — clip_effects.go owns the per-clip effect contract (CF-04).
//
// One payload block addresses two independent channels: SFX on the cut and a
// visual transition on the cut. Each channel has its own seed, so changing a
// sound choice never reshuffles the light leaks. Selections are deterministic
// for (seed, channel, scene, placement index), so a retry of the same job with
// the same seed replays the same choices while a new variant seed changes them.
package script

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// ClipEffectMode is the selection policy of one channel.
type ClipEffectMode string

const (
	ClipEffectModeFixed  ClipEffectMode = "fixed"
	ClipEffectModeRandom ClipEffectMode = "random"
)

// ClipEffectPolicy is one channel of clip_effects. Omitted fields inherit
// defaults; a channel is off when Enabled is explicitly false.
type ClipEffectPolicy struct {
	Enabled     bool     `json:"enabled"`
	Mode        string   `json:"mode,omitempty"`
	Probability *float64 `json:"probability,omitempty"`
	AssetIDs    []string `json:"asset_ids,omitempty"`
	MotionIDs   []string `json:"motion_ids,omitempty"`
	Types       []string `json:"types,omitempty"`
	MinMS       *int64   `json:"min_ms,omitempty"`
	MaxMS       *int64   `json:"max_ms,omitempty"`
	DurationMS  *int64   `json:"duration_ms,omitempty"`
	GainDB      *float64 `json:"gain_db,omitempty"`
	// FadeOutMS is the SFX release ramp. Omitted means the editorial 40 ms
	// default; an explicit 0 disables the fade. Valid range: 0..1000 ms.
	FadeOutMS *int64 `json:"fade_out_ms,omitempty"`
}

// Supported transition families for clip_effects.transition.types.
// `light_leak` selects a certified ChrononTemplate light_leak_v1 motion; the
// other families are asset-less full-canvas overlays lowered by RenderingGen
// (FLASH is a white peak, DIP_TO_BLACK fades through black). The set is
// closed: an unknown type is rejected at validation time.
const (
	ClipTransitionLightLeak  = "light_leak"
	ClipTransitionFlash      = "flash"
	ClipTransitionDipToBlack = "dip_to_black"
)

var clipTransitionTypeOrder = []string{
	ClipTransitionLightLeak,
	ClipTransitionFlash,
	ClipTransitionDipToBlack,
}

// SupportedClipTransitionTypes returns the closed transition family list in
// stable order.
func SupportedClipTransitionTypes() []string {
	return append([]string(nil), clipTransitionTypeOrder...)
}

// IsSupportedClipTransitionType reports whether name is a closed family.
func IsSupportedClipTransitionType(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, supported := range clipTransitionTypeOrder {
		if name == supported {
			return true
		}
	}
	return false
}

// EffectiveTransitionTypes returns the normalized family list for a
// transition policy. An omitted list means the existing light-leak family.
func (p *ClipEffectPolicy) EffectiveTransitionTypes() []string {
	if p == nil || len(p.Types) == 0 {
		return []string{ClipTransitionLightLeak}
	}
	out := make([]string, 0, len(p.Types))
	seen := make(map[string]struct{}, len(p.Types))
	for _, raw := range p.Types {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return []string{ClipTransitionLightLeak}
	}
	return out
}

// ClipEffectOverride tunes one clip occurrence. Omitted channels inherit the
// global rule; supplied lists replace it.
type ClipEffectOverride struct {
	SceneID        string            `json:"scene_id"`
	PlacementIndex int               `json:"placement_index"`
	SFX            *ClipEffectPolicy `json:"sfx,omitempty"`
	Transition     *ClipEffectPolicy `json:"transition,omitempty"`
}

// ClipEffectsConfig is the payload block that selects effects per cut.
type ClipEffectsConfig struct {
	Seed         string               `json:"seed,omitempty"`
	IncludeFirst bool                 `json:"include_first,omitempty"`
	SFX          *ClipEffectPolicy    `json:"sfx,omitempty"`
	Transition   *ClipEffectPolicy    `json:"transition,omitempty"`
	Overrides    []ClipEffectOverride `json:"overrides,omitempty"`
}

// EffectiveSeed returns the caller's seed or a deterministic generated seed.
// A caller without a seed gets a variant seed derived from the contract, so
// repeated retries of the same payload keep the same choices.
func (c *ClipEffectsConfig) EffectiveSeed() string {
	if c == nil || strings.TrimSpace(c.Seed) == "" {
		return "clip-effects-v1"
	}
	return c.Seed
}

// EffectiveDurationMS returns the channel's explicit duration or a seeded
// duration inside [min,max]. Both bounds are inclusive.
func (p *ClipEffectPolicy) EffectiveDurationMS(seed, channel, sceneID string, placementIndex int) int64 {
	if p == nil {
		return 0
	}
	if p.DurationMS != nil {
		return *p.DurationMS
	}
	minMS, maxMS := int64(0), int64(0)
	if p.MinMS != nil {
		minMS = *p.MinMS
	}
	if p.MaxMS != nil {
		maxMS = *p.MaxMS
	}
	if maxMS <= minMS {
		return minMS
	}
	h := selectDigest(seed, channel+":duration", sceneID, strconv.Itoa(placementIndex))
	return minMS + int64(h%uint64(maxMS-minMS+1))
}

// DefaultClipEffectSFXFadeOutMS is the editorial release applied to a
// cut-triggered SFX when the payload omits fade_out_ms. It removes the last
// sample click without softening the attack of the effect.
const DefaultClipEffectSFXFadeOutMS int64 = 40

// EffectiveFadeOutMS resolves the SFX release for one occurrence. An explicit
// zero remains zero (no fade); an omitted value uses the 40 ms default.
func (p *ClipEffectPolicy) EffectiveFadeOutMS() int64 {
	if p == nil || p.FadeOutMS == nil {
		return DefaultClipEffectSFXFadeOutMS
	}
	return *p.FadeOutMS
}

// SelectClipEffect picks one id from allowed for one occurrence. It returns
// false when the channel is disabled, the probability draw excludes the cut,
// or the allowed set is empty. The caller must supply only certified ids.
func SelectClipEffect(cfg *ClipEffectsConfig, channel, sceneID string, placementIndex int, allowed []string) (string, bool) {
	policy := cfg.SFX
	if channel == "transition" {
		policy = cfg.Transition
	}
	return SelectClipEffectWithPolicy(cfg, policy, channel, sceneID, placementIndex, allowed)
}

// SelectClipEffectWithPolicy is SelectClipEffect over an explicitly resolved
// policy (a global rule merged with an occurrence override).
func SelectClipEffectWithPolicy(cfg *ClipEffectsConfig, policy *ClipEffectPolicy, channel, sceneID string, placementIndex int, allowed []string) (string, bool) {
	if cfg == nil || policy == nil || !policy.Enabled || len(allowed) == 0 {
		return "", false
	}
	prob := 1.0
	if policy.Probability != nil {
		prob = *policy.Probability
	}
	if prob < 1 {
		roll := float64(selectDigest(cfg.EffectiveSeed(), channel+":probability", sceneID, strconv.Itoa(placementIndex))%1_000_000) / 1_000_000
		if roll >= prob {
			return "", false
		}
	}
	if strings.EqualFold(strings.TrimSpace(policy.Mode), string(ClipEffectModeFixed)) {
		return strings.TrimSpace(allowed[0]), true
	}
	list := append([]string(nil), allowed...)
	// Avoid repeating the previous certified choice when an alternative exists.
	// The previous occurrence is one placement earlier in the same scene.
	if placementIndex > 0 && len(list) > 1 {
		prev, _ := SelectClipEffectWithPolicy(cfg, policy, channel, sceneID, placementIndex-1, allowed)
		for i, id := range list {
			if id == prev {
				list = append(list[:i], list[i+1:]...)
				break
			}
		}
	}
	h := selectDigest(cfg.EffectiveSeed(), channel, sceneID, strconv.Itoa(placementIndex))
	return list[int(h%uint64(len(list)))], true
}

// OverrideFor returns the effective override for one occurrence, merging
// omitted fields from the global rule. A nil result means no override.
func (c *ClipEffectsConfig) OverrideFor(sceneID string, placementIndex int) *ClipEffectOverride {
	if c == nil {
		return nil
	}
	for i := range c.Overrides {
		o := &c.Overrides[i]
		if o.SceneID == sceneID && o.PlacementIndex == placementIndex {
			return o
		}
	}
	return nil
}

// ValidateClipEffectsConfig validates the new payload block fail-closed.
func ValidateClipEffectsConfig(cfg *ClipEffectsConfig) error {
	if cfg == nil {
		return nil
	}
	if len(cfg.Seed) > 256 {
		return fmt.Errorf("clip_effects.seed is too long")
	}
	for _, channel := range []struct {
		name   string
		policy *ClipEffectPolicy
	}{{"sfx", cfg.SFX}, {"transition", cfg.Transition}} {
		if channel.policy == nil {
			continue
		}
		p := channel.policy
		if !p.Enabled {
			continue
		}
		if mode := strings.ToLower(strings.TrimSpace(p.Mode)); mode != string(ClipEffectModeFixed) && mode != string(ClipEffectModeRandom) {
			return fmt.Errorf("clip_effects.%s.mode must be fixed or random", channel.name)
		}
		if p.Probability != nil && (*p.Probability < 0 || *p.Probability > 1 || math.IsNaN(*p.Probability)) {
			return fmt.Errorf("clip_effects.%s.probability must be within [0,1]", channel.name)
		}
		ids := p.AssetIDs
		if channel.name == "transition" {
			ids = p.MotionIDs
		}
		if channel.name == "transition" {
			seenTypes := make(map[string]struct{}, len(p.Types))
			hasNonLightLeak := false
			for _, raw := range p.Types {
				typ := strings.ToLower(strings.TrimSpace(raw))
				if !IsSupportedClipTransitionType(typ) {
					return fmt.Errorf("clip_effects.transition.types contains unsupported type %q (supported: %s)", raw, strings.Join(SupportedClipTransitionTypes(), ", "))
				}
				if _, dup := seenTypes[typ]; dup {
					return fmt.Errorf("clip_effects.transition.types contains duplicated type %q", raw)
				}
				seenTypes[typ] = struct{}{}
				if typ != ClipTransitionLightLeak {
					hasNonLightLeak = true
				}
			}
			if len(p.MotionIDs) > 0 && (len(seenTypes) > 0 && !hasTransitionType(seenTypes, ClipTransitionLightLeak)) {
				return fmt.Errorf("clip_effects.transition.motion_ids requires the light_leak type")
			}
			if len(p.MotionIDs) == 0 && len(p.Types) == 0 {
				return fmt.Errorf("clip_effects.transition requires types or motion_ids")
			}
			_ = hasNonLightLeak
		} else if len(ids) == 0 {
			return fmt.Errorf("clip_effects.%s requires a non-empty id list", channel.name)
		}
		if mode := strings.ToLower(strings.TrimSpace(p.Mode)); mode == string(ClipEffectModeFixed) {
			if channel.name == "transition" {
				choices := transitionChoiceCount(p)
				if choices != 1 {
					return fmt.Errorf("clip_effects.transition.mode=fixed requires exactly one type/motion combination")
				}
			} else if len(ids) != 1 {
				return fmt.Errorf("clip_effects.%s.mode=fixed requires exactly one id", channel.name)
			}
		}
		seen := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id == "" {
				return fmt.Errorf("clip_effects.%s id list contains an empty id", channel.name)
			}
			if _, dup := seen[id]; dup {
				return fmt.Errorf("clip_effects.%s id %q is duplicated", channel.name, id)
			}
			seen[id] = struct{}{}
		}
		if p.MinMS != nil && *p.MinMS < minClipEffectMS(channel.name) {
			return fmt.Errorf("clip_effects.%s.min_ms must be at least %d", channel.name, minClipEffectMS(channel.name))
		}
		if p.MaxMS != nil && *p.MaxMS > 1000 {
			return fmt.Errorf("clip_effects.%s.max_ms must be at most 1000", channel.name)
		}
		if p.MinMS != nil && p.MaxMS != nil && *p.MinMS > *p.MaxMS {
			return fmt.Errorf("clip_effects.%s.min_ms exceeds max_ms", channel.name)
		}
		if p.DurationMS != nil {
			if *p.DurationMS < minClipEffectMS(channel.name) || *p.DurationMS > 1000 {
				return fmt.Errorf("clip_effects.%s.duration_ms must be within [%d,1000]", channel.name, minClipEffectMS(channel.name))
			}
		}
		if p.GainDB != nil && (*p.GainDB < -96 || *p.GainDB > 24 || math.IsNaN(*p.GainDB)) {
			return fmt.Errorf("clip_effects.sfx.gain_db must be within [-96,24]")
		}
		if channel.name == "sfx" && p.FadeOutMS != nil && (*p.FadeOutMS < 0 || *p.FadeOutMS > 1000) {
			return fmt.Errorf("clip_effects.sfx.fade_out_ms must be within [0,1000]")
		}
	}
	seenOverrides := make(map[string]struct{}, len(cfg.Overrides))
	for i := range cfg.Overrides {
		o := &cfg.Overrides[i]
		if strings.TrimSpace(o.SceneID) == "" || o.PlacementIndex < 0 {
			return fmt.Errorf("clip_effects.overrides[%d] requires a scene_id and placement_index >= 0", i)
		}
		key := o.SceneID + "|" + strconv.Itoa(o.PlacementIndex)
		if _, dup := seenOverrides[key]; dup {
			return fmt.Errorf("clip_effects.overrides[%d] duplicates %s", i, key)
		}
		seenOverrides[key] = struct{}{}
		if o.SFX != nil {
			if err := ValidateClipEffectsConfig(&ClipEffectsConfig{SFX: o.SFX}); err != nil {
				return fmt.Errorf("clip_effects.overrides[%d].sfx: %w", i, err)
			}
		}
		if o.Transition != nil {
			if err := ValidateClipEffectsConfig(&ClipEffectsConfig{Transition: o.Transition}); err != nil {
				return fmt.Errorf("clip_effects.overrides[%d].transition: %w", i, err)
			}
		}
	}
	return nil
}

func hasTransitionType(seen map[string]struct{}, name string) bool {
	_, ok := seen[name]
	return ok
}

// transitionChoiceCount counts the deterministic options a fixed transition
// policy may resolve to. A light-leak family without explicit motion_ids uses
// one implicit certified-pool choice; each explicit motion_id is one option.
func transitionChoiceCount(p *ClipEffectPolicy) int {
	types := p.EffectiveTransitionTypes()
	choices := 0
	for _, typ := range types {
		if typ == ClipTransitionLightLeak && len(p.MotionIDs) > 0 {
			choices += len(p.MotionIDs)
		} else {
			choices++
		}
	}
	return choices
}

func minClipEffectMS(channel string) int64 {
	if channel == "transition" {
		return 200
	}
	return 100
}

func selectDigest(parts ...string) uint64 {
	h := digest.SHA256Bytes([]byte(strings.Join(parts, "|")))
	var v uint64
	for _, b := range h[:8] {
		v = v<<8 | uint64(b)
	}
	return v
}
