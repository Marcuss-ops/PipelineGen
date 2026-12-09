package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func batchFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "deliverables.json")
	doc := &deliverablesFile{
		Version: deliverablesVersion, Batch: "b1", Project: "p1",
		RequestedCount: 3, CreatedAt: "2026-12-09T00:00:00Z",
		Delivered: []deliverable{},
	}
	if err := saveDeliverables(path, doc); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDeliverablesRecordRequiresVerifiableIdentity(t *testing.T) {
	path := batchFixture(t)
	doc, err := loadDeliverables(path)
	if err != nil {
		t.Fatal(err)
	}
	doc.Delivered = append(doc.Delivered, deliverable{Slot: 1, JobID: "job-1", DriveFileID: "", SHA256: strings.Repeat("a", 64), DurationS: 1985})
	if err := validateDeliverables(doc); err == nil || !strings.Contains(err.Error(), "not delivered") {
		t.Fatalf("validation = %v, want a missing drive_file_id refusal", err)
	}
}

func TestDeliverablesRejectDuplicateAndOutOfRangeSlots(t *testing.T) {
	path := batchFixture(t)
	doc, _ := loadDeliverables(path)
	ok := deliverable{Slot: 1, JobID: "job-1", DriveFileID: "drive-1", SHA256: strings.Repeat("a", 64), DurationS: 120}
	doc.Delivered = []deliverable{ok, ok}
	if err := validateDeliverables(doc); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("validation = %v, want duplicate-slot refusal", err)
	}
	doc.Delivered = []deliverable{{Slot: 4, JobID: "job-2", DriveFileID: "d", SHA256: strings.Repeat("b", 64), DurationS: 60}}
	if err := validateDeliverables(doc); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("validation = %v, want out-of-range refusal", err)
	}
}

func TestVerifyDeliverablesTreeRejectsDuplicateSlots(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "batch-a", "deliverables.json")
	if err := saveDeliverables(good, &deliverablesFile{
		Version: deliverablesVersion, Batch: "a", Project: "p", RequestedCount: 1,
		Delivered: []deliverable{{Slot: 1, JobID: "j", DriveFileID: "d", SHA256: strings.Repeat("a", 64), DurationS: 10}},
	}); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "batch-b", "deliverables.json")
	if err := os.MkdirAll(filepath.Dir(bad), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(`{"version":1,"batch":"b","project":"p","requested_count":1,"delivered":[{"slot":1,"job_id":"j","drive_file_id":"d","sha256":"`+strings.Repeat("b", 64)+`","duration_s":10},{"slot":1,"job_id":"j2","drive_file_id":"d2","sha256":"`+strings.Repeat("c", 64)+`","duration_s":10}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	checked, problems, err := verifyDeliverablesTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 2 {
		t.Fatalf("checked = %d, want 2", checked)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "twice") {
		t.Fatalf("problems = %v, want exactly the duplicate-slot ledger", problems)
	}
}

func TestBatchStatusIsRedWhileASlotIsMissing(t *testing.T) {
	path := batchFixture(t)
	if code := cmdBatchStatus([]string{"--path", path, "--json"}); code != exitFailure {
		t.Fatalf("status code = %d, want %d while 3 slots are missing", code, exitFailure)
	}
	doc, _ := loadDeliverables(path)
	doc.Delivered = []deliverable{
		{Slot: 1, JobID: "j1", DriveFileID: "d1", SHA256: strings.Repeat("a", 64), DurationS: 100},
		{Slot: 2, JobID: "j2", DriveFileID: "d2", SHA256: strings.Repeat("b", 64), DurationS: 100},
		{Slot: 3, JobID: "j3", DriveFileID: "d3", SHA256: strings.Repeat("c", 64), DurationS: 100},
	}
	if err := saveDeliverables(path, doc); err != nil {
		t.Fatal(err)
	}
	if code := cmdBatchStatus([]string{"--path", path, "--json"}); code != exitOK {
		t.Fatalf("status code = %d, want 0 when every slot is delivered", code)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded deliverablesFile
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Delivered) != 3 {
		t.Fatalf("delivered = %d", len(decoded.Delivered))
	}
}
