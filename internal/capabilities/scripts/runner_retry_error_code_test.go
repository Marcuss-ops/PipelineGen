package scriptgeneration

import (
	"errors"
	"fmt"
	"testing"

	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// TestDeriveErrorCode_AssetContentMismatchIsStableAndNotGeneric pins the durable
// error code for a producer that offers bytes which do not hash to the address
// it named. Before the typed sentinel this failure landed in the generic
// "render" bucket as ENQUEUE_FAILED, so retry bots could not tell a broken
// producer contract apart from an infrastructure incident.
func TestDeriveErrorCode_AssetContentMismatchIsStableAndNotGeneric(t *testing.T) {
	const stage Stage = "RENDER_QUEUE"
	wrapped := fmt.Errorf("render overlay scene-2: %w (HTTP 422: digest mismatch)",
		kernelasset.ErrContentAddressMismatch)
	if got := deriveErrorCode(wrapped, stage); got != "ASSET_CONTENT_MISMATCH" {
		t.Fatalf("deriveErrorCode = %q, want ASSET_CONTENT_MISMATCH", got)
	}
}

// SL-17: cleanup, expiry and missing upload confirmation must not collapse
// into one generic failure code.
func TestDeriveErrorCodeSeparatesCleanupExpiryAndUpload(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("orphan cleanup removed the staged asset"), CodeOrphanCleanup},
		{errors.New("lease expired before finalize"), CodeLeaseExpired},
		{errors.New("upload not confirmed for drive destination"), CodeUploadNotConfirmed},
	}
	for _, c := range cases {
		if got := deriveErrorCode(c.err, StageGeneratingVoiceovers); got != c.want {
			t.Errorf("deriveErrorCode(%q) = %q, want %q", c.err, got, c.want)
		}
	}
}

func TestDeriveErrorCode_StillPrefersTypedPendingOverMismatch(t *testing.T) {
	const stage Stage = "RENDER_QUEUE"
	err := fmt.Errorf("%w: asset content address mismatch", ErrFinalJobPending)
	if got := deriveErrorCode(err, stage); got != "REMOTE_RENDER_PENDING" {
		t.Fatalf("deriveErrorCode = %q, want REMOTE_RENDER_PENDING", got)
	}
}

// TestDeriveErrorCode_ContentMismatchIsNotTransient guards the retry gate: the
// sentinel carries no RetryableError, so retry.IsTransient must stay false and
// the run must not be replayed against identical, still-invalid bytes.
func TestDeriveErrorCode_ContentMismatchIsNotTransient(t *testing.T) {
	wrapped := fmt.Errorf("asset deadbeef: %w", kernelasset.ErrContentAddressMismatch)
	if retry.IsTransient(wrapped) {
		t.Fatal("a content-address mismatch must not be retried as a transient failure")
	}
}

// TestDeriveErrorCode_WaveStableCodes pins the four typed identities added for
// the 11 historical job failures. Each one must survive wrapping through the
// Producer's stage envelope and must stay out of the transient retry gate.
func TestDeriveErrorCode_WaveStableCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "visual source duration",
			err:  fmt.Errorf("voiceover generation failed: %w", ErrVisualSourceDurationUnverified),
			want: "VISUAL_SOURCE_DURATION_UNVERIFIED",
		},
		{
			name: "frozen plan",
			err:  fmt.Errorf("audio/render DAG join: %w", errDAGJoinBinding),
			want: "FROZEN_PLAN_CHANGED",
		},
		{
			name: "owner cancellation",
			err: fmt.Errorf("remote final job: %w", &remotejob.CanceledJobError{
				JobID: "job_1", Status: "CANCELLED", Reason: "cancelled by job owner", OwnerMachine: true,
			}),
			want: "REMOTE_JOB_CANCELLED",
		},
		{
			name: "frame grid mismatch",
			err:  fmt.Errorf("align final_job source windows: %w", ErrFinalJobFrameGridMismatch),
			want: "SOURCE_FRAME_GRID_MISMATCH",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveErrorCode(tc.err, StageGeneratingVoiceovers); got != tc.want {
				t.Fatalf("deriveErrorCode = %q, want %q", got, tc.want)
			}
			if retry.IsTransient(tc.err) {
				t.Fatalf("%s must not enter the transient retry gate", tc.name)
			}
		})
	}
}

func TestDeriveErrorCode_VSPreflightCodes(t *testing.T) {
	for _, code := range []string{
		"SUBTITLE_TRANSLATOR_UNAVAILABLE", "WINDOW_BUDGET_SHORTFALL",
		"ASSET_NOT_REGISTERED", "FONT_UNAVAILABLE", "BACKEND_UNAVAILABLE",
	} {
		err := fmt.Errorf("preflight: [%s] clip-intro: capability missing", code)
		if got := deriveErrorCode(err, "GENERATING_VOICEOVERS"); got != code {
			t.Errorf("deriveErrorCode(%s) = %q, want the typed code", code, got)
		}
	}
}
