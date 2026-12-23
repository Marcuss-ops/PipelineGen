package scriptpreflight

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/operator"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// TestScriptAssetPreflightGateReusesCertificateCacheAcrossPreflights pins the
// TP-15 preflight regression: two consecutive preflights on the same local
// asset resolve the certificate from the shared assemblyready cache (L1/L2),
// never from a second private map, so ffprobe runs once.
func TestScriptAssetPreflightGateReusesCertificateCacheAcrossPreflights(t *testing.T) {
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
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	clip := filepath.Join(dir, "preflight-clip.mp4")
	if err := os.WriteFile(clip, []byte("preflight-cache-bytes"), 0o644); err != nil {
		t.Fatalf("write clip: %v", err)
	}
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{
			ID: "clip-preflight-cache", MediaType: "video",
			LifecycleState: "ACTIVE", AssetState: "READY", HasLocalFile: true,
		},
		Locations: []*asset.Location{{LocationKind: asset.LocationKindLocal, URI: "file://" + clip, IsPrimary: true}},
	}
	gate := NewScriptAssetPreflightGate(preflightInventoryStub{inspection: inspection})

	first, found, err := gate.PreflightAssetFacts(context.Background(), "clip-preflight-cache")
	if err != nil || !found {
		t.Fatalf("first PreflightAssetFacts found=%v err=%v", found, err)
	}
	second, found, err := gate.PreflightAssetFacts(context.Background(), "clip-preflight-cache")
	if err != nil || !found {
		t.Fatalf("second PreflightAssetFacts found=%v err=%v", found, err)
	}
	if got := strings.Count(mustRead(t, countFile), "\n"); got != 1 {
		t.Fatalf("ffprobe invocations across two preflights = %d, want 1", got)
	}
	for i, fact := range []struct {
		sha        string
		frames     int64
		ready      *bool
		widthLabel string
	}{{first.LocalFileSHA256, first.FrameCount, first.VideoAssemblyReady, "first"}, {second.LocalFileSHA256, second.FrameCount, second.VideoAssemblyReady, "second"}} {
		if len(fact.sha) != 64 {
			t.Fatalf("%s LocalFileSHA256 = %q, want 64-hex content hash", fact.widthLabel, fact.sha)
		}
		if fact.frames != 24 {
			t.Fatalf("%s FrameCount = %d, want 24 from the cached certificate", fact.widthLabel, fact.frames)
		}
		if fact.ready == nil || !*fact.ready {
			t.Fatalf("%s VideoAssemblyReady = %v, want true", fact.widthLabel, fact.ready)
		}
		if fact.sha != second.LocalFileSHA256 {
			t.Fatalf("preflight calls returned different SHA: %q vs %q", fact.sha, second.LocalFileSHA256)
		}
		_ = i
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
