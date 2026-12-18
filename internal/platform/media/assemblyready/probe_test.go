package assemblyready

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestProbeVideoMeasuresCanonicalGOPGrid(t *testing.T) {
	path := fakeFFprobe(t, gopPackets(120, map[int]bool{0: true, 48: true, 96: true}))
	facts, err := ProbeVideo(context.Background(), path, "/media/clip.mp4")
	if err != nil {
		t.Fatalf("ProbeVideo: %v", err)
	}
	if !facts.FirstFrameKeyframe || !facts.GOPAligned || !facts.ClosedGOP {
		t.Fatalf("GOP facts = %+v, want keyframe 0, aligned and closed", facts)
	}
	if facts.GOPFrames != kernelmedia.CanonicalVideoGOP {
		t.Fatalf("GOPFrames = %d, want %d", facts.GOPFrames, kernelmedia.CanonicalVideoGOP)
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("canonical clip reported %v", problems)
	}
}

func TestProbeVideoRejectsFractionalGOPGrid(t *testing.T) {
	// The last GOP boundary (frame 96) has no keyframe: a packet-copy window
	// that crosses it would start with a non-keyframe.
	path := fakeFFprobe(t, gopPackets(120, map[int]bool{0: true, 48: true}))
	facts, err := ProbeVideo(context.Background(), path, "/media/clip.mp4")
	if err != nil {
		t.Fatalf("ProbeVideo: %v", err)
	}
	if facts.GOPAligned || facts.ClosedGOP {
		t.Fatalf("GOP facts = %+v, want the missing 96 boundary to refuse the clip", facts)
	}
	if joined := strings.Join(facts.Deficiencies(), "; "); !strings.Contains(joined, "GOP non allineato") {
		t.Fatalf("deficiencies %q do not name the GOP grid", joined)
	}
}

func TestProbeVideoRejectsNonKeyframeFirstPacket(t *testing.T) {
	path := fakeFFprobe(t, gopPackets(48, map[int]bool{}))
	facts, err := ProbeVideo(context.Background(), path, "/media/clip.mp4")
	if err != nil {
		t.Fatalf("ProbeVideo: %v", err)
	}
	if facts.FirstFrameKeyframe || facts.ClosedGOP {
		t.Fatalf("GOP facts = %+v, want a non-keyframe first packet refused", facts)
	}
	if joined := strings.Join(facts.Deficiencies(), "; "); !strings.Contains(joined, "primo frame non keyframe") {
		t.Fatalf("deficiencies %q do not name the first frame", joined)
	}
}

func TestProbeVideoAcceptsShortSingleGOPClip(t *testing.T) {
	// A clip shorter than one GOP only has boundary 0; a single keyframe there
	// is a complete grid, not a missing measurement.
	path := fakeFFprobe(t, gopPackets(24, map[int]bool{0: true}))
	facts, err := ProbeVideo(context.Background(), path, "/media/clip.mp4")
	if err != nil {
		t.Fatalf("ProbeVideo: %v", err)
	}
	if !facts.GOPAligned || !facts.ClosedGOP || facts.GOPFrames != 0 {
		t.Fatalf("GOP facts = %+v, want a single-GOP aligned clip", facts)
	}
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("short canonical clip reported %v", problems)
	}
}

func fakeFFprobe(t *testing.T, packets string) string {
	t.Helper()
	stream := fmt.Sprintf(
		`{"codec_name":"h264","profile":"High","level":40,"width":1920,"height":1080,"pix_fmt":"yuv420p","has_b_frames":0,"avg_frame_rate":"24/1","r_frame_rate":"24/1","nb_read_frames":"%d","sample_aspect_ratio":"1:1","time_base":"1/90000","color_range":"tv","color_space":"bt709","color_transfer":"bt709","color_primaries":"bt709","field_order":"progressive","extradata_hash":"SHA256:%s"}`,
		strings.Count(packets, `"flags"`),
		kernelmedia.CanonicalVideoExtradataSHA256)
	body := `{"streams":[` + stream + `],"packets":` + packets + `}`
	path := filepath.Join(t.TempDir(), "ffprobe")
	script := "#!/bin/sh\ncat <<'JSON'\n" + body + "\nJSON\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ffprobe: %v", err)
	}
	return path
}

func gopPackets(frames int, keyframes map[int]bool) string {
	var b strings.Builder
	b.WriteByte('[')
	for index := 0; index < frames; index++ {
		if index > 0 {
			b.WriteByte(',')
		}
		flags := "__ "
		if keyframes[index] {
			flags = "K__"
		}
		fmt.Fprintf(&b, `{"flags":%q,"pts_time":"0.000000"}`, flags)
	}
	b.WriteByte(']')
	return b.String()
}
