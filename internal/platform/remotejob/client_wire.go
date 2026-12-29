package remotejob

import (
	"encoding/json"
	"strings"
	"time"
)

func unwrap(in jobEnvelope) jobEnvelope {
	var wrapped jobEnvelope
	if len(in.Job) > 0 && json.Unmarshal(in.Job, &wrapped) == nil && wrapped.Status != "" {
		return withOuterTiming(wrapped, in)
	}
	if json.Unmarshal(in.Result, &wrapped) == nil && wrapped.Status != "" {
		return withOuterTiming(wrapped, in)
	}
	return in
}

// withOuterTiming keeps the envelope's phase boundaries when the nested job
// object does not repeat them: older Masters wrap status in job/result while
// still exposing the timestamps at the top level.
func withOuterTiming(inner, outer jobEnvelope) jobEnvelope {
	if inner.CreatedAt == "" {
		inner.CreatedAt = outer.CreatedAt
	}
	if inner.StartedAt == "" {
		inner.StartedAt = outer.StartedAt
	}
	if inner.CompletedAt == "" {
		inner.CompletedAt = outer.CompletedAt
	}
	if len(inner.WorkerTiming) == 0 {
		inner.WorkerTiming = outer.WorkerTiming
	}
	if inner.DeliveryStatus == "" {
		inner.DeliveryStatus = outer.DeliveryStatus
	}
	if inner.DriveFileID == "" {
		inner.DriveFileID = outer.DriveFileID
	}
	if inner.ArtifactSizeBytes == 0 {
		inner.ArtifactSizeBytes = outer.ArtifactSizeBytes
	}
	if len(inner.Deliveries) == 0 {
		inner.Deliveries = outer.Deliveries
	}
	// The PREPARE receipt follows the same envelope rule: an older Master may
	// wrap status in job/result while keeping the authoritative receipt at the
	// top level. Do not lose it between the HTTP boundary and the Producer.
	if inner.PrepareID == "" {
		inner.PrepareID = outer.PrepareID
	}
	if inner.PreparedAt == "" {
		inner.PreparedAt = outer.PreparedAt
	}
	if inner.ExpiresAt == "" {
		inner.ExpiresAt = outer.ExpiresAt
	}
	if inner.EnvelopeSHA256 == "" {
		inner.EnvelopeSHA256 = outer.EnvelopeSHA256
	}
	return inner
}

// workerTimingFrom decodes the relayed worker report. A malformed or absent
// block is "not reported": the breakdown is observability and must never fail
// a render the Master already completed.
func workerTimingFrom(raw json.RawMessage) WorkerTiming {
	if len(raw) == 0 {
		return WorkerTiming{}
	}
	var wire workerTimingWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkerTiming{}
	}
	return WorkerTiming{
		LeasedAt:          parseMasterTime(wire.LeasedAt),
		StartedAt:         parseMasterTime(wire.StartedAt),
		FinishedAt:        parseMasterTime(wire.FinishedAt),
		Download:          nonNegativeMS(int64OrZero(wire.DownloadMS)),
		Decode:            nonNegativeMS(int64OrZero(wire.DecodeMS)),
		Compose:           nonNegativeMS(int64OrZero(wire.ComposeMS)),
		Encode:            nonNegativeMS(int64OrZero(wire.EncodeMS)),
		Mux:               nonNegativeMS(int64OrZero(wire.MuxMS)),
		Upload:            nonNegativeMS(int64OrZero(wire.UploadMS)),
		Frames:            int64OrZero(wire.Frames),
		EncodeFPS:         float64OrZero(wire.EncodeFPS),
		DownloadReported:  validNonNegativeInt64(wire.DownloadMS),
		DecodeReported:    validNonNegativeInt64(wire.DecodeMS),
		ComposeReported:   validNonNegativeInt64(wire.ComposeMS),
		EncodeReported:    validNonNegativeInt64(wire.EncodeMS),
		MuxReported:       validNonNegativeInt64(wire.MuxMS),
		UploadReported:    validNonNegativeInt64(wire.UploadMS),
		FramesReported:    validNonNegativeInt64(wire.Frames),
		EncodeFPSReported: validNonNegativeFloat64(wire.EncodeFPS),
	}
}

func validNonNegativeInt64(value *int64) bool     { return value != nil && *value >= 0 }
func validNonNegativeFloat64(value *float64) bool { return value != nil && *value >= 0 }

func int64OrZero(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func float64OrZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

// nonNegativeMS refuses a negative worker phase: a worker clock cannot produce
// a negative duration, so such a value is a malformed report, not data.
func nonNegativeMS(ms int64) time.Duration {
	if ms <= 0 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

// parseMasterTime reads a Master phase boundary. A malformed or absent value is
// "not reported", never an error: the timing breakdown is observability and
// must not fail a render that otherwise succeeded.
func parseMasterTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// timingFromState derives the Master-side phases, refusing negative intervals
// (clock skew) instead of reporting a nonsensical duration.
func timingFromState(state jobEnvelope) Timing {
	created := parseMasterTime(state.CreatedAt)
	started := parseMasterTime(state.StartedAt)
	completed := parseMasterTime(state.CompletedAt)
	timing := Timing{CreatedAt: created, StartedAt: started, CompletedAt: completed}
	if !created.IsZero() && !started.IsZero() && started.After(created) {
		timing.QueueWait = started.Sub(created)
	}
	if !started.IsZero() && !completed.IsZero() && completed.After(started) {
		timing.Execution = completed.Sub(started)
	}
	timing.Worker = workerTimingFrom(state.WorkerTiming)
	return timing
}

func resultFrom(jobID string, state jobEnvelope) Result {
	var artifact struct {
		URL            string `json:"url"`
		SHA256         string `json:"sha256"`
		DeliveryStatus string `json:"delivery_status"`
		DriveFileID    string `json:"drive_file_id"`
		SizeBytes      int64  `json:"artifact_size_bytes"`
	}
	_ = json.Unmarshal(state.Artifact, &artifact)
	if artifact.URL == "" {
		_ = json.Unmarshal(state.Result, &artifact)
	}
	if artifact.URL == "" {
		artifact.URL = state.ArtifactURL
	}
	if artifact.SHA256 == "" {
		artifact.SHA256 = state.ArtifactSHA256
	}
	if artifact.DeliveryStatus == "" {
		artifact.DeliveryStatus = state.DeliveryStatus
	}
	if artifact.DriveFileID == "" {
		artifact.DriveFileID = state.DriveFileID
	}
	if artifact.SizeBytes == 0 {
		artifact.SizeBytes = state.ArtifactSizeBytes
	}
	return Result{
		JobID:             jobID,
		Status:            state.Status,
		DispatchStatus:    state.DispatchStatus,
		WorkerID:          state.WorkerID,
		ArtifactURL:       artifact.URL,
		SHA256:            artifact.SHA256,
		DeliveryStatus:    artifact.DeliveryStatus,
		DriveFileID:       artifact.DriveFileID,
		ArtifactSizeBytes: artifact.SizeBytes,
		CancelReason:      state.CancelReason,
		CancelSource:      state.CancelSource,
		CancelledBy:       state.CancelledBy,
		CancelledAt:       state.CancelledAt,
		Deliveries:        deliveriesFrom(state.Deliveries),
		PrepareID:         firstNonEmpty(state.PrepareID, jobID),
		PreparedAt:        parseMasterTime(state.PreparedAt),
		ExpiresAt:         parseMasterTime(state.ExpiresAt),
		EnvelopeSHA256:    strings.TrimSpace(state.EnvelopeSHA256),
		Timing:            timingFromState(state),
	}
}

// deliveriesFrom projects the Master's per-destination list. A Master that
// predates the field returns none, and the caller then keeps reporting only the
// legacy aggregate delivery_status.
func deliveriesFrom(wire []jobDeliveryWire) []Delivery {
	if len(wire) == 0 {
		return nil
	}
	deliveries := make([]Delivery, 0, len(wire))
	for _, item := range wire {
		deliveries = append(deliveries, Delivery(item))
	}
	return deliveries
}

func remoteJobStillPrefetching(dispatchStatus string) bool {
	switch strings.ToLower(strings.TrimSpace(dispatchStatus)) {
	case "prefetch_queued", "prefetch_refresh_queued", "prefetch_waiting_assets", "waiting_runtime_assets":
		return true
	default:
		return false
	}
}
