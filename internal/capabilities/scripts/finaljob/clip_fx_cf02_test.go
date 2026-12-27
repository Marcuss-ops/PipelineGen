package finaljob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// TestCF02RejectsTwoSecondAudioTail: the old guard tolerated up to 5s of
// missing video; a two-second (48 frame at 24fps) audio tail must fail.
func TestCF02RejectsTwoSecondAudioTail(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	result.FinalAudio.DurationUS = 12_000_000 // video covers 10s, audio 12s
	err := validateClipPlacements([]LocalClipPlacement{
		{ClipID: "clip-a", OffsetUS: 0, Duration: 5_000_000},
		{ClipID: "clip-b", OffsetUS: 5_000_000, Duration: 5_000_000},
	}, result.CanonicalTimeline, finalAudioDurationUS(result))
	if err == nil || !strings.Contains(err.Error(), "frame") {
		t.Fatalf("2s audio tail accepted: %v", err)
	}
}

// TestCF02RejectsGapCompensatedByOverlap: an internal gap masked by a later
// overlap must be rejected even when the total duration looks exact.
func TestCF02RejectsGapCompensatedByOverlap(t *testing.T) {
	placements := []LocalClipPlacement{
		{ClipID: "clip-a", OffsetUS: 0, Duration: 1_000_000},         // 0..24 frames
		{ClipID: "clip-b", OffsetUS: 1_250_000, Duration: 1_000_000}, // gap of 6 frames
		{ClipID: "clip-c", OffsetUS: 2_000_000, Duration: 2_000_000}, // overlap of 6 frames
	}
	segments := &capabilityaudio.CanonicalTimeline{
		DurationUS: 4_000_000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: "s0", Index: 0, TimelineStartUS: 0, DurationUS: 4_000_000,
		}},
	}
	err := validateClipPlacements(placements, segments, 4_000_000)
	if err == nil || !strings.Contains(err.Error(), "gap") {
		t.Fatalf("gap-compensated-by-overlap accepted: %v", err)
	}
}

// TestCF02AssembledMP4GateRejectsDrift pins the post-mux gate: a 2s drift is
// rejected, a sub-frame drift is accepted.
func TestCF02AssembledMP4GateRejectsDrift(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	submitter := &LocalClipSubmitter{probe: func(_ context.Context, _ string) (FinalMediaProbe, error) {
		return FinalMediaProbe{VideoDurationUS: 10_000_000, AudioDurationUS: 12_000_000}, nil
	}}
	if err := submitter.verifyAssembledMP4(context.Background(), "x.mp4", result); err == nil || !strings.Contains(err.Error(), "drift") {
		t.Fatalf("2s drift accepted: %v", err)
	}
	submitter.probe = func(_ context.Context, _ string) (FinalMediaProbe, error) {
		return FinalMediaProbe{VideoDurationUS: 10_000_000, AudioDurationUS: 10_020_000}, nil
	}
	if err := submitter.verifyAssembledMP4(context.Background(), "x.mp4", result); err != nil {
		t.Fatalf("half-frame drift rejected: %v", err)
	}
	// Missing stream must also fail closed.
	submitter.probe = func(_ context.Context, _ string) (FinalMediaProbe, error) {
		return FinalMediaProbe{VideoDurationUS: 10_000_000}, nil
	}
	if err := submitter.verifyAssembledMP4(context.Background(), "x.mp4", result); err == nil {
		t.Fatal("missing audio stream accepted")
	}
}

// TestCF02SubmitRejectsProbeDrift ensures the fail-closed gate is wired into
// SubmitFinalJob before SUCCEEDED and before any receipt is returned.
func TestCF02SubmitRejectsProbeDrift(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{
		FFmpegPath: "ffmpeg", TempRoot: tmp,
		Runner: func(_ context.Context, _ string, args ...string) error {
			return os.WriteFile(args[len(args)-1], []byte("assembled-mp4"), 0o644)
		},
		Probe: func(_ context.Context, path string) (FinalMediaProbe, error) {
			if _, err := os.Stat(path); err != nil {
				return FinalMediaProbe{}, err
			}
			return FinalMediaProbe{VideoDurationUS: 10_000_000, AudioDurationUS: 12_000_000}, nil
		},
	})
	if _, err := submitter.SubmitFinalJob(context.Background(), "run-drift", contract.GenerateRequest{FinalJob: true}, result); err == nil {
		t.Fatal("SubmitFinalJob returned SUCCEEDED with a 2s A/V drift")
	}
	_ = capabilityaudio.TimelineVersion
	_ = filepath.Join
}
