package finaljob

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestCertifyClipEffectsVisualWithProbe(t *testing.T) {
	req, result := receiptFixture()
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatal(err)
	}
	result.LocalFinalVideo = &contract.LocalFinalVideoArtifact{Path: filepath.Join(t.TempDir(), "master.mp4")}
	probe := func(_ context.Context, _ string, startUS, _ int64) ([]float64, error) {
		if startUS == 0 || (startUS >= 900_000 && startUS < 1_100_000) {
			return []float64{140}, nil // light leak windows
		}
		return []float64{100}, nil // baseline
	}
	if err := CertifyClipEffectsVisual(context.Background(), result, probe); err != nil {
		t.Fatalf("visible leak rejected: %v", err)
	}
	if result.ClipEffectsReceipt.TransitionsVisualVerified != 2 {
		t.Fatalf("visual count = %d", result.ClipEffectsReceipt.TransitionsVisualVerified)
	}

	req, result = receiptFixture()
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatal(err)
	}
	result.LocalFinalVideo = &contract.LocalFinalVideoArtifact{Path: "/tmp/master.mp4"}
	flat := func(context.Context, string, int64, int64) ([]float64, error) { return []float64{100, 100}, nil }
	err := CertifyClipEffectsVisual(context.Background(), result, flat)
	if err == nil || !strings.Contains(err.Error(), "invisible") {
		t.Fatalf("flat frames accepted: %v", err)
	}
}

func TestFFmpegFrameLumaProbeOnGeneratedVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	path := filepath.Join(t.TempDir(), "clip.mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"testsrc=size=160x90:rate=24:duration=1", "-pix_fmt", "yuv420p", "-y", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate video: %v: %s", err, out)
	}
	frames, err := FFmpegFrameLumaProbe(context.Background(), path, 200_000, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) == 0 || frames[0] <= 0 || frames[0] > 255 {
		t.Fatalf("luma frames = %v", frames)
	}
}
