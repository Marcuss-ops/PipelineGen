package remotejob

import (
	"errors"
	"strings"
	"testing"
)

func TestSpoolCASConflictIsStructuredButNeverASuccess(t *testing.T) {
	if !spoolCASConflict("mark spool ready: lifecycle CAS conflict") {
		t.Fatal("CAS conflict message not classified")
	}
	if spoolCASConflict("finalized asset not admitted") {
		t.Fatal("unrelated admission failure classified as CAS conflict")
	}
	client := &Client{}
	_, err := client.spoolConflictResult("job-1", jobEnvelope{Status: "FAILED", Error: "mark spool ready: lifecycle CAS conflict"})
	if !errors.Is(err, ErrRemoteSpoolCASConflict) {
		t.Fatalf("err = %v, want typed CAS conflict", err)
	}
	var conflict *RemoteSpoolCASConflict
	if !errors.As(err, &conflict) || conflict.JobID != "job-1" || conflict.Code != "LIFECYCLE_CAS_CONFLICT" {
		t.Fatalf("conflict details missing: %#v", conflict)
	}
	if !strings.Contains(err.Error(), "phase=upload_spool_ready") {
		t.Fatalf("error lacks upload phase: %v", err)
	}
}
