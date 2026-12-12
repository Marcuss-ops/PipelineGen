package usecase

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// realHashService is the canonical HashServicePort test double: the gate only
// needs SHA256File, the other three methods keep the interface satisfied.
type realHashService struct{}

func (realHashService) SHA256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (realHashService) SHA256String(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (realHashService) MD5String(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (realHashService) MD5File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:]), nil
}

// TestCertifyCanonicalPublishSkipsWithoutToolchain pins the fixture path: a
// composition that does not configure FFmpegPath keeps the historical
// behaviour instead of failing every test clip on a missing ffprobe.
func TestCertifyCanonicalPublishSkipsWithoutToolchain(t *testing.T) {
	uc := &ProcessYouTubeSegmentUseCase{
		core: ProcessSegmentCoreDeps{Hash: realHashService{}, Log: zap.NewNop()},
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{LocalPath: "/does/not/exist.mp4", ContentSHA256: "cached-hash"},
	}
	path, hash, err := uc.certifyCanonicalPublish(context.Background(), out, "yt_clip", out.Item.LocalPath, out.Item.ContentSHA256)
	if err != nil {
		t.Fatalf("certifyCanonicalPublish: %v", err)
	}
	if path != out.Item.LocalPath || hash != "cached-hash" {
		t.Fatalf("gate changed path/hash without a toolchain: path=%q hash=%q", path, hash)
	}
}

// TestCertifyCanonicalPublishNormalizesAndRehashes is the endpoint contract:
// a non-canonical produced clip is normalized before publication and the
// returned hash/size describe the repaired bytes.
func TestCertifyCanonicalPublishNormalizesAndRehashes(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	args := []string{
		"-nostdin", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30",
		"-t", "1",
		"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-bf", "2", "-g", "60",
		"-pix_fmt", "yuv420p", clip,
	}
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate non-canonical fixture: %v\n%s", err, output)
	}

	uc := &ProcessYouTubeSegmentUseCase{
		core:  ProcessSegmentCoreDeps{Hash: realHashService{}, Log: zap.NewNop()},
		media: ProcessSegmentMediaDeps{FFmpegPath: ffmpeg},
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{
			LocalPath:     clip,
			Filename:      "clip.mp4",
			ContentSHA256: "stale-before-repair",
		},
	}
	path, hash, err := uc.certifyCanonicalPublish(context.Background(), out, "yt_clip", clip, "stale-before-repair")
	if err != nil {
		t.Fatalf("certifyCanonicalPublish: %v", err)
	}
	if path != clip {
		t.Fatalf("path = %q, want in-place %q", path, clip)
	}
	if hash == "stale-before-repair" || hash == "" {
		t.Fatalf("hash = %q, want the SHA-256 of the repaired bytes", hash)
	}
	info, err := os.Stat(clip)
	if err != nil {
		t.Fatalf("stat repaired clip: %v", err)
	}
	if out.Item.SizeBytes != info.Size() || out.Item.ContentSHA256 != hash || out.ContentSHA256 != hash {
		t.Fatalf("out not refreshed: size=%d (disk %d) content=%q top=%q hash=%q",
			out.Item.SizeBytes, info.Size(), out.Item.ContentSHA256, out.ContentSHA256, hash)
	}
	facts, err := assemblyready.ProbeVideo(context.Background(), assemblyready.FFprobePath(ffmpeg), clip)
	if err != nil {
		t.Fatalf("probe repaired clip: %v", err)
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("published clip is not assembly-ready: %v", problems)
	}
}

// TestCertifyCanonicalPublishKeepsHashWhenAlreadyCanonical pins that an
// already-ready clip (including a cache hit) is not needlessly re-hashed.
func TestCertifyCanonicalPublishKeepsHashWhenAlreadyCanonical(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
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

	uc := &ProcessYouTubeSegmentUseCase{
		core:  ProcessSegmentCoreDeps{Hash: realHashService{}, Log: zap.NewNop()},
		media: ProcessSegmentMediaDeps{FFmpegPath: ffmpeg},
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{LocalPath: clip, Filename: "canonical.mp4", ContentSHA256: "cached-hash"},
	}
	path, hash, err := uc.certifyCanonicalPublish(context.Background(), out, "yt_clip", clip, "cached-hash")
	if err != nil {
		t.Fatalf("certifyCanonicalPublish: %v", err)
	}
	if path != clip || hash != "cached-hash" {
		t.Fatalf("canonical clip was re-measured: path=%q hash=%q", path, hash)
	}
}
