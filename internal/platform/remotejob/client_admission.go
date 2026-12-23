package remotejob

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// failedPollResult turns a FAILED/REJECTED remote verdict into the poll result.
// The finalized asset's admission into the media SSOT is an asynchronous write
// on the Master: the first verdict can read the asset before the write is
// visible ("finalized asset <sha> is not admitted"). The render already
// succeeded, so wait briefly and re-read the verdict instead of reporting a
// failed job (2026-12-23, 7 runs). All other failures are terminal at once.
func (c *Client) failedPollResult(ctx context.Context, jobID, path string, state jobEnvelope, awaitDelivery bool) (Result, error) {
	if remoteAdmissionNotVisible(state.Error) {
	admissionRetry:
		for attempt := 0; attempt < 5; attempt++ {
			select {
			case <-ctx.Done():
				return resultFrom(jobID, state), ctx.Err()
			case <-time.After(time.Duration(1<<uint(attempt)) * 500 * time.Millisecond):
			}
			var retryState jobEnvelope
			if err := c.request(ctx, http.MethodGet, path, nil, &retryState, http.StatusOK); err != nil {
				break admissionRetry
			}
			retryState = unwrap(retryState)
			status := strings.ToUpper(strings.TrimSpace(retryState.Status))
			switch status {
			case "SUCCEEDED", "SUCCESS", "COMPLETED":
				if awaitDelivery && deliveryPending(retryState.DeliveryStatus) {
					break admissionRetry
				}
				return resultFrom(jobID, retryState), nil
			case "FAILED", "REJECTED":
				state = retryState
				if !remoteAdmissionNotVisible(retryState.Error) {
					return resultFrom(jobID, retryState), fmt.Errorf("remote job %s ended %s: %s", jobID, retryState.Status, retryState.Error)
				}
				continue
			default:
				break admissionRetry
			}
		}
	}
	return resultFrom(jobID, state), fmt.Errorf("remote job %s ended %s: %s", jobID, state.Status, state.Error)
}

// remoteAdmissionNotVisible reports the asynchronous asset-admission race: the
// finalize verdict ran before the media SSOT write was visible.
func remoteAdmissionNotVisible(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "is not admitted") || strings.Contains(lower, "asset_not_registered")
}
