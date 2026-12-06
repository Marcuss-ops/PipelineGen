package script

import (
	"strings"
	"testing"
)

func overlayStyleItemWithCue(durationMS int64) GenerationItemV2 {
	duration := durationMS
	return GenerationItemV2{
		ID: "overlay-style-ingress",
		OverlayStyle: &OverlayStyleSpec{
			TransitionIn: &OverlayTransitionSpec{
				Preset:      "fade_in",
				SoundEffect: &OverlayImageSoundEffect{AssetID: "whoosh1", DurationMS: &duration},
			},
		},
	}
}

func TestValidateEnvelopeOverlaysEnforcesEntranceCueCap(t *testing.T) {
	if err := validateEnvelopeOverlays(&GenerationItemV2{ID: "unstyled"}, "item"); err != nil {
		t.Fatalf("an item without overlay_style must stay valid: %v", err)
	}
	atCap := overlayStyleItemWithCue(MaxEntranceSFXDurationMS)
	if err := validateEnvelopeOverlays(&atCap, "item"); err != nil {
		t.Fatalf("entrance cue at the %d ms cap rejected: %v", MaxEntranceSFXDurationMS, err)
	}
	overCap := overlayStyleItemWithCue(MaxEntranceSFXDurationMS + 1)
	err := validateEnvelopeOverlays(&overCap, "item")
	if err == nil || !strings.Contains(err.Error(), "duration_ms") {
		t.Fatalf("over-cap entrance cue error = %v, want a duration_ms violation", err)
	}
}
