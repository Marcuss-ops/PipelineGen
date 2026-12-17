package media

import (
	"encoding/json"
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestMetadataPatchPersistsCopyrightReceiptAsCanonicalKey(t *testing.T) {
	receipt := &kernelmedia.TransformReceipt{
		ProfileRevision: kernelmedia.CopyrightProfileRevision,
		ZoomPercent:     5, Mirror: true, OldTVAudio: true,
		VideoFilterApplied: true, AudioFilterApplied: true,
		AudioStatus: "applied", OutputSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	out := map[string]any{}
	metadataPatchFromCanonical(youtubetypes.CanonicalClipMetadata{
		ContentHash:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CopyrightReceipt: receipt,
	}, out)
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	got, ok := decoded["copyright_receipt"].(map[string]any)
	if !ok || got["profile_revision"] != "copyright.v1" || got["audio_status"] != "applied" {
		t.Fatalf("copyright_receipt missing/drifted: %s", raw)
	}
	// Nil receipt must not emit an empty key (sparse enrichment preserves the
	// receipt already stored via jsonb merge).
	out2 := map[string]any{}
	metadataPatchFromCanonical(youtubetypes.CanonicalClipMetadata{}, out2)
	if _, exists := out2["copyright_receipt"]; exists {
		t.Fatalf("nil receipt emitted key: %+v", out2)
	}
}

// TestCommitRequestPersistsCopyrightReceipt pins the insertion path: the
// ClipAsset receipt must survive buildYouTubeCommitRequest → TypedMetadata →
// media_assets.metadata_json, not only the later metadata patch path.
func TestCommitRequestPersistsCopyrightReceipt(t *testing.T) {
	receipt := &kernelmedia.TransformReceipt{
		ProfileRevision: kernelmedia.CopyrightProfileRevision,
		ZoomPercent:     5, Mirror: true, OldTVAudio: true,
		VideoFilterApplied: true, AudioFilterApplied: true,
		AudioStatus: "applied", OutputSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	req, err := buildYouTubeCommitRequest("yt_VID_0_5_v1", youtubetypes.ClipAsset{
		ID: "yt_VID_0_5_v1", VideoID: "VID", ContentSHA256: receipt.OutputSHA256,
		Metadata: youtubetypes.CanonicalClipMetadata{
			ClipID: "yt_VID_0_5_v1", VideoID: "VID", CopyrightReceipt: receipt,
			ClipStartSec: 0, ClipEndSec: 5, ClipDurationSec: 5,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(req.Metadata.ToMap())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	got, ok := decoded["copyright_receipt"].(map[string]any)
	if !ok || got["profile_revision"] != "copyright.v1" || got["output_sha256"] != receipt.OutputSHA256 {
		t.Fatalf("copyright_receipt missing from commit metadata: %s", raw)
	}
}
