package clips

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

type durationClipSource struct {
	path       string
	durationUS int64
}

func (s durationClipSource) ResolveClipAudioAsset(context.Context, string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{AssetID: "clip-1", Path: s.path, DurationUS: s.durationUS}, nil
}

func audioSceneWithWindow(windowMS int, estimated bool) contract.GenerateResult {
	windowUS := int64(windowMS) * 1000
	clip := &contract.ClipReference{
		ID: "clip-1", SourceInMS: 0, SourceOutMS: int64(windowMS),
		SourceWindowEstimated: estimated,
	}
	intent := capabilityaudio.AudioIntent{
		Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-1",
		SourceInUS: 0, SourceDurationUS: windowUS,
		TimelineDurationUS: windowUS, UseOriginalAudio: true,
	}
	return contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "contesto-02", Index: 0,
		DurationMS: int64(windowMS) * 2, DurationUS: windowUS * 2,
		Clip: clip, Clips: []*contract.ClipReference{clip},
		Audio: intent, AudioIntents: []capabilityaudio.AudioIntent{intent},
	}}}
}

// Ticket 11: the resolver is the only component that knows the physical clip
// duration when the payload omitted duration_ms. Its measurement must fill the
// ClipReference and, for an estimated window, cap the window to the source so
// a narration longer than the clip freezes the last frame instead of asking
// the renderer for frames that do not exist.
func TestPrepareClipAudioAssetsFillsAndCapsEstimatedClipDuration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip-1.m4a")
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := audioSceneWithWindow(9_200, true)
	if _, err := PrepareClipAudioAssets(context.Background(), &result, durationClipSource{path: path, durationUS: 4_000_000}, capabilityaudio.MixVoiceoverWithDuckedClip); err != nil {
		t.Fatalf("prepare clip audio: %v", err)
	}
	clip := result.Scenes[0].Clips[0]
	if clip.DurationUS != 4_000_000 {
		t.Fatalf("clip duration = %dus, want the resolved 4,000,000us", clip.DurationUS)
	}
	if clip.SourceOutMS != 4_000 {
		t.Fatalf("estimated window = %dms, want it capped to the 4,000ms source", clip.SourceOutMS)
	}
	if result.Scenes[0].DurationUS != 18_400_000 {
		t.Fatalf("scene duration = %dus, want the narration window preserved", result.Scenes[0].DurationUS)
	}
}

// An explicit caller cut is an editorial contract, not an estimate: the
// resolver fills the physical duration but must not silently cap the window.
// The existing timeline gate remains responsible for rejecting the overrun.
func TestPrepareClipAudioAssetsDoesNotCapExplicitClipWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip-1.m4a")
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := audioSceneWithWindow(9_200, false)
	if _, err := PrepareClipAudioAssets(context.Background(), &result, durationClipSource{path: path, durationUS: 4_000_000}, capabilityaudio.MixVoiceoverWithDuckedClip); err != nil {
		t.Fatalf("prepare clip audio: %v", err)
	}
	clip := result.Scenes[0].Clips[0]
	if clip.DurationUS != 4_000_000 {
		t.Fatalf("clip duration = %dus, want the resolved 4,000,000us", clip.DurationUS)
	}
	if clip.SourceOutMS != 9_200 {
		t.Fatalf("explicit window = %dms, want it untouched at 9,200ms", clip.SourceOutMS)
	}
}
