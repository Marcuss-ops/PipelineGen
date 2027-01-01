package renderqueue

import (
	"context"
	"errors"
	"testing"
)

func TestWorkerIncident(t *testing.T) {
	for msg, code := range map[string]string{
		"chronon socket spread: no healthy daemon lane":                                                     "RENDER_ENDPOINT_UNAVAILABLE",
		"ipc dial /run/x: no such file or directory":                                                        "RENDER_ENDPOINT_UNAVAILABLE",
		"ipc dial /run/x: connect: connection refused":                                                      "RENDER_ENDPOINT_UNAVAILABLE",
		"gpu-vulkan-native gate: native telemetry timing sidecar missing: result-attempt-4.mp4.timing.json": "RENDER_NATIVE_TIMING_MISSING",
		"MISSING_RENDER_DETAIL rc=1":                                                                        "RENDER_DETAIL_MISSING",
		"NVML: Driver/library version mismatch":                                                             "GPU_DRIVER_MISMATCH",
		"ipc render prepared stall: remained prepared":                                                      "RENDER_PREPARED_STALL",
		"ipc render stalled: job":                                                                           "RENDER_IPC_STALLED",
		"asset: no such file or directory":                                                                  "RENDER_TERMINAL_REASON_PRESENT",
	} {
		_, _, err := terminalRenderResult(RenderQueueJob{State: RenderQueueStateFailed, FailReason: msg}, "id", RenderCompletionMetrics{})
		var e *RenderTerminalError
		if !errors.As(err, &e) || e.Code != code || e.Reason != msg {
			t.Errorf("%s: %+v", msg, e)
		}
	}
}

type unreadableQueue struct{ RenderQueueClient }

func (unreadableQueue) Get(context.Context, string) (RenderQueueJob, error) {
	return RenderQueueJob{}, context.DeadlineExceeded
}
func TestRearmSurfacesUnknownState(t *testing.T) {
	if !errors.Is(RearmFailedRenderJob(context.Background(), unreadableQueue{}, "job"), context.DeadlineExceeded) {
		t.Fatal("lost queue read failure")
	}
}

func TestRetryOnlyConfirmedEndpointFailures(t *testing.T) {
	for _, code := range []string{"RENDER_ENDPOINT_UNAVAILABLE", "RENDER_PREPARED_STALL", "RENDER_IPC_STALLED"} {
		e := &RenderTerminalError{State: RenderQueueStateFailed, Code: code}
		if !e.IsRetryable() {
			t.Fatal(code)
		}
		e.State = RenderQueueStateCancelled
		if e.IsRetryable() {
			t.Fatal("cancelled job should stay cancelled")
		}
	}
	for _, code := range []string{"GPU_DRIVER_MISMATCH", "RENDER_DETAIL_MISSING", "RENDER_NATIVE_TIMING_MISSING", "RENDER_TERMINAL_REASON_PRESENT"} {
		if (&RenderTerminalError{State: RenderQueueStateFailed, Code: code}).IsRetryable() {
			t.Fatal(code)
		}
	}
}
