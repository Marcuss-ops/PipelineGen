package script

import (
	"strings"
	"testing"
)

func TestOverlayStyleTransitionSpecValidation(t *testing.T) {
	valid := &OverlayStyleSpec{
		TransitionIn: &OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 12,
			SoundEffect: &OverlayImageSoundEffect{AssetID: "whoosh1"},
		},
		TransitionOut: &OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 8},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid transitions rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*OverlayStyleSpec)
		want   string
	}{
		{"out needs a preset", func(s *OverlayStyleSpec) {
			s.TransitionOut = &OverlayTransitionSpec{DurationFrames: 8}
		}, "transition_out.preset"},
		{"in needs a preset", func(s *OverlayStyleSpec) {
			s.TransitionIn = &OverlayTransitionSpec{DurationFrames: 8}
		}, "transition_in.preset"},
		{"window is bounded", func(s *OverlayStyleSpec) {
			s.TransitionOut = &OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 241}
		}, "duration_frames"},
		{"negative window", func(s *OverlayStyleSpec) {
			s.TransitionIn = &OverlayTransitionSpec{Preset: "fade_in", DurationFrames: -1}
		}, "duration_frames"},
		{"sfx needs an asset", func(s *OverlayStyleSpec) {
			s.TransitionIn.SoundEffect = &OverlayImageSoundEffect{}
		}, "asset_id is required"},
		{"sfx gain is bounded", func(s *OverlayStyleSpec) {
			gain := 25.0
			s.TransitionOut.SoundEffect = &OverlayImageSoundEffect{AssetID: "whop1", GainDB: &gain}
		}, "gain_db"},
		{"sfx duration is capped at the entrance window", func(s *OverlayStyleSpec) {
			duration := MaxEntranceSFXDurationMS + 1
			s.TransitionIn.SoundEffect = &OverlayImageSoundEffect{AssetID: "whoosh1", DurationMS: &duration}
		}, "duration_ms"},
		{"sfx source trim cannot be negative", func(s *OverlayStyleSpec) {
			trim := int64(-1)
			s.TransitionIn.SoundEffect = &OverlayImageSoundEffect{AssetID: "whoosh1", SourceInMS: &trim}
		}, "source_in_ms"},
	}
	for _, tc := range cases {
		style := &OverlayStyleSpec{
			TransitionIn:  &OverlayTransitionSpec{Preset: "fade_in", DurationFrames: 12},
			TransitionOut: &OverlayTransitionSpec{Preset: "fade_out", DurationFrames: 8},
		}
		tc.mutate(style)
		err := style.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: error = %v, want one containing %q", tc.name, err, tc.want)
		}
	}
}
