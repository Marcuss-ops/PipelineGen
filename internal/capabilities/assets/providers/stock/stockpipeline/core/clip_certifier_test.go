package core

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func TestAssemblyReadyClipCertifierNormalizesOneFramePTSOffset(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath(assemblyready.FFprobePath(ffmpeg))
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	dir := t.TempDir()
	canonical := filepath.Join(dir, "canonical.mp4")
	shifted := filepath.Join(dir, "shifted.mp4")
	args := []string{"-nostdin", "-y", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=24", "-t", "2"}
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args, canonical)
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate canonical fixture: %v\n%s", err, output)
	}
	args = []string{"-nostdin", "-y", "-v", "error", "-i", canonical, "-c", "copy", "-output_ts_offset", "0.021", shifted}
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("offset fixture PTS: %v\n%s", err, output)
	}
	before, err := assemblyready.ProbeVideo(context.Background(), ffprobe, shifted)
	if err != nil {
		t.Fatalf("probe shifted fixture: %v", err)
	}
	if before.FirstPacketPTSTime == 0 {
		t.Fatalf("fixture first packet PTS = 0, expected a nonzero offset: %+v", before)
	}
	facts, err := (assemblyReadyClipCertifier{ffmpegPath: ffmpeg}).CertifyClip(context.Background(), shifted)
	if err != nil {
		t.Fatalf("CertifyClip: %v", err)
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("normalized facts still have deficiencies: %v", problems)
	}
	if facts.FirstPacketPTSTime != 0 || !facts.FirstPacketPTSKnown {
		t.Fatalf("first packet facts = known:%v pts:%f; want measured zero", facts.FirstPacketPTSKnown, facts.FirstPacketPTSTime)
	}
}
