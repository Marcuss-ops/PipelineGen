// Package script — audio_intent_validation.go performs the structural
// validation of the wire-level audio intent block (audio.mix_policy /
// background_music / sound_effects) during GenerationEnvelopeV2.Validate.
//
// These checks are payload-level (structural shape only): timeline-aware
// facts (windows within the canonical timeline, scene existence) are
// validated by the intent resolvers at compile time, where the timeline
// is known.
package script

import (
	"fmt"
	"strings"
)

// Editorial gain range accepted for audio intents. Zero means unity /
// "use the default" and is exempt from the range check. The ducked gain
// must never raise the layer (ducking lowers it), so its ceiling is 0 dB.
const (
	AudioGainMinDB = -60.0
	AudioGainMaxDB = 6.0
)

// validateAudioIntentBlock returns a list of structural violations found
// in the item's audio intent block. An empty list means the block is
// structurally valid. The canonical location is the top-level
// item.Audio config; the legacy nested output.audio shape is not part of
// the intent contract.
func validateAudioIntentBlock(item GenerationItemV2, ref string) []string {
	cfg := item.Audio
	var details []string
	if mode := strings.ToLower(strings.TrimSpace(cfg.OverlaySFX)); mode != "" && mode != "on" && mode != "off" {
		details = append(details, ref+": audio.overlay_sfx must be on or off")
	}
	details = append(details, validateTypingSound(cfg, OverlaySFXGloballyDisabled(cfg), ref)...)
	if OverlaySFXGloballyDisabled(cfg) {
		for group, policy := range cfg.OverlayGroupSFX {
			if policy.Mode != "none" {
				details = append(details, ref+": audio.overlay_group_sfx."+group+" cannot enable cues while audio.overlay_sfx is off")
			}
		}
		if cfg.RandomSFXOnImageOverlay || cfg.RandomSFXOnPhraseOverlay {
			details = append(details, ref+": random overlay SFX flags conflict with audio.overlay_sfx=off")
		}
		for _, pin := range item.OverlayImages {
			if pin.SoundEffect != nil {
				details = append(details, ref+": overlay_images sound_effect conflicts with audio.overlay_sfx=off")
				break
			}
		}
		if style := item.OverlayStyle; style != nil {
			if (style.TransitionIn != nil && style.TransitionIn.SoundEffect != nil) || (style.TransitionOut != nil && style.TransitionOut.SoundEffect != nil) {
				details = append(details, ref+": overlay_style transition sound_effect conflicts with audio.overlay_sfx=off")
			}
		}
	}
	details = append(details, validateOverlayGroupSFX(cfg.OverlayGroupSFX, ref)...)

	if raw := strings.TrimSpace(string(cfg.MixPolicy)); raw != "" && cfg.MixPolicy.Normalize() == "" {
		details = append(details, ref+": unsupported audio.mix_policy "+raw)
	}

	for i, b := range cfg.BackgroundMusic {
		prefix := fmt.Sprintf("%s: audio.background_music[%d]", ref, i)
		if strings.TrimSpace(b.AssetID) == "" {
			details = append(details, prefix+": asset_id is required")
		}
		if b.StartMS < 0 {
			details = append(details, prefix+": start_ms must be >= 0")
		}
		if !b.End.IsVideoEnd() {
			if b.End.Ms < 0 {
				details = append(details, prefix+": end must be >= 0")
			} else if b.End.Ms <= b.StartMS {
				details = append(details, prefix+": end must be after start_ms")
			}
		}
		// Timeline coherence: when the item declares a target duration
		// (script_params.duration, seconds), the BGM window must stay inside
		// it. "video_end" is always coherent (it means "whatever the final
		// timeline is"); an explicit numeric end must not run past the
		// declared timeline. The authoritative check against the real
		// CanonicalTimeline still happens at compile time (the resolver
		// fails closed when the window exceeds the actual timeline) — this
		// is the early payload-level signal.
		if timelineMS := int64(item.ScriptParams.Duration) * 1000; timelineMS > 0 {
			if b.StartMS >= timelineMS {
				details = append(details, fmt.Sprintf("%s: start_ms must be before the %dms declared timeline", prefix, timelineMS))
			}
			if !b.End.IsVideoEnd() && b.End.Ms > timelineMS {
				details = append(details, fmt.Sprintf("%s: end must not exceed the %dms declared timeline", prefix, timelineMS))
			}
		}
		if b.GainDB != 0 && (b.GainDB < AudioGainMinDB || b.GainDB > AudioGainMaxDB) {
			details = append(details, fmt.Sprintf("%s: gain_db must be within [%.0f, %.0f] dB", prefix, AudioGainMinDB, AudioGainMaxDB))
		}
		if b.FadeInMS < 0 || b.FadeOutMS < 0 {
			details = append(details, prefix+": fade_in_ms and fade_out_ms must be >= 0")
		}
		if b.DuckUnderVoiceover {
			if b.DuckGainDB != 0 && (b.DuckGainDB < AudioGainMinDB || b.DuckGainDB > 0) {
				details = append(details, fmt.Sprintf("%s: duck_gain_db must be within [%.0f, 0] dB", prefix, AudioGainMinDB))
			}
			if b.DuckAttackMS < 0 || b.DuckReleaseMS < 0 {
				details = append(details, prefix+": duck_attack_ms and duck_release_ms must be >= 0")
			}
		}
	}

	declaredClips := declaredClipIDsForSFX(item)
	seenClipCues := make(map[string]struct{}, len(cfg.ClipStartSoundEffects))
	for i, cue := range cfg.ClipStartSoundEffects {
		prefix := fmt.Sprintf("%s: audio.clip_start_sound_effects[%d]", ref, i)
		if err := cue.Validate(); err != nil {
			details = append(details, prefix+": "+err.Error())
		}
		clipID := strings.TrimSpace(cue.ClipID)
		if clipID == "" {
			continue
		}
		if _, ok := declaredClips[clipID]; !ok {
			details = append(details, prefix+": clip_id "+clipID+" is not declared in source/segments/intro/outro")
		}
		if _, duplicate := seenClipCues[clipID]; duplicate {
			details = append(details, prefix+": duplicate clip_id "+clipID)
			continue
		}
		seenClipCues[clipID] = struct{}{}
	}

	for i, s := range cfg.SoundEffects {
		prefix := fmt.Sprintf("%s: audio.sound_effects[%d]", ref, i)
		if strings.TrimSpace(s.AssetID) == "" {
			details = append(details, prefix+": asset_id is required")
		}
		if s.AtMS < 0 {
			details = append(details, prefix+": at_ms must be >= 0")
		}
		if s.SceneID != "" && s.AtMS != 0 {
			details = append(details, prefix+": at_ms and scene_id are mutually exclusive")
		}
		if s.SceneID == "" && strings.TrimSpace(string(s.Anchor)) != "" {
			details = append(details, prefix+": anchor requires scene_id")
		}
		if s.SceneID == "" && s.OffsetMS != 0 {
			details = append(details, prefix+": offset_ms requires scene_id")
		}
		if _, err := s.Anchor.Normalize(); err != nil {
			details = append(details, prefix+": "+err.Error())
		}
		if s.SourceInMS < 0 || s.DurationMS < 0 {
			details = append(details, prefix+": source_in_ms and duration_ms must be >= 0")
		}
		if s.GainDB != 0 && (s.GainDB < AudioGainMinDB || s.GainDB > AudioGainMaxDB) {
			details = append(details, fmt.Sprintf("%s: gain_db must be within [%.0f, %.0f] dB", prefix, AudioGainMinDB, AudioGainMaxDB))
		}
	}

	return details
}

// OverlaySFXGloballyDisabled is the single YES/NO decision shared by ingress
// validation and the audio projection. Omitted means on, so existing payloads
// keep every cue they already produced.
func OverlaySFXGloballyDisabled(cfg AudioOutputConfig) bool {
	return strings.EqualFold(strings.TrimSpace(cfg.OverlaySFX), "off")
}

// validateTypingSound keeps the reveal-lane policy explicit: auto may skip
// when the typing family is not indexed, fixed must fail before the job.
func validateTypingSound(cfg AudioOutputConfig, overlayOff bool, ref string) []string {
	mode := strings.ToLower(strings.TrimSpace(cfg.TypingSound))
	if mode == "" {
		if strings.TrimSpace(cfg.TypingSoundAssetID) != "" || cfg.TypingSoundGainDB != nil || cfg.TypingSoundMinGapMS != 0 || cfg.TypingSoundMaxTicksSec != 0 {
			return []string{ref + ": typing_sound options require typing_sound off|auto|fixed"}
		}
		return nil
	}
	if mode != "off" && mode != "auto" && mode != "fixed" {
		return []string{ref + ": typing_sound must be off, auto, or fixed"}
	}
	if mode == "off" && (strings.TrimSpace(cfg.TypingSoundAssetID) != "" || cfg.TypingSoundGainDB != nil || cfg.TypingSoundMinGapMS != 0 || cfg.TypingSoundMaxTicksSec != 0) {
		return []string{ref + ": typing_sound=off does not accept typing options"}
	}
	if overlayOff && mode != "off" {
		return []string{ref + ": typing_sound conflicts with audio.overlay_sfx=off"}
	}
	if mode == "fixed" && strings.TrimSpace(cfg.TypingSoundAssetID) == "" {
		return []string{ref + ": typing_sound=fixed requires typing_sound_asset_id"}
	}
	if cfg.TypingSoundGainDB != nil && (*cfg.TypingSoundGainDB < AudioGainMinDB || *cfg.TypingSoundGainDB > AudioGainMaxDB) {
		return []string{ref + ": typing_sound_gain_db is out of range"}
	}
	if cfg.TypingSoundMinGapMS < 0 || cfg.TypingSoundMinGapMS > 1_000 {
		return []string{ref + ": typing_sound_min_gap_ms must be within [0,1000]"}
	}
	if cfg.TypingSoundMaxTicksSec < 0 || cfg.TypingSoundMaxTicksSec > 60 {
		return []string{ref + ": typing_sound_max_ticks_per_second must be within [0,60]"}
	}
	return nil
}

func validateOverlayGroupSFX(policies map[string]GroupSFXPolicy, ref string) []string {
	if len(policies) == 0 {
		return nil
	}
	var details []string
	for group, policy := range policies {
		prefix := ref + ": audio.overlay_group_sfx." + group
		// ONE vocabulary: the groups the projection emits and the keys this
		// validator accepts are the same list (sfx_vocabulary.go).
		if !IsKnownSFXGroup(group) {
			details = append(details, prefix+": unsupported group (allowed: "+SFXGroupList()+")")
			continue
		}
		switch policy.Mode {
		case "none":
			if strings.TrimSpace(policy.AssetID) != "" || strings.TrimSpace(policy.Family) != "" || policy.GainDB != nil || policy.DurationMS != nil {
				details = append(details, prefix+": mode none does not accept asset_id, family, gain_db, or duration_ms")
			}
		case "random":
			if strings.TrimSpace(policy.AssetID) != "" {
				details = append(details, prefix+": asset_id is only valid with mode fixed")
			}
			if family := strings.ToLower(strings.TrimSpace(policy.Family)); family != "" {
				if !IsKnownSFXFamily(family) {
					details = append(details, prefix+": family must be "+SFXFamilyList())
				}
			}
		case "fixed":
			if strings.TrimSpace(policy.AssetID) == "" {
				details = append(details, prefix+": asset_id is required with mode fixed")
			}
			if strings.TrimSpace(policy.Family) != "" {
				details = append(details, prefix+": family is only valid with mode random")
			}
		default:
			details = append(details, prefix+": mode must be none, random, or fixed")
		}
		if policy.GainDB != nil && (*policy.GainDB < AudioGainMinDB || *policy.GainDB > AudioGainMaxDB) {
			details = append(details, fmt.Sprintf("%s: gain_db must be within [%.0f, %.0f] dB", prefix, AudioGainMinDB, AudioGainMaxDB))
		}
		if policy.DurationMS != nil && (*policy.DurationMS <= 0 || *policy.DurationMS > MaxEntranceSFXDurationMS) {
			details = append(details, fmt.Sprintf("%s: duration_ms must be greater than 0 and at most %d", prefix, MaxEntranceSFXDurationMS))
		}
	}
	return details
}

// declaredClipIDsForSFX is the set of clips this item actually binds. A cue
// for any other id is rejected at ingress instead of becoming a cue that can
// never fire on the canonical timeline.
func declaredClipIDsForSFX(item GenerationItemV2) map[string]struct{} {
	declared := make(map[string]struct{})
	for _, id := range CollectRequestedClipIDs(item.Source, item.ScriptParams.Segments) {
		if id = strings.TrimSpace(id); id != "" {
			declared[id] = struct{}{}
		}
	}
	for _, section := range []*FixedSection{item.Intro, item.Outro} {
		if section == nil {
			continue
		}
		for _, id := range section.NormalizedClipIDs() {
			declared[id] = struct{}{}
		}
	}
	return declared
}
