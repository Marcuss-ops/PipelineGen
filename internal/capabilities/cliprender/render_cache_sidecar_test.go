package cliprender

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
)

// TestCacheCompletedRenderStoresTheSidecarBundle is the A → cache half of the
// ticket-16 reuse contract: after a sidecar render is published, the cache row
// must carry the certified ASS locator, otherwise destination B can only fall
// back to a full GPU render.
func TestCacheCompletedRenderStoresTheSidecarBundle(t *testing.T) {
	assPath := filepath.Join(t.TempDir(), "subtitles.ass")
	if err := os.WriteFile(assPath, []byte("[Script Info]\nTitle: cached bundle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sha, size, err := digest.SHA256File(assPath)
	if err != nil {
		t.Fatal(err)
	}

	req := &RenderRequest{SourceAssetID: "asset-sidecar"}
	req.Normalize()
	req.Transcript.Language = "it"
	req.Subtitles = &SubtitlesSpec{Enabled: true, Mode: SubtitlesModeSidecar, StyleID: "montserrat"}

	prepared := &Prepared{
		Source:     &MaterializedAsset{AssetID: "asset-sidecar", Title: "Certified Clip", SHA256: strings.Repeat("a", 64)},
		Transcript: &TranscriptResult{Language: "it"},
		Contract:   &ResolvedContract{},
	}
	outcome := &RenderOutcome{
		StorageKey: "renders/a.mp4", ArtifactURL: "https://objectstore/renders/a.mp4",
		ContentType: "video/mp4", SHA256: strings.Repeat("b", 64), SizeBytes: 2048,
		DurationSec: 3, Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		Backend: BackendChrononVulkan,
	}
	publication := &RenderPublishResult{AssetID: "cliprender_asset_a", DeliveryStatus: "pending"}
	cache := newMemoryRenderCache()
	worker := &Worker{renderCache: cache, log: zap.NewNop()}
	worker.cacheCompletedRender(context.Background(), req, prepared, &SubtitleArtifact{
		Mode: SubtitlesModeSidecar, StyleID: "montserrat", LocalPath: assPath, SHA256: sha,
	}, outcome, publication)

	fp, err := req.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	rec, err := cache.Get(context.Background(), fp)
	if err != nil || rec == nil {
		t.Fatalf("cache row = %+v, err=%v", rec, err)
	}
	if len(rec.Sidecars) != 1 {
		t.Fatalf("cached sidecars = %+v, want the ASS bundle", rec.Sidecars)
	}
	sidecar := rec.Sidecars[0]
	if sidecar.Kind != "subtitle_ass" || sidecar.Format != "ass" || sidecar.Language != "it" || sidecar.StyleID != "montserrat" {
		t.Fatalf("cached sidecar identity = %+v", sidecar)
	}
	if sidecar.LocalPath != assPath || sidecar.SHA256 != sha || sidecar.SizeBytes != size {
		t.Fatalf("cached sidecar locator = %+v, want %s (%d bytes, sha %s)", sidecar, assPath, size, sha)
	}
}

// TestCacheCompletedRenderSkipsUncertifiedSidecar keeps the fail-safe: without
// a local certified ASS there is nothing a later reuse could republish, so the
// row must carry no sidecar entry (and destination B re-renders).
func TestCacheCompletedRenderSkipsUncertifiedSidecar(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "asset-sidecar"}
	req.Normalize()
	req.Subtitles = &SubtitlesSpec{Enabled: true, Mode: SubtitlesModeSidecar, StyleID: "montserrat"}
	prepared := &Prepared{Source: &MaterializedAsset{Title: "Clip"}, Transcript: &TranscriptResult{Language: "it"}}
	outcome := &RenderOutcome{ArtifactURL: "https://objectstore/a.mp4", SHA256: strings.Repeat("b", 64), SizeBytes: 2048, Backend: BackendChrononVulkan}
	publication := &RenderPublishResult{AssetID: "asset-a", DeliveryStatus: "pending"}
	cache := newMemoryRenderCache()
	worker := &Worker{renderCache: cache, log: zap.NewNop()}
	worker.cacheCompletedRender(context.Background(), req, prepared, &SubtitleArtifact{
		Mode: SubtitlesModeSidecar, StyleID: "montserrat", LocalPath: filepath.Join(t.TempDir(), "missing.ass"), SHA256: strings.Repeat("c", 64),
	}, outcome, publication)

	fp, _ := req.Fingerprint()
	rec, err := cache.Get(context.Background(), fp)
	if err != nil || rec == nil {
		t.Fatalf("cache row = %+v, err=%v", rec, err)
	}
	if len(rec.Sidecars) != 0 {
		t.Fatalf("uncertified sidecar was cached: %+v", rec.Sidecars)
	}
}
