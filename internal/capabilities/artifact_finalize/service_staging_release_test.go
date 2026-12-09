package artifact_finalize

// service_staging_release_test.go — the staging-budget release hook.
//
// A job's reservation protects the bytes a republish may still need. Finalize
// runs after every artifact is PUBLISHED, which is exactly when that protection
// stops being useful: keeping the claim would shrink the staging volume for
// every later job until the TTL. The hook must therefore fire on success, not
// fire on a failed readiness gate, and never turn a release error into a
// finalize failure (the artifact is already published).

import (
	"context"
	"errors"
	"testing"

	artifact "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

type recordingReleaser struct {
	jobs []string
	err  error
}

func (r *recordingReleaser) ReleaseStaging(_ context.Context, jobID string) error {
	r.jobs = append(r.jobs, jobID)
	return r.err
}

func TestFinalizerService_Finalize_ReleasesStagingClaimAfterPublish(t *testing.T) {
	svc, repo := newFinalizer(t)
	releaser := &recordingReleaser{}
	svc.SetStagingReleaser(releaser)
	insertAndPublish(t, repo, "art-req-1", artifact.RequirementRequired, artifact.ArtifactStageStatePublished)

	if _, err := svc.Finalize(context.Background(), "job-test-1"); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if len(releaser.jobs) != 1 || releaser.jobs[0] != "job-test-1" {
		t.Fatalf("released jobs = %+v, want exactly job-test-1", releaser.jobs)
	}
}

func TestFinalizerService_Finalize_KeepsTheClaimWhenARequiredArtifactIsMissing(t *testing.T) {
	svc, repo := newFinalizer(t)
	releaser := &recordingReleaser{}
	svc.SetStagingReleaser(releaser)
	insertAndPublish(t, repo, "art-req-1", artifact.RequirementRequired, artifact.ArtifactStageStateStaged)

	if _, err := svc.Finalize(context.Background(), "job-test-1"); err == nil {
		t.Fatal("a STAGED required artifact must block finalize")
	}
	if len(releaser.jobs) != 0 {
		t.Fatalf("claim released on a failed finalize: %+v", releaser.jobs)
	}
}

func TestFinalizerService_Finalize_ReleaseErrorIsNotFatal(t *testing.T) {
	svc, repo := newFinalizer(t)
	releaser := &recordingReleaser{err: errors.New("ledger unavailable")}
	svc.SetStagingReleaser(releaser)
	insertAndPublish(t, repo, "art-req-1", artifact.RequirementRequired, artifact.ArtifactStageStatePublished)

	if _, err := svc.Finalize(context.Background(), "job-test-1"); err != nil {
		t.Fatalf("a release error must not fail a finalize whose artifact is published: %v", err)
	}
	if len(releaser.jobs) != 1 {
		t.Fatalf("release attempted %d times, want 1", len(releaser.jobs))
	}
}

func TestFinalizerService_Finalize_WithoutAReleaserStillWorks(t *testing.T) {
	svc, repo := newFinalizer(t)
	insertAndPublish(t, repo, "art-req-1", artifact.RequirementRequired, artifact.ArtifactStageStatePublished)
	if _, err := svc.Finalize(context.Background(), "job-test-1"); err != nil {
		t.Fatalf("Finalize without a releaser: %v", err)
	}
}
