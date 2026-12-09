package scriptgeneration

import (
	"context"
	"strings"
	"testing"
)

// TestFailedReceiptWithAVerifiedArtifactIsRecoveredBeforeRotation pins the
// durable half of artifact-first: a FAILED receipt that carries a SHA is
// re-attached once, and a recovered SUCCEEDED receipt is adopted instead of
// archiving the identity and starting a second render.
func TestFailedReceiptWithAVerifiedArtifactIsRecoveredBeforeRotation(t *testing.T) {
	const runID = "run-artifact-first"
	sha := strings.Repeat("a", 64)
	submitter := &stubStaleThenFresh{
		attachResult: RemoteFinalJobResult{
			JobID: "master-v6", Status: "SUCCEEDED", RecoveredFrom: "FAILED",
			ArtifactURL: "velox-drive://final", SHA256: sha,
		},
	}
	result := &GenerateResult{RemoteFinalJob: &RemoteFinalJobResult{
		JobID: "master-v6", Status: "FAILED", SHA256: sha,
	}}
	runner, repo := newFinalJobRunner(submitter, runID, nil)

	if ok := runner.submitFinalJob(context.Background(), runID, defaultTestRequest(), result); !ok {
		t.Fatal("a FAILED receipt with a verified artifact must be adopted, not rotated")
	}
	if len(submitter.attachCalls) != 1 || submitter.attachCalls[0].jobID != "master-v6" || !submitter.attachCalls[0].waitToCompletion {
		t.Fatalf("attach calls = %+v, want one full attach to master-v6", submitter.attachCalls)
	}
	if submitter.startCalls != 0 {
		t.Fatalf("StartFinalJob calls = %d, want 0 (no second render)", submitter.startCalls)
	}
	run, err := repo.Get(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Result == nil || run.Result.RemoteFinalJob == nil || run.Result.RemoteFinalJob.Status != "SUCCEEDED" {
		t.Fatalf("durable receipt = %+v, want the recovered SUCCEEDED receipt", run.Result)
	}
}

// TestFailedReceiptWithoutSHAStillRotates keeps the recovery narrow: without a
// receipt identity the bytes cannot be verified, so the existing rotation
// (archive + fresh attempt) must be unchanged.
func TestFailedReceiptWithoutSHAStillRotates(t *testing.T) {
	const runID = "run-artifact-first-no-sha"
	submitter := &stubStaleThenFresh{
		startResults: []RemoteFinalJobResult{{JobID: "master-fresh", Status: "RUNNING"}},
		startErrs:    []error{nil},
		attachResult: RemoteFinalJobResult{JobID: "master-fresh", Status: "SUCCEEDED"},
	}
	result := &GenerateResult{RemoteFinalJob: &RemoteFinalJobResult{
		JobID: "master-v6", Status: "FAILED",
	}}
	runner, _ := newFinalJobRunner(submitter, runID, nil)

	if ok := runner.submitFinalJob(context.Background(), runID, defaultTestRequest(), result); !ok {
		t.Fatal("the rotated attempt must complete")
	}
	for _, call := range submitter.attachCalls {
		if call.jobID == "master-v6" {
			t.Fatalf("the unverifiable FAILED receipt must not be re-attached: %+v", call)
		}
	}
	if submitter.startCalls != 1 {
		t.Fatalf("StartFinalJob calls = %d, want 1 (the fresh attempt)", submitter.startCalls)
	}
}
