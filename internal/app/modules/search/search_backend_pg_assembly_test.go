package search

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

func TestMediaCandidateCarriesMeasuredAssemblyFacts(t *testing.T) {
	facts := assemblyready.VideoFacts{
		Codec: "h264", Profile: "high", Level: 41,
		HasBFrames: 2, Width: 1920, Height: 1080,
		PixelFormat: "yuv420p", FPSNum: 25, FPSDen: 1,
		ExtradataSHA256: "abc123", SARNum: 1, SARDen: 1,
		TimeBaseNum: 1, TimeBaseDen: 12800,
		ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
		FieldOrder: "progressive", GOPFrames: 50, GOPAligned: false, FirstFrameKeyframe: true, ClosedGOP: false,
	}
	raw, err := json.Marshal(facts.Metadata())
	if err != nil {
		t.Fatal(err)
	}
	rec := &pgmedia.MediaAssetRecord{
		ID: "asset-1", Name: "clip", MediaType: "video", DurationMS: 61_000,
		MetadataJSON: string(raw),
	}
	candidate := mediaCandidate(rec, 0.5)
	if candidate.AssemblyReady == nil || *candidate.AssemblyReady {
		t.Fatalf("assembly_ready = %v, want measured false", candidate.AssemblyReady)
	}
	if !strings.Contains(candidate.AssemblyReadyReason, "b_frames=2") {
		t.Fatalf("reason = %q, want the b-frame deficiency", candidate.AssemblyReadyReason)
	}
	if candidate.HasBFrames != 2 || candidate.ExtradataSHA256 != "abc123" || candidate.DurationMs != 61_000 {
		t.Fatalf("facts not projected: %+v", candidate)
	}
	if candidate.Width != 1920 || candidate.Height != 1080 || candidate.FPS != "25/1" {
		t.Fatalf("geometry/fps not projected: %+v", candidate)
	}
}

func TestMediaCandidateLeavesUnmeasuredReadinessUnknown(t *testing.T) {
	rec := &pgmedia.MediaAssetRecord{ID: "legacy", Name: "old", MetadataJSON: `{"size_bytes":"10"}`}
	candidate := mediaCandidate(rec, 1)
	if candidate.AssemblyReady != nil {
		t.Fatalf("assembly_ready = %v, want nil (unknown is not ready)", *candidate.AssemblyReady)
	}
	if candidate.AssemblyReadyReason != "" {
		t.Fatalf("reason = %q, want empty for an unmeasured row", candidate.AssemblyReadyReason)
	}
}
