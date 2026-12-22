package media

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

const testCertSHA = "1111111111111111111111111111111111111111111111111111111111111111"
const testCertSHA2 = "2222222222222222222222222222222222222222222222222222222222222222"

func testReceipt(sha string, mirror bool) *kernelmedia.TransformReceipt {
	return &kernelmedia.TransformReceipt{
		ProfileRevision: kernelmedia.CopyrightProfileRevision,
		ZoomPercent:     5, Mirror: mirror, OldTVAudio: true,
		VideoFilterApplied: true, AudioFilterApplied: true,
		AudioStatus: "applied", OutputSHA256: sha,
	}
}

func TestMergeCanonicalCertificationKeepsReceiptOnPartialReplay(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "folder-1", "Clips/A", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	incoming := map[string]any{"duration_us": float64(5000000)}

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_kept" || got.Reason != "same_sha" {
		t.Fatalf("decision=%q reason=%q", got.Decision, got.Reason)
	}
	receipt, ok := incoming["copyright_receipt"].(*kernelmedia.TransformReceipt)
	if !ok || receipt.OutputSHA256 != testCertSHA {
		t.Fatalf("receipt not preserved: %#v", incoming["copyright_receipt"])
	}
}

func TestMergeCanonicalCertificationEquivalentReceiptIsIdempotent(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	incoming := map[string]any{"copyright_receipt": testReceipt(testCertSHA, true)}

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_kept" {
		t.Fatalf("decision=%q", got.Decision)
	}
}

func TestMergeCanonicalCertificationConflictsOnDifferentReceiptSameSHA(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	incoming := map[string]any{"copyright_receipt": testReceipt(testCertSHA, false)}

	_, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
	if !errors.Is(err, asset.ErrCertificationConflict) {
		t.Fatalf("err=%v, want ErrCertificationConflict", err)
	}
}

func TestMergeCanonicalCertificationDropsStaleMeasuresOnNewBytes(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	incoming := map[string]any{
		"duration_us":          float64(5000000),
		"frame_count":          float64(120),
		"indexed_content_hash": testCertSHA,
		"copyright_receipt":    testReceipt(testCertSHA2, true),
	}

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_replaced" || got.Reason != "new_bytes" {
		t.Fatalf("decision=%q reason=%q", got.Decision, got.Reason)
	}
	for _, key := range byteIdentityMeasureKeys {
		if _, exists := incoming[key]; exists {
			t.Fatalf("stale measure key %q survived new bytes", key)
		}
	}
}

func TestMergeCanonicalCertificationDropsReceiptWhenBytesChangeWithoutProof(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	incoming := map[string]any{"title": "new cut"}

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_dropped" || got.Reason != "new_bytes" {
		t.Fatalf("decision=%q reason=%q", got.Decision, got.Reason)
	}
	if _, exists := incoming["copyright_receipt"]; exists {
		t.Fatal("stale receipt kept on new bytes")
	}
}

func TestMergeCanonicalCertificationRejectsStringReceipt(t *testing.T) {
	raw, err := json.Marshal(testReceipt(testCertSHA, true))
	if err != nil {
		t.Fatal(err)
	}
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	incoming := map[string]any{"copyright_receipt": string(raw)}

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_dropped" {
		t.Fatalf("string receipt accepted: %q", got.Decision)
	}
}

func TestMergeCanonicalCertificationRepairsInvalidStoredShape(t *testing.T) {
	raw, _ := json.Marshal(testReceipt(testCertSHA, true))
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.ReceiptInvalidShape = true
	incoming := map[string]any{"copyright_receipt": map[string]any{
		"profile_revision":     kernelmedia.CopyrightProfileRevision,
		"output_sha256":        testCertSHA,
		"zoom_percent":         float64(5),
		"mirror":               true,
		"old_tv_audio":         true,
		"video_filter_applied": true,
		"audio_filter_applied": true,
		"audio_status":         "applied",
	}}
	_ = raw

	got, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != "receipt_replaced" || got.Reason != "invalid_shape" {
		t.Fatalf("decision=%q reason=%q", got.Decision, got.Reason)
	}
	if _, ok := incoming["copyright_receipt"].(*kernelmedia.TransformReceipt); !ok {
		t.Fatalf("receipt not normalised to struct: %#v", incoming["copyright_receipt"])
	}
}

func TestNewCertificationSnapshotParsesObjectReceipt(t *testing.T) {
	receipt := testReceipt(testCertSHA, true)
	raw, _ := json.Marshal(map[string]any{"copyright_receipt": receipt})
	snap := newCertificationSnapshot(testCertSHA, "f", "p", string(raw))
	if snap.Receipt == nil || snap.Receipt.OutputSHA256 != testCertSHA {
		t.Fatalf("snap receipt=%#v", snap.Receipt)
	}
	if snap.ReceiptInvalidShape {
		t.Fatal("valid object marked invalid")
	}
}
