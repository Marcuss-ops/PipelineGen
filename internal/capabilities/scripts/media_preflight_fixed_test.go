package scriptgeneration

import (
	"context"
	"os"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

type fixedAudioPreflightStub struct {
	path       string
	durationUS int64
}

func (s fixedAudioPreflightStub) ResolveClipAudioAsset(context.Context, string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{Path: s.path, DurationUS: s.durationUS}, nil
}

func TestRunMediaPreflightFixedMediaRequiresOriginalAudioAndValidWindow(t *testing.T) {
	path := t.TempDir() + "/intro.m4a"
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := MediaPreflightInput{
		FixedClips:      []FixedClipPreflight{{ClipID: "intro-1", SourceInMS: 1000, SourceOutMS: 4000}},
		ClipProber:      probeStub{ok: map[string]bool{"intro-1": true}},
		ClipAudioSource: fixedAudioPreflightStub{path: path, durationUS: 5_000_000},
	}
	if result := RunMediaPreflight(context.Background(), base); result.HasFailures() {
		t.Fatalf("valid fixed audio preflight failed: %s", result.Error())
	}

	base.FixedClips[0].SourceOutMS = 6000
	result := RunMediaPreflight(context.Background(), base)
	if !result.HasFailures() || !strings.Contains(result.Error(), "fixed_clip_audio") {
		t.Fatalf("out-of-range fixed window must fail closed: %s", result.Error())
	}
}

func TestRunMediaPreflightFixedMediaFailsWithoutAudioResolver(t *testing.T) {
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		FixedClips: []FixedClipPreflight{{ClipID: "intro-1"}},
		ClipProber: probeStub{ok: map[string]bool{"intro-1": true}},
	})
	if !result.HasFailures() || !strings.Contains(result.Error(), "original audio") {
		t.Fatalf("missing fixed audio resolver must fail closed: %s", result.Error())
	}
}

// TestRunMediaPreflightFixedMediaFailsClosedWhenDurationUnknown pins the Bug A
// fix (2026-12-16): a resolver returning DurationUS=0 with SourceOutMS>0 used to
// return nil and let the job burn minutes before failing in COMPILING_AUDIO
// ("source window [0,15000]ms exceeds original audio duration 1633ms"). It must
// now fail closed in preflight when the duration cannot be certified.
func TestRunMediaPreflightFixedMediaFailsClosedWhenDurationUnknown(t *testing.T) {
	path := t.TempDir() + "/uncertifiable.m4a"
	if err := os.WriteFile(path, []byte("not-a-real-audio-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	input := MediaPreflightInput{
		FixedClips:      []FixedClipPreflight{{ClipID: "intro-clip-04", SourceInMS: 0, SourceOutMS: 15000}},
		ClipProber:      probeStub{ok: map[string]bool{"intro-clip-04": true}},
		ClipAudioSource: fixedAudioPreflightStub{path: path, durationUS: 0},
	}
	result := RunMediaPreflight(context.Background(), input)
	if !result.HasFailures() {
		t.Fatal("unknown audio duration with SourceOutMS>0 must fail closed in preflight")
	}
	if !strings.Contains(result.Error(), "certified original audio duration") {
		t.Fatalf("failure must name the missing certified duration: %s", result.Error())
	}
}
