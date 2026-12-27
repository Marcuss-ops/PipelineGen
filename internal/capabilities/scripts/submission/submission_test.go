package submission

import (
	"testing"
	"time"
)

func TestSubmissionCommitCarriesIdentity(t *testing.T) {
	commit := SubmissionCommit{
		JobID: "job-1", RunID: "run-1",
		PayloadHash: "abc", IdempotencyKey: "key-1",
		CreatedAt: time.Now(),
	}
	if commit.JobID == "" || commit.RunID == "" || commit.PayloadHash == "" || commit.IdempotencyKey == "" {
		t.Fatalf("commit identity incomplete: %+v", commit)
	}
}
