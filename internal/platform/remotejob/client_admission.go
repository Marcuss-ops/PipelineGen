package remotejob

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

const (
	admissionPollInitialDelay = 250 * time.Millisecond
	admissionPollMaxDelay     = 2 * time.Second
	admissionPollDefaultWait  = 60 * time.Second
)

// ErrAssetAdmissionTimeout marks an asynchronous asset admission that did not
// become visible within the configured wait. Callers treat it as transient.
var ErrAssetAdmissionTimeout = fmt.Errorf("ASSET_ADMISSION_TIMEOUT: remote asset admission was not visible before the wait expired")

func admissionMaxWait() time.Duration {
	raw := strings.TrimSpace(os.Getenv("VELOX_REMOTE_ADMISSION_WAIT"))
	if raw == "" {
		return admissionPollDefaultWait
	}
	if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
		return parsed
	}
	return admissionPollDefaultWait
}

// failedPollResult turns a FAILED/REJECTED remote verdict into the poll result.
// The finalized asset's admission into the media SSOT is an asynchronous write
// on the Master: the first verdict can read the asset before the write is
// visible ("finalized asset <sha> is not admitted", or the runtime bridge says
// "asset not found (source=master_asset_bridge)"). The render already
// succeeded, so wait up to the configured deadline and re-read the verdict
// instead of reporting a failed job. All other failures are terminal at once.
func (c *Client) failedPollResult(ctx context.Context, jobID, path string, state jobEnvelope, awaitDelivery bool) (Result, error) {
	if remoteAdmissionNotVisible(state.Error) {
		deadline := time.Now().Add(admissionMaxWait())
		delay := admissionPollInitialDelay
		for {
			select {
			case <-ctx.Done():
				return resultFrom(jobID, state), ctx.Err()
			case <-time.After(delay):
			}
			observability.RemoteAssetAdmissionRetriesTotal.WithLabelValues("attempt").Inc()
			var retryState jobEnvelope
			if err := c.request(ctx, http.MethodGet, path, nil, &retryState, http.StatusOK); err != nil {
				break
			}
			retryState = unwrap(retryState)
			status := strings.ToUpper(strings.TrimSpace(retryState.Status))
			switch status {
			case "SUCCEEDED", "SUCCESS", "COMPLETED":
				if awaitDelivery && deliveryPending(retryState.DeliveryStatus) {
					return resultFrom(jobID, state), fmt.Errorf("remote job %s ended %s: delivery pending: %s", jobID, retryState.Status, retryState.Error)
				}
				observability.RemoteAssetAdmissionRetriesTotal.WithLabelValues("visible").Inc()
				return resultFrom(jobID, retryState), nil
			case "FAILED", "REJECTED":
				state = retryState
				if spoolCASConflict(retryState.Error) {
					observability.RemoteAssetAdmissionRetriesTotal.WithLabelValues("spool_cas_conflict").Inc()
					return c.spoolConflictResult(jobID, retryState)
				}
				if !remoteAdmissionNotVisible(retryState.Error) {
					return resultFrom(jobID, retryState), fmt.Errorf("remote job %s ended %s: %s", jobID, retryState.Status, retryState.Error)
				}
			default:
				// Still running: keep polling until the deadline.
			}
			if time.Now().After(deadline) {
				observability.RemoteAssetAdmissionRetriesTotal.WithLabelValues("timeout").Inc()
				return resultFrom(jobID, state), ErrAssetAdmissionTimeout
			}
			if delay < admissionPollMaxDelay {
				delay *= 2
				if delay > admissionPollMaxDelay {
					delay = admissionPollMaxDelay
				}
			}
		}
	}
	return resultFrom(jobID, state), fmt.Errorf("remote job %s ended %s: %s", jobID, state.Status, state.Error)
}

// remoteAdmissionNotVisible reports the asynchronous asset-admission race: the
// finalize verdict ran before the media SSOT write was visible, either in the
// admission check or in the runtime asset bridge lookup.
func remoteAdmissionNotVisible(message string) bool {
	lower := strings.ToLower(message)
	if strings.Contains(lower, "is not admitted") || strings.Contains(lower, "asset_not_registered") {
		return true
	}
	return strings.Contains(lower, "asset not found") && strings.Contains(lower, "master_asset_bridge")
}

// ErrRemoteSpoolCASConflict marks a Master-side CAS rejection while marking an
// upload spool ready. The losing writer is unknown to the Producer, so the
// conflict is ambiguous: it must be preserved as structured diagnostics and
// reconciled by re-reading the authoritative remote state, never treated as a
// success from the message alone.
var ErrRemoteSpoolCASConflict = errors.New("remote spool lifecycle CAS conflict")

type RemoteSpoolCASConflict struct {
	JobID   string
	Phase   string
	Code    string
	Message string
}

func (e *RemoteSpoolCASConflict) Unwrap() error { return ErrRemoteSpoolCASConflict }

func (e *RemoteSpoolCASConflict) Error() string {
	return fmt.Sprintf("%v: job=%s phase=%s code=%s: %s", ErrRemoteSpoolCASConflict, e.JobID, e.Phase, e.Code, e.Message)
}

func spoolCASConflict(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "lifecycle cas conflict") ||
		(strings.Contains(lower, "spool") && strings.Contains(lower, "cas conflict"))
}

func (c *Client) spoolConflictResult(jobID string, state jobEnvelope) (Result, error) {
	message := strings.TrimSpace(state.Error)
	return resultFrom(jobID, state), &RemoteSpoolCASConflict{
		JobID: jobID, Phase: "upload_spool_ready", Code: "LIFECYCLE_CAS_CONFLICT", Message: message,
	}
}
