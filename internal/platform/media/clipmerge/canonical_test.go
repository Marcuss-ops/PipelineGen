package clipmerge

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media/clipsequence"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// TestMergeCanonicalVideoUsesTheCertifiedRecipe pins the argument block the
// sequence lane emits. The sequence is an assembly input, so profile/level,
// refs, B-frames, GOP, timescale and the bt709/tv VUI must all be present: they
// are exactly the facts that change the avcC the copy-only assembler compares.
func TestMergeCanonicalVideoUsesTheCertifiedRecipe(t *testing.T) {
	clips := []clipsequence.Clip{
		{AssetID: "a", Path: "a.mp4", DurationMS: 1_000},
		{AssetID: "b", Path: "b.mp4", DurationMS: 1_000},
	}
	group := clipsequence.Group{
		ID: "g", ClipIndexes: []int{0, 1}, Merged: true, DurationMS: 1_800,
		Transitions: []clipsequence.GroupTransition{{
			Preset: clipsequence.PresetFlashWhite, DurationMS: 200, FromClip: 0, ToClip: 1,
		}},
	}
	args, err := mergeArgs(clips, group, Options{
		OutputDir:      "out",
		Encoder:        media.EncoderPolicy{Codec: media.CanonicalVideoCodec, Preset: media.CanonicalVideoPreset, CRF: media.CanonicalVideoCRF},
		CanonicalVideo: true,
	}, videoSize{width: 1920, height: 1080}, filepath.Join("out", "g.mp4"))
	if err != nil {
		t.Fatalf("mergeArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-c:v libx264",
		"-preset veryfast",
		"-crf 23",
		"-refs 1",
		"-profile:v high",
		"-level:v 4.0",
		"-pix_fmt yuv420p",
		"-g 48",
		"-bf 0",
		"-colorspace bt709",
		"-color_primaries bt709",
		"-color_trc bt709",
		"-color_range tv",
		"-video_track_timescale 90000",
		"-r 24",
		// The encoder block alone does not decide the avcC: the geometry and the
		// sample aspect ratio live in the SPS too, so the graph must pin them.
		"setsar=1",
		"scale=1920:1080",
		"fps=24/1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("canonical merge args are missing %q:\n%s", want, joined)
		}
	}
}

// TestMergeNormalizesAnamorphicSourcesToTheCanonicalAVCC is the regression for
// the lane that produced a certified-looking merge with a foreign decoder
// configuration: the first source carried a non-square pixel aspect ratio, and
// a graph that only normalizes the timebase let that ratio reach the encoder,
// which wrote it into the SPS/VUI. The measured consequence was avcC
// 33eca812… instead of the canonical 7201ce80….
func TestMergeNormalizesAnamorphicSourcesToTheCanonicalAVCC(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not installed", binary)
		}
	}
	dir := t.TempDir()
	square := writeMergeFixture(t, filepath.Join(dir, "square.mp4"), "1/1")
	anamorphic := writeMergeFixture(t, filepath.Join(dir, "anamorphic.mp4"), "16/15")

	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "anamorphic", Path: anamorphic, DurationMS: 2_000},
		{AssetID: "square", Path: square, DurationMS: 2_000},
	}}
	plan := clipsequence.Plan{Groups: []clipsequence.Group{{
		ID: "g", ClipIndexes: []int{0, 1}, Merged: true, DurationMS: 3_800,
		Transitions: []clipsequence.GroupTransition{{
			Preset: clipsequence.PresetFlashWhite, DurationMS: 200, FromClip: 0, ToClip: 1,
		}},
	}}}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{
		OutputDir:      dir,
		Encoder:        media.EncoderPolicy{Codec: media.CanonicalVideoCodec, Preset: media.CanonicalVideoPreset, CRF: media.CanonicalVideoCRF},
		CanonicalVideo: true,
	})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 {
		t.Fatalf("artifacts = %d, want 1", len(artifacts))
	}
	facts, err := assemblyready.ProbeVideo(context.Background(), "ffprobe", artifacts[0].Path)
	if err != nil {
		t.Fatalf("probe merged artifact: %v", err)
	}
	if facts.SARNum != 1 || facts.SARDen != 1 {
		t.Fatalf("merged SAR = %d:%d, want 1:1", facts.SARNum, facts.SARDen)
	}
	if !strings.EqualFold(facts.ExtradataSHA256, media.CanonicalVideoExtradataSHA256) {
		t.Fatalf("merged avcC = %s, want the canonical %s", facts.ExtradataSHA256, media.CanonicalVideoExtradataSHA256)
	}
}

// TestMergeRejectsAVerbatimCopyThatIsNotAssemblyReady proves the other half of
// the rule: a single-clip group is copied byte for byte, so its decoder
// configuration is the source's. The lane must refuse to publish an artifact
// it cannot certify instead of letting the foreign avcC travel downstream.
func TestMergeRejectsAVerbatimCopyThatIsNotAssemblyReady(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not installed", binary)
		}
	}
	dir := t.TempDir()
	anamorphic := writeMergeFixture(t, filepath.Join(dir, "anamorphic.mp4"), "16/15")
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "anamorphic", Path: anamorphic, DurationMS: 2_000},
	}}
	plan := clipsequence.Plan{Groups: []clipsequence.Group{{
		ID: "g", ClipIndexes: []int{0}, Merged: false, DurationMS: 2_000,
	}}}
	_, err := Merge(context.Background(), sequence, plan, Options{
		OutputDir:      dir,
		Encoder:        media.EncoderPolicy{Codec: media.CanonicalVideoCodec, Preset: media.CanonicalVideoPreset, CRF: media.CanonicalVideoCRF},
		CanonicalVideo: true,
	})
	if err == nil {
		t.Fatal("a copied artifact that is not assembly-ready must be refused")
	}
	if !strings.Contains(err.Error(), "non assembly-ready") {
		t.Fatalf("error = %v, want the certification failure named", err)
	}
}

// writeMergeFixture renders one two-second 1920x1080@24 deliverable source with
// the requested sample aspect ratio. It carries an AAC track because the merge
// bridge crossfades audio: a silent clip is not a merge input. The encoder block
// is the canonical one, so the only variable under test is the pixel geometry.
func writeMergeFixture(t *testing.T, path, sar string) string {
	t.Helper()
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=24:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-map", "0:v:0", "-map", "1:a:0",
		"-vf", "setsar=" + sar, "-c:a", "aac", "-b:a", "128k", "-shortest"}
	args = append(args, media.CanonicalVideoEncoderArgs()...)
	args = append(args, path)
	if output, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("write fixture %s: %v: %s", filepath.Base(path), err, output)
	}
	return path
}

// TestMergeCanonicalVideoRejectsANonCanonicalPolicy keeps the flag fail-closed:
// opting into canonical output with an NVENC policy must stop before any file
// is created, not silently emit a different SPS/PPS.
func TestMergeCanonicalVideoRejectsANonCanonicalPolicy(t *testing.T) {
	_, err := Merge(context.Background(), clipsequence.Sequence{}, clipsequence.Plan{}, Options{
		OutputDir:      t.TempDir(),
		Encoder:        media.EncoderPolicy{Codec: "h264_nvenc", Preset: "p1", CRF: 23},
		CanonicalVideo: true,
	})
	if err == nil {
		t.Fatal("a non-canonical encoder must be rejected")
	}
	if !strings.Contains(err.Error(), "canonical video requires") {
		t.Fatalf("error = %v, want the canonical lane named", err)
	}
}
