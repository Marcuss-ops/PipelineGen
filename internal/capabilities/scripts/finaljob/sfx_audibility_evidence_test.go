package finaljob

import (
	"context"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestCertifyClipEffectsAudioWithProbe(t *testing.T) {
	req, result := receiptFixture()
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatal(err)
	}
	result.FinalAudio.Path = filepath.Join(t.TempDir(), "master.wav")
	probe := func(_ context.Context, _ string, startUS, durationUS int64) (float64, error) {
		if durationUS <= 1_000 {
			return -60, nil // the degenerate baseline of a cut at zero
		}
		if startUS == 0 || startUS == 1_042_000 {
			return -12, nil // cue windows
		}
		return -60, nil // pre-cut bed
	}
	if err := CertifyClipEffectsAudio(context.Background(), result, probe); err != nil {
		t.Fatalf("audible cue rejected: %v", err)
	}
	if result.ClipEffectsReceipt.SFXAudibleVerified != 2 {
		t.Fatalf("audible count = %d", result.ClipEffectsReceipt.SFXAudibleVerified)
	}
	if result.ClipEffectsReceipt.Cuts[0].SFXState != contract.ClipEffectVerified {
		t.Fatalf("cut state = %s", result.ClipEffectsReceipt.Cuts[0].SFXState)
	}

	req, result = receiptFixture()
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatal(err)
	}
	result.FinalAudio.Path = "/tmp/master.wav"
	muted := func(context.Context, string, int64, int64) (float64, error) { return -90, nil }
	err := CertifyClipEffectsAudio(context.Background(), result, muted)
	if err == nil || !strings.Contains(err.Error(), "inaudible") {
		t.Fatalf("muted master accepted: %v", err)
	}
}

func TestFFmpegAudioRMSProbeOnGeneratedWAV(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=1000:sample_rate=48000:duration=1", "-ac", "2", "-y", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate tone: %v: %s", err, out)
	}
	db, err := FFmpegAudioRMSProbe(context.Background(), path, 200_000, 200_000)
	if err != nil {
		t.Fatal(err)
	}
	if db < -40 || db > 0 {
		t.Fatalf("tone RMS = %.1f dBFS, want a finite audible tone", db)
	}
	// A window beyond the file has no samples and must fail closed.
	if _, err := FFmpegAudioRMSProbe(context.Background(), path, 5_000_000, 100_000); err == nil {
		t.Fatal("out-of-range window accepted")
	}
	_ = os.Remove
}

// RJ-10: a cut near the head clamps its baseline window to >= 0 and still
// clears the counters idempotently on a second certification.
func TestRJ10AudibilityClampsBaselineAndResetsCounters(t *testing.T) {
	req, result := receiptFixture()
	result.ResolvedScenes[0].VideoSegments = []capabilityaudio.VideoSegment{{AssetID: "clip-a", TimelineOffsetUS: 50_000, TimelineDurationUS: 500_000}}
	result.AudioOutput.AudioPlan.Tracks[0].Events = []capabilityaudio.AudioEvent{{EventID: "e0", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 50_000, DurationUS: 200_000}}
	result.AudioOutput.AudioPlan.Automation = []capabilityaudio.AudioAutomation{{TargetTrackID: "sfx", StartUS: 50_000, EndUS: 250_000, ReleaseUS: 40_000}}
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatal(err)
	}
	result.FinalAudio.Path = "/tmp/master.wav"
	probe := func(_ context.Context, _ string, startUS, durationUS int64) (float64, error) {
		if startUS < 0 {
			t.Fatalf("negative baseline start %d", startUS)
		}
		if startUS == 50_000 {
			return -12, nil
		}
		return -30, nil
	}
	if err := CertifyClipEffectsAudio(context.Background(), result, probe); err != nil {
		t.Fatalf("near-head cut rejected: %v", err)
	}
	cut := result.ClipEffectsReceipt.Cuts[0]
	if !cut.SFXBaselineCompared || cut.SFXBaselineStartUS != 0 || cut.SFXBaselineEndUS != 50_000 {
		t.Fatalf("baseline window = %+v", cut)
	}
	if result.ClipEffectsReceipt.SFXVerified != result.ClipEffectsReceipt.SFXAudibleVerified || result.ClipEffectsReceipt.SFXVerified != 1 {
		t.Fatalf("verified counts not separated/idempotent: %+v", result.ClipEffectsReceipt)
	}
	if err := CertifyClipEffectsAudio(context.Background(), result, probe); err != nil {
		t.Fatalf("second certification failed: %v", err)
	}
	if result.ClipEffectsReceipt.SFXAudibleVerified != 1 || result.ClipEffectsReceipt.SFXVerified != 1 {
		t.Fatalf("counters accumulated across certifications: %+v", result.ClipEffectsReceipt)
	}
}
