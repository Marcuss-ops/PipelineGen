package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// TestExtractionPathsProbeTheClipOnce pins TP-15: the facts measured by
// certifyCanonicalPublishWithFacts are handed to Step 9 instead of triggering a
// second ffprobe -count_frames decode of the same bytes.
func TestExtractionPathsProbeTheClipOnce(t *testing.T) {
	dir := t.TempDir()
	countFile := filepath.Join(dir, "ffprobe-calls")
	stream := fmt.Sprintf(
		`{"codec_name":"h264","profile":"High","level":40,"width":1920,"height":1080,"pix_fmt":"yuv420p","has_b_frames":0,"avg_frame_rate":"24/1","r_frame_rate":"24/1","duration":"1.000000","nb_read_frames":"24","sample_aspect_ratio":"1:1","time_base":"1/90000","color_range":"tv","color_space":"bt709","color_transfer":"bt709","color_primaries":"bt709","field_order":"progressive","extradata_hash":"SHA256:%s"}`,
		kernelmedia.CanonicalVideoExtradataSHA256)
	var packets []string
	for i := 0; i < 24; i++ {
		flags := "__ "
		if i == 0 {
			flags = "K__"
		}
		packets = append(packets, fmt.Sprintf(`{"flags":%q,"pts_time":"0.000000"}`, flags))
	}
	body := `{"streams":[` + stream + `],"packets":[` + strings.Join(packets, ",") + `]}`
	ffprobe := filepath.Join(dir, "ffprobe")
	script := "#!/bin/sh\necho x >> " + countFile + "\ncat <<'JSON'\n" + body + "\nJSON\n"
	if err := os.WriteFile(ffprobe, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ffprobe: %v", err)
	}
	ffmpeg := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(ffmpeg, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write dummy ffmpeg: %v", err)
	}
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("tp-15-clip-bytes"), 0o644); err != nil {
		t.Fatalf("write clip: %v", err)
	}

	uc := &ProcessYouTubeSegmentUseCase{
		core:  ProcessSegmentCoreDeps{Hash: realHashService{}, Log: zap.NewNop()},
		media: ProcessSegmentMediaDeps{FFmpegPath: ffmpeg},
	}
	clipHash, err := realHashService{}.SHA256File(clip)
	if err != nil {
		t.Fatalf("hash clip: %v", err)
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{LocalPath: clip, Filename: "clip.mp4", ContentSHA256: clipHash},
	}
	path, hash, facts, err := uc.certifyCanonicalPublishWithFacts(context.Background(), out, "yt_clip", clip, clipHash)
	if err != nil {
		t.Fatalf("certifyCanonicalPublishWithFacts: %v", err)
	}
	if path != clip || hash != clipHash {
		t.Fatalf("certify path/hash = %q/%q, want unchanged %q/%q", path, hash, clip, clipHash)
	}
	if facts.FrameCount != 24 {
		t.Fatalf("certify facts = %+v, want 24 measured frames", facts)
	}
	if got := probeCallCount(t, countFile); got != 1 {
		t.Fatalf("ffprobe invocations after certification = %d, want 1", got)
	}

	metadata := uc.measureAssemblyFactsWithFacts(context.Background(), "yt_clip", clip, facts)
	if got := probeCallCount(t, countFile); got != 1 {
		t.Fatalf("ffprobe invocations after Step 9 handoff = %d, want 1 (no second decode)", got)
	}
	if metadata[assemblyready.MetaVideoProbe] != assemblyready.ProbeToolFFprobe {
		t.Fatalf("metadata missing probe marker: %v", metadata)
	}
	if metadata[assemblyready.MetaVideoFrameCount] != "24" {
		t.Fatalf("metadata frame count = %q, want 24", metadata[assemblyready.MetaVideoFrameCount])
	}
}

func probeCallCount(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read probe count: %v", err)
	}
	return strings.Count(string(raw), "\n")
}
