package renderqueue

import "strings"

// IncidentCode normalizes legacy worker diagnostics at the queue boundary.
// Do not infer a driver mismatch from a generic native exit status.
func IncidentCode(reason string) string {
	s := strings.ToLower(reason)
	switch {
	case strings.Contains(s, "driver/library version mismatch"), strings.Contains(s, "gpu_driver_mismatch"):
		return "GPU_DRIVER_MISMATCH"
	case strings.Contains(s, "native telemetry timing sidecar missing"):
		return "RENDER_NATIVE_TIMING_MISSING"
	case strings.Contains(s, "missing_render_detail"):
		return "RENDER_DETAIL_MISSING"
	case strings.Contains(s, "ipc render prepared stall"), strings.Contains(s, "remained prepared"):
		return "RENDER_PREPARED_STALL"
	case strings.Contains(s, "ipc render stalled"):
		return "RENDER_IPC_STALLED"
	case strings.Contains(s, "no healthy daemon lane"), strings.Contains(s, "no healthy lane"), strings.Contains(s, "daemon lane unavailable"),
		strings.Contains(s, "ipc dial ") && (strings.Contains(s, "connection refused") || strings.Contains(s, "no such file or directory")):
		return "RENDER_ENDPOINT_UNAVAILABLE"
	}
	return ""
}

// IsRetryable allows the durable retry budget to cover confirmed terminal
// endpoint faults. Cancellation, missing telemetry and incompatible drivers
// need intervention. A local watchdog with an uncertain cancellation is not
// a terminal queue failure and must be reconciled separately.
func (e *RenderTerminalError) IsRetryable() bool {
	if e == nil || e.State != RenderQueueStateFailed {
		return false
	}
	switch e.Code {
	case "RENDER_ENDPOINT_UNAVAILABLE", "RENDER_PREPARED_STALL", "RENDER_IPC_STALLED":
		return true
	default:
		return false
	}
}
