package media

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// TestCP14ReproducesLegacyReceiptLoss is the deterministic reproduction the
// CP-14 ticket asks for: before the fix, CommitTxRaw rebuilt metadata_json
// from the incoming map and the UPSERT overwrote folder_id/folder_path with
// excluded values. A partial replay after job_deferred therefore erased a
// receipt that was valid for the exact same bytes.
func TestCP14ReproducesLegacyReceiptLoss(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "folder-original", "Clips/Malanga/20261222", "")
	prev.Receipt = testReceipt(testCertSHA, true)

	// The old committer did not read the previous row for certification: a
	// later descriptive-only commit arrived with just duration_us and an
	// empty folder, and the SQL wrote excluded.* verbatim.
	legacyIncoming := map[string]any{"duration_us": float64(5_000_000)}
	legacyFolderID, legacyFolderPath := "", ""
	encoded, err := json.Marshal(legacyIncoming)
	if err != nil {
		t.Fatal(err)
	}
	restored := newCertificationSnapshot(testCertSHA, legacyFolderID, legacyFolderPath, string(encoded))
	if restored.Receipt != nil {
		t.Fatal("the legacy reproduction unexpectedly kept the receipt")
	}
	if restored.FolderID != "" || restored.FolderPath != "" {
		t.Fatal("the legacy reproduction unexpectedly preserved the folder")
	}
}

// TestCP14TenPartialReplaysKeepReceipt applies the fixed merge ten times to
// the same asset, each time starting from the metadata written by the previous
// commit. This is the unit-level equivalent of the CP-01 "10 commit ripetuti"
// acceptance criterion and of the 225 deferral replays in the six batches.
func TestCP14TenPartialReplaysKeepReceipt(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "folder-original", "Clips/Malanga/20261222", "")
	prev.Receipt = testReceipt(testCertSHA, true)
	metadata := map[string]any{}

	for i := 0; i < 10; i++ {
		incoming := map[string]any{"duration_us": float64(5_000_000 + i)}
		merge, err := mergeCanonicalCertification(prev, incoming, testCertSHA)
		if err != nil {
			t.Fatalf("replay %d: %v", i, err)
		}
		if merge.Decision != "receipt_kept" {
			t.Fatalf("replay %d decision=%q", i, merge.Decision)
		}
		receipt, ok := incoming["copyright_receipt"].(*kernelmedia.TransformReceipt)
		if !ok || receipt.OutputSHA256 != testCertSHA {
			t.Fatalf("replay %d lost the receipt: %#v", i, incoming["copyright_receipt"])
		}
		encoded, err := json.Marshal(incoming)
		if err != nil {
			t.Fatal(err)
		}
		metadata = map[string]any{}
		if err := json.Unmarshal(encoded, &metadata); err != nil {
			t.Fatal(err)
		}
		prev = newCertificationSnapshot(testCertSHA, "folder-original", "Clips/Malanga/20261222", string(encoded))
		if prev.Receipt == nil {
			t.Fatalf("replay %d: stored metadata has no receipt", i)
		}
	}
}

// TestCP14PolicyRejectsNewBytesWithoutProof pins the fail-closed half of the
// reproduction: once a caller declares certification mandatory, new bytes
// cannot be committed with a partial metadata map.
func TestCP14PolicyRejectsNewBytesWithoutProof(t *testing.T) {
	prev := newCertificationSnapshot(testCertSHA, "", "", "")
	prev.Receipt = testReceipt(testCertSHA, true)

	_, err := mergeCanonicalCertificationWithPolicy(prev, map[string]any{"duration_us": float64(5)}, testCertSHA2, true)
	if !errors.Is(err, asset.ErrCertificationWithoutReceipt) {
		t.Fatalf("err=%v, want ErrCertificationWithoutReceipt", err)
	}

	withProof := map[string]any{"copyright_receipt": testReceipt(testCertSHA2, false)}
	merge, err := mergeCanonicalCertificationWithPolicy(prev, withProof, testCertSHA2, true)
	if err != nil {
		t.Fatal(err)
	}
	if merge.Decision != "receipt_replaced" || merge.Reason != "new_bytes" {
		t.Fatalf("decision=%q reason=%q", merge.Decision, merge.Reason)
	}
	if len(merge.DropMeasureKeys) == 0 {
		t.Fatal("stale byte-scoped measures were not invalidated")
	}
}
