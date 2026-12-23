package script

import (
	"context"
	"strings"
	"testing"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type fakeRecentFailedSubmits struct {
	rows []RecentFailedSubmit
	err  error
}

func (f fakeRecentFailedSubmits) RecentFailedSubmits(context.Context, string, time.Time, int) ([]RecentFailedSubmit, error) {
	return f.rows, f.err
}

func duplicateRetryTestEnvelope() *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{Project: "whack100_goodbye_forever_timeline"}},
	}
}

func TestDuplicateRetryGuardBlocksThirdUnchangedSubmit(t *testing.T) {
	env := duplicateRetryTestEnvelope()
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	h := &HandlerGenerate{preflightRecentFailures: fakeRecentFailedSubmits{rows: []RecentFailedSubmit{
		{JobID: "job-1", PayloadSHA256: sha},
		{JobID: "job-2", PayloadSHA256: sha},
	}}}
	problems := h.duplicateRetryProblems(context.Background(), env)
	if len(problems) != 1 || !strings.Contains(problems[0], "DUPLICATE_RETRY_LIMIT") {
		t.Fatalf("third identical submit must be blocked: %v", problems)
	}
	if !strings.Contains(problems[0], sha[:16]) {
		t.Fatalf("problem must name the payload identity: %v", problems[0])
	}
}

func TestDuplicateRetryGuardAllowsChangedPayload(t *testing.T) {
	env := duplicateRetryTestEnvelope()
	h := &HandlerGenerate{preflightRecentFailures: fakeRecentFailedSubmits{rows: []RecentFailedSubmit{
		{JobID: "job-1", PayloadSHA256: "old"},
		{JobID: "job-2", PayloadSHA256: "old"},
	}}}
	if problems := h.duplicateRetryProblems(context.Background(), env); len(problems) != 0 {
		t.Fatalf("a changed payload starts a fresh budget: %v", problems)
	}
}

func TestDuplicateRetryGuardFailsClosedOnReaderError(t *testing.T) {
	h := &HandlerGenerate{preflightRecentFailures: fakeRecentFailedSubmits{err: context.DeadlineExceeded}}
	problems := h.duplicateRetryProblems(context.Background(), duplicateRetryTestEnvelope())
	if len(problems) != 1 || !strings.Contains(problems[0], "DUPLICATE_RETRY_UNVERIFIED") {
		t.Fatalf("an unverifiable budget must not silently pass: %v", problems)
	}
}
