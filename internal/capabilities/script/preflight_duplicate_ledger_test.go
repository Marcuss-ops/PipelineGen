package script

import (
	"context"
	"strings"
	"testing"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type fakeSubmissionLedger struct {
	calls   int
	records []SubmissionRecord
}

func (f *fakeSubmissionLedger) RecentFailedSubmits(context.Context, string, time.Time, int) ([]RecentFailedSubmit, error) {
	return nil, nil
}

func (f *fakeSubmissionLedger) RecentSubmits(context.Context, string, time.Time, int) ([]SubmissionRecord, error) {
	f.calls++
	return f.records, nil
}

func TestDuplicateProblemsUsesOneLedgerCallPerProject(t *testing.T) {
	env := duplicateRetryTestEnvelope()
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	ledger := &fakeSubmissionLedger{records: []SubmissionRecord{
		{JobID: "job-1", Status: "FAILED", PayloadSHA256: sha},
		{JobID: "job-2", Status: "CANCELLED", PayloadSHA256: sha},
	}}
	h := &HandlerGenerate{preflightRecentFailures: ledger}
	problems := h.duplicateProblems(context.Background(), env, sha)
	if ledger.calls != 1 {
		t.Fatalf("ledger calls = %d, want 1", ledger.calls)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "DUPLICATE_RETRY_LIMIT:") {
		t.Fatalf("problems = %v, want DUPLICATE_RETRY_LIMIT", problems)
	}
}

func TestDuplicateProblemsClassifiesActiveAndSucceeded(t *testing.T) {
	env := duplicateRetryTestEnvelope()
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	for _, tc := range []struct {
		status string
		prefix string
	}{
		{"RUNNING", "DUPLICATE_PAYLOAD_ACTIVE:"},
		{"SUCCEEDED", "DUPLICATE_PAYLOAD_SUCCEEDED:"},
	} {
		ledger := &fakeSubmissionLedger{records: []SubmissionRecord{
			{JobID: "job-1", Status: tc.status, PayloadSHA256: sha},
		}}
		h := &HandlerGenerate{preflightRecentFailures: ledger}
		problems := h.duplicateProblems(context.Background(), env, sha)
		if len(problems) != 1 || !strings.HasPrefix(problems[0], tc.prefix) {
			t.Fatalf("status=%s problems=%v, want %s", tc.status, problems, tc.prefix)
		}
	}
}
