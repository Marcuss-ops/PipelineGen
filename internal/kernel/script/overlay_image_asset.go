package script

import (
	"fmt"
	"math"
	"strings"
)

// OverlayImageAsset binds a preselected, locally available still to one scene
// for the overlay planner. It is intentionally separate from video stock
// bindings and provider media selection.
type OverlayImageAsset struct {
	SceneID   string `json:"scene_id"`
	AssetID   string `json:"asset_id"`
	LocalPath string `json:"local_path"`
	SHA256    string `json:"sha256"`
	MIMEType  string `json:"mime_type,omitempty"`
	// SoundEffect optionally pins one explicit cue to the image this pin
	// produces for its scene. It replaces the deterministic random cue for
	// that image while leaving every other image on random selection. The
	// asset_id is resolved by the same audio resolver audio.sound_effects
	// uses, so a payload never carries a filesystem path.
	SoundEffect *OverlayImageSoundEffect `json:"sound_effect,omitempty"`
	// Style optionally overrides the run-level overlay_style.image for the
	// item this pin produces. It is the same published image style block
	// (border, shadow, glow, effects, grid, backdrop), and every field the
	// pin leaves unset keeps the run-level value: a pin names only what is
	// different about its own photo.
	Style *OverlayImageStyleSpec `json:"style,omitempty"`
}

// OverlayImageSoundEffect is the per-image cue declaration. DurationMS is
// optional: omitted keeps the editorial cue length (OverlaySFXCueDurationMS,
// 300 ms); an explicit value is capped at MaxEntranceSFXDurationMS (300 ms)
// at ingress, and a value longer than the image's visible window is clamped
// by the projection.
type OverlayImageSoundEffect struct {
	AssetID    string   `json:"asset_id" yaml:"asset_id"`
	GainDB     *float64 `json:"gain_db,omitempty" yaml:"gain_db,omitempty"`
	DurationMS *int64   `json:"duration_ms,omitempty" yaml:"duration_ms,omitempty"`
	// SourceInMS skips the leading part of the effect. Some indexed whooshes
	// have a slow attack (whoosh1 reaches 10% of its peak only at ~310 ms), so
	// a short entrance cue that starts at 0 plays only the silent ramp and is
	// inaudible. Naming the trim makes the cue start inside the audible body.
	// Zero (the default) plays the source from its beginning.
	SourceInMS *int64 `json:"source_in_ms,omitempty" yaml:"source_in_ms,omitempty"`
}

// Validate checks the cue before it reaches the audio asset resolver. The
// renderer repeats these bounds at its own trust boundary.
func (s *OverlayImageSoundEffect) Validate() error {
	if s == nil {
		return nil
	}
	if strings.TrimSpace(s.AssetID) == "" {
		return fmt.Errorf("sound_effect.asset_id is required")
	}
	if s.GainDB != nil {
		if math.IsNaN(*s.GainDB) || math.IsInf(*s.GainDB, 0) || *s.GainDB < -96 || *s.GainDB > 24 {
			return fmt.Errorf("sound_effect.gain_db must be between -96 and 24")
		}
	}
	if s.DurationMS != nil && (*s.DurationMS <= 0 || *s.DurationMS > MaxEntranceSFXDurationMS) {
		return fmt.Errorf("sound_effect.duration_ms must be greater than 0 and at most %d", MaxEntranceSFXDurationMS)
	}
	if s.SourceInMS != nil && *s.SourceInMS < 0 {
		return fmt.Errorf("sound_effect.source_in_ms must be >= 0")
	}
	return nil
}
