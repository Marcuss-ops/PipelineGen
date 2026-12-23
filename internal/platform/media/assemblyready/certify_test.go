package assemblyready_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func requireFFmpeg(t *testing.T) (ffmpeg, ffprobe string) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err = exec.LookPath(assemblyready.FFprobePath(ffmpeg))
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	return ffmpeg, ffprobe
}

// TestCertifyClipNormalizesNonCanonicalFileInPlace pins the publish guarantee:
// a 30 fps/2-B-frame clip (the signature observed on the Drive library) is
// re-encoded to the canonical profile and the repaired bytes replace the
// original, with no temp file left next to it.
func TestCertifyClipNormalizesNonCanonicalFileInPlace(t *testing.T) {
	ffmpeg, ffprobe := requireFFmpeg(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "non-canonical.mp4")
	args := []string{
		"-nostdin", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "2",
		"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-bf", "2", "-g", "60",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", clip,
	}
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate non-canonical fixture: %v\n%s", err, output)
	}
	before, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe fixture: %v", err)
	}
	if before.AssemblyReady() {
		t.Fatalf("fixture is unexpectedly canonical: %+v", before)
	}

	facts, repaired, err := assemblyready.CertifyClip(context.Background(), ffmpeg, ffprobe, clip)
	if err != nil {
		t.Fatalf("CertifyClip: %v", err)
	}
	if !repaired {
		t.Fatal("CertifyClip repaired=false, want true for a non-canonical fixture")
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("certified facts still have deficiencies: %v", problems)
	}

	after, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe certified clip: %v", err)
	}
	if problems := after.Deficiencies(); len(problems) != 0 {
		t.Fatalf("bytes on disk are not assembly-ready after CertifyClip: %v", problems)
	}
	if after.HasBFrames != 0 || after.FPSNum != kernelmedia.CanonicalFPSNum || after.FPSDen != kernelmedia.CanonicalFPSDen {
		t.Fatalf("certified cadence = %d B-frames, %d/%d fps; want 0, %d/%d",
			after.HasBFrames, after.FPSNum, after.FPSDen, kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen)
	}
	if after.Width != kernelmedia.CanonicalWidth || after.Height != kernelmedia.CanonicalHeight {
		t.Fatalf("certified geometry = %dx%d; want %dx%d",
			after.Width, after.Height, kernelmedia.CanonicalWidth, kernelmedia.CanonicalHeight)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("temp dir has %d entries after in-place repair, want 1 (no .certified.mp4 left)", len(entries))
	}
}

// TestCertifyClipLeavesCanonicalFileUntouched pins the no-op path: an already
// canonical artifact must not be re-encoded, so repaired=false is the answer
// the caller uses to keep its measured hash/size.
func TestCertifyClipLeavesCanonicalFileUntouched(t *testing.T) {
	ffmpeg, ffprobe := requireFFmpeg(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "canonical.mp4")
	args := []string{
		"-nostdin", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=24",
		"-t", "1",
	}
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args, clip)
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate canonical fixture: %v\n%s", err, output)
	}
	before, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe fixture: %v", err)
	}
	if problems := before.Deficiencies(); len(problems) != 0 {
		t.Fatalf("fixture is not canonical: %v", problems)
	}

	facts, repaired, err := assemblyready.CertifyClip(context.Background(), ffmpeg, ffprobe, clip)
	if err != nil {
		t.Fatalf("CertifyClip: %v", err)
	}
	if repaired {
		t.Fatal("CertifyClip repaired=true for an already canonical file; want false")
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("facts have deficiencies: %v", problems)
	}
}

// TestCertificateCacheInvalidatesAfterRepair pins the TP-15 repair rule: the
// certificate is bound to the bytes, so CertifyClip produces a new entry for
// the repaired SHA while the old entry stays bound to the old bytes and is
// never returned for the repaired file.
func TestCertificateCacheInvalidatesAfterRepair(t *testing.T) {
	ffmpeg, ffprobe := requireFFmpeg(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "repair-me.mp4")
	args := []string{
		"-nostdin", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=523:sample_rate=44100",
		"-t", "1.7",
		"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-bf", "2", "-g", "60",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", clip,
	}
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate non-canonical fixture: %v\n%s", err, output)
	}
	originalBytes, err := os.ReadFile(clip)
	if err != nil {
		t.Fatalf("read original clip: %v", err)
	}
	before, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe original: %v", err)
	}
	if before.AssemblyReady() {
		t.Fatalf("fixture unexpectedly canonical: %+v", before)
	}

	repairedFacts, repaired, err := assemblyready.CertifyClip(context.Background(), ffmpeg, ffprobe, clip)
	if err != nil {
		t.Fatalf("CertifyClip: %v", err)
	}
	if !repaired {
		t.Fatal("CertifyClip repaired=false, want true")
	}
	if problems := repairedFacts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("repaired facts still deficient: %v", problems)
	}
	after, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe repaired: %v", err)
	}
	if !after.AssemblyReady() {
		t.Fatalf("probe on repaired file returned the old non-canonical certificate: %v", after.Deficiencies())
	}
	if after.Width != kernelmedia.CanonicalWidth || after.Height != kernelmedia.CanonicalHeight {
		t.Fatalf("repaired geometry = %dx%d, want %dx%d", after.Width, after.Height, kernelmedia.CanonicalWidth, kernelmedia.CanonicalHeight)
	}

	// Put the original bytes back: the old SHA entry must still describe the
	// old bytes (cache is content-addressed, not path-addressed).
	if err := os.WriteFile(clip, originalBytes, 0o644); err != nil {
		t.Fatalf("restore original bytes: %v", err)
	}
	restored, err := assemblyready.ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe restored original: %v", err)
	}
	if restored.AssemblyReady() {
		t.Fatal("restored original bytes were served the repaired certificate; key is not content-bound")
	}
	if restored.Width != before.Width || restored.Height != before.Height || restored.FPSNum != before.FPSNum {
		t.Fatalf("restored original facts = %+v, want the pre-repair certificate %+v", restored, before)
	}
}
