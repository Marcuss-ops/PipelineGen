package audio

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
)

func layerPlan(policy kernelaudio.AudioMixPolicy, vo, clips []capabilityaudio.AudioEvent) capabilityaudio.CompiledAudioPlan {
	plan := capabilityaudio.CompiledAudioPlan{
		DurationUS: 20_000_000,
		MixPolicy:  policy,
		Tracks: []capabilityaudio.AudioTrack{
			{TrackID: "vo", Role: capabilityaudio.TrackVoiceover, Events: vo},
			{TrackID: "clips", Role: capabilityaudio.TrackClipAudio, Events: clips},
		},
	}
	return plan
}

func TestValidateAudioLayerSeparationAcceptsProtectedClipUnderVoiceoverOnly(t *testing.T) {
	plan := layerPlan(kernelaudio.MixVoiceoverOnly,
		[]capabilityaudio.AudioEvent{{EventID: "vo-1", Type: capabilityaudio.EventVoiceover, TimelineStartUS: 0, DurationUS: 5_000_000}},
		[]capabilityaudio.AudioEvent{{
			EventID: "clip-1", Type: capabilityaudio.EventClip, AssetID: "clip-asset",
			TimelineStartUS: 5_000_000, DurationUS: 5_000_000,
			ProtectedOriginalAudio: true, UseOriginalAudio: true,
		}},
	)
	if err := ValidateAudioLayerSeparation(plan); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
}

func TestValidateAudioLayerSeparationRejectsUnprotectedClipUnderVoiceoverOnly(t *testing.T) {
	plan := layerPlan(kernelaudio.MixVoiceoverOnly,
		[]capabilityaudio.AudioEvent{{EventID: "vo-1", Type: capabilityaudio.EventVoiceover, TimelineStartUS: 0, DurationUS: 5_000_000}},
		[]capabilityaudio.AudioEvent{{
			EventID: "clip-1", Type: capabilityaudio.EventClip, AssetID: "clip-asset",
			TimelineStartUS: 5_000_000, DurationUS: 5_000_000, UseOriginalAudio: true,
		}},
	)
	err := ValidateAudioLayerSeparation(plan)
	if err == nil || !strings.Contains(err.Error(), "AUDIO_LAYER_UNPROTECTED_CLIP") {
		t.Fatalf("err = %v, want AUDIO_LAYER_UNPROTECTED_CLIP", err)
	}
}

func TestValidateAudioLayerSeparationRejectsOverlapWithUnprotectedClip(t *testing.T) {
	plan := layerPlan("",
		[]capabilityaudio.AudioEvent{{EventID: "vo-1", Type: capabilityaudio.EventVoiceover, TimelineStartUS: 2_000_000, DurationUS: 4_000_000}},
		[]capabilityaudio.AudioEvent{{
			EventID: "clip-1", Type: capabilityaudio.EventClip, AssetID: "clip-asset",
			TimelineStartUS: 0, DurationUS: 5_000_000, UseOriginalAudio: true,
		}},
	)
	err := ValidateAudioLayerSeparation(plan)
	if err == nil || !strings.Contains(err.Error(), "AUDIO_LAYER_OVERLAP") {
		t.Fatalf("err = %v, want AUDIO_LAYER_OVERLAP", err)
	}
}

func TestValidateAudioLayerSeparationAllowsExplicitDuckedOverlap(t *testing.T) {
	plan := layerPlan(kernelaudio.MixVoiceoverWithDuckedClip,
		[]capabilityaudio.AudioEvent{{EventID: "vo-1", Type: capabilityaudio.EventVoiceover, TimelineStartUS: 2_000_000, DurationUS: 4_000_000}},
		[]capabilityaudio.AudioEvent{{
			EventID: "clip-1", Type: capabilityaudio.EventClip, AssetID: "clip-asset",
			TimelineStartUS: 0, DurationUS: 5_000_000, UseOriginalAudio: true,
		}},
	)
	if err := ValidateAudioLayerSeparation(plan); err != nil {
		t.Fatalf("ducked overlap rejected: %v", err)
	}
}

func TestValidateFixedMediaAudioCoverageRequiresProtectedEvent(t *testing.T) {
	timeline := capabilityaudio.CanonicalTimeline{DurationUS: 10_000_000, Segments: []capabilityaudio.TimelineSegment{
		{ID: "intro", TimelineStartUS: 0, DurationUS: 4_000_000, FixedMedia: true},
	}}
	missing := layerPlan(kernelaudio.MixVoiceoverOnly, nil, nil)
	err := ValidateFixedMediaAudioCoverage(timeline, missing)
	if err == nil || !strings.Contains(err.Error(), "FIXED_MEDIA_AUDIO_MISSING") {
		t.Fatalf("err = %v, want FIXED_MEDIA_AUDIO_MISSING", err)
	}

	covered := layerPlan(kernelaudio.MixVoiceoverOnly, nil, []capabilityaudio.AudioEvent{{
		EventID: "intro-audio", Type: capabilityaudio.EventClip, AssetID: "intro-clip",
		TimelineStartUS: 0, DurationUS: 4_000_000,
		ProtectedOriginalAudio: true, UseOriginalAudio: true,
	}})
	if err := ValidateFixedMediaAudioCoverage(timeline, covered); err != nil {
		t.Fatalf("covered fixed media rejected: %v", err)
	}

	withVO := layerPlan(kernelaudio.MixVoiceoverOnly,
		[]capabilityaudio.AudioEvent{{EventID: "vo-1", Type: capabilityaudio.EventVoiceover, TimelineStartUS: 1_000_000, DurationUS: 2_000_000}},
		[]capabilityaudio.AudioEvent{{
			EventID: "intro-audio", Type: capabilityaudio.EventClip, AssetID: "intro-clip",
			TimelineStartUS: 0, DurationUS: 4_000_000,
			ProtectedOriginalAudio: true, UseOriginalAudio: true,
		}},
	)
	err = ValidateFixedMediaAudioCoverage(timeline, withVO)
	if err == nil || !strings.Contains(err.Error(), "FIXED_MEDIA_VOICEOVER_OVERLAP") {
		t.Fatalf("err = %v, want FIXED_MEDIA_VOICEOVER_OVERLAP", err)
	}
}
