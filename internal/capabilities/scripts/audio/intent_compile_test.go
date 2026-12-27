package audio

import (
	"context"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type shortSFXSource struct{ durationUS int64 }

func (s shortSFXSource) ResolveAudioAsset(_ context.Context, assetID string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{
		AssetID: assetID, Path: "/tmp/" + assetID + ".aac", DurationUS: s.durationUS,
	}, nil
}

func TestCompileWithIntentsClampsCueToShortCatalogAsset(t *testing.T) {
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 2_000_000,
		Segments: []capabilityaudio.TimelineSegment{{ID: "cut-1", DurationUS: 2_000_000}},
	}
	intents := []scriptpkg.SoundEffectIntent{{
		AssetID: "artlist-impact-383ms", AtMS: 0, DurationMS: 477, GainDB: -6, FadeOutMS: 40,
	}}
	result, err := CompileWithIntents(context.Background(), timeline,
		capabilityaudio.DefaultAudioProfile(), "",
		nil, intents, shortSFXSource{durationUS: 383_000})
	if err != nil {
		t.Fatalf("short catalog asset rejected a valid cue: %v", err)
	}
	var cue *capabilityaudio.AudioEvent
	for i := range result.Plan.Tracks {
		if result.Plan.Tracks[i].Role == capabilityaudio.TrackSFX && len(result.Plan.Tracks[i].Events) == 1 {
			cue = &result.Plan.Tracks[i].Events[0]
			break
		}
	}
	if cue == nil {
		t.Fatalf("no SFX track with one event: %+v", result.Plan.Tracks)
	}
	if cue.DurationUS != 383_000 {
		t.Fatalf("cue duration=%dus, want the 383000us source duration", cue.DurationUS)
	}
	var releaseUS int64
	for _, automation := range result.Plan.Automation {
		if automation.TargetTrackID == "sfx" {
			releaseUS = automation.ReleaseUS
		}
	}
	if releaseUS <= 0 || releaseUS*2 > cue.DurationUS {
		t.Fatalf("release=%dus for a %dus cue; fade must be positive and at most half the cue", releaseUS, cue.DurationUS)
	}
}
