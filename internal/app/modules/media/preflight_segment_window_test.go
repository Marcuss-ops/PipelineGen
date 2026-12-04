package media

import (
	"context"
	"os"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type segmentWindowProber struct{ ok bool }

func (p segmentWindowProber) ProbeClip(context.Context, string) error {
	if p.ok {
		return nil
	}
	return os.ErrNotExist
}

type segmentWindowAudio struct {
	path       string
	durationUS int64
}

func (a segmentWindowAudio) ResolveClipAudioAsset(context.Context, string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{Path: a.path, DurationUS: a.durationUS}, nil
}

// TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration is the ingress
// regression for ticket 2026-12-03-gratteri-v6-fixed-clip-duration-window:
// a no_voiceover segment declaring 70,800ms against a 49,002ms source must be
// rejected by /api/script/preflight, long before TTS or COMPILING_AUDIO.
func TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration(t *testing.T) {
	path := t.TempDir() + "/clip-originale-21.m4a"
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := &preflightAdapter{
		clipProber:           segmentWindowProber{ok: true},
		clipAudioAssetSource: segmentWindowAudio{path: path, durationUS: 49_002_000},
	}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "clip-originale-21", NoVoiceover: true,
			ClipIDs: []string{"vuqdEtl_gd0_main_02_part01"}, DurationMS: 70_800,
		}}},
	}

	result := adapter.Run(context.Background(), req)
	if !result.HasFailures() || !strings.Contains(result.Error(), "exceeds original audio duration 49002ms") {
		t.Fatalf("70,800ms window must fail preflight against the 49,002ms source: %v", result.Error())
	}

	// The v6 workaround (an explicit in-range duration) certifies.
	req.ScriptParams.Segments[0].DurationMS = 49_002
	if result := adapter.Run(context.Background(), req); result.HasFailures() {
		t.Fatalf("in-range explicit duration must pass preflight: %v", result.Error())
	}
}
