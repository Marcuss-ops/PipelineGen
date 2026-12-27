package jobs

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
)

func TestFinalizeDeliveryDeferralClassification(t *testing.T) {
	va := finalization.VerifiedArtifact{ArtifactID: "final", SHA256: strings.Repeat("a", 64), SizeBytes: 42, LocalPath: "/tmp/final.mp4"}
	wait := FinalizeStagingWait("job-1", va, os.ErrNotExist)
	if !errors.Is(wait, ErrFinalizeDeliveryPending) {
		t.Fatalf("missing staged bytes must classify as a delivery deferral: %v", wait)
	}
	if !strings.Contains(wait.Error(), "sha256="+va.SHA256) || !strings.Contains(wait.Error(), "size=42") {
		t.Fatalf("wait must carry the durable artifact identity: %v", wait)
	}
	deferral, ok := FinalizeDeliveryDeferralFrom(wait)
	if !ok || deferral == nil || !strings.Contains(deferral.Reason, "final_job deliverable is staged") {
		t.Fatalf("typed wait did not become a deferral: %+v ok=%v", deferral, ok)
	}
	permanent := FinalizeStagingWait("job-1", va, os.ErrPermission)
	if errors.Is(permanent, ErrFinalizeDeliveryPending) {
		t.Fatalf("permission errors must stay terminal: %v", permanent)
	}
	if _, ok := FinalizeDeliveryDeferralFrom(permanent); ok {
		t.Fatal("permission error was converted into a deferral")
	}
	if !IsTransientFinalizeStagingError(syscall.ENOSPC) || IsTransientFinalizeStagingError(os.ErrPermission) {
		t.Fatal("staging error classification changed")
	}
}
