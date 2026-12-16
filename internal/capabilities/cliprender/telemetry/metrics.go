package telemetry

// metrics.go owns the canonical V2 execution report for a sealed
// ClipRenderPlanV1 render. One shape serves every backend (Chronon Vulkan,
// FFmpeg fallback); each component fills only the phases it actually
// measures, and everything else stays NOT_INSTRUMENTED. The PATH B CUDA
// hybrid was removed — GPU compositing belongs exclusively to Chronon.
//
// godlike/07 NO-FAKE-AVAILABILITY: a phase/counter that has no real
// instrumentation reports the string "NOT_INSTRUMENTED", NEVER 0. Zero means
// "we measured it and nothing happened"; the sentinel means "we do not know
// yet". The two are deliberately distinguishable on the wire and in logs.
//
// SSOT RULE: this struct is the ONLY canonical metrics contract for clip
// render. Every backend (Chronon Vulkan, FFmpeg fallback) projects into it;
// the preparer and the publisher fold the chronometers they own into it;
// the Rust boundary's legacy scalars (ffmpeg_ms, subtitle_raster_cpu) and
// the job result's render.* legacy keys are read-only compatibility
// projections of the same measured values. No component may compute a
// second, independent value for a field this report owns, and no new
// instrumentation may land in a parallel contract.

import (
	"encoding/json"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// RenderBackend identifies the execution backend that rendered a sealed
// plan. The type lives in the kernel (one owner); this alias keeps the report
// contract readable in this package.
type RenderBackend = kernelmedia.RenderBackend

// NotInstrumented is the sentinel for a phase/counter with no real
// instrumentation yet. It serializes as the string "NOT_INSTRUMENTED".
const NotInstrumented int64 = -1

// Metric is an instrumented numeric value in the V2 report: a wall-clock
// phase duration in milliseconds, or a GPU byte/frame counter. The
// NotInstrumented sentinel (-1) marshals as the string "NOT_INSTRUMENTED";
// any other value marshals as a plain number.
type Metric int64

// MarshalJSON emits the sentinel as the string "NOT_INSTRUMENTED" so reports
// never fake a zero for an unmeasured phase.
func (m Metric) MarshalJSON() ([]byte, error) {
	if int64(m) == NotInstrumented {
		return []byte(`"NOT_INSTRUMENTED"`), nil
	}
	return json.Marshal(int64(m))
}

// RenderMetricsV2 is the canonical execution report. Diagnostic sub-phases
// may be nested inside top-level walls. Compute therefore reconciles TotalMS
// with exclusive top-level walls first and only falls back to fine-grained
// render work when a render wall is unavailable. This prevents subtitle,
// watermark, conversion and encoder diagnostics from being counted twice.
type RenderMetricsV2 struct {
	// Deprecated: the removed multi-backend probe/resolve/fallback path never
	// populated these fields; they stay readable for old report rows only.
	// New consumers must use BackendSelected + BackendAttempts.
	BackendProbeMS   Metric        `json:"backend_probe_ms"`
	BackendResolveMS Metric        `json:"backend_resolve_ms"`
	BackendSelected  RenderBackend `json:"backend_selected"`
	BackendAttempts  int           `json:"backend_attempts"`
	FallbackCount    int           `json:"fallback_count"`
	FallbackReason   string        `json:"fallback_reason,omitempty"`
	FailedBackendMS  Metric        `json:"failed_backend_ms"`

	AssetMaterializeMS Metric `json:"asset_materialize_ms"`
	SubtitleCompileMS  Metric `json:"subtitle_compile_ms"`

	RendererStartupMS Metric `json:"renderer_startup_ms"`
	// ProbeMS is the ffprobe source-probe wall reported separately from
	// RendererStartupMS (which excludes it), so the report can attribute the
	// probe instead of burying it inside startup.
	ProbeMS Metric `json:"probe_ms"`
	// ChrononQueueWaitMS is the COMPLETE render-admission wait: how long the
	// submitted render waited before it started rendering. It sums the two
	// consecutive waits that are otherwise buried in the settle wall — the
	// queue holding the job with no free RenderingGen worker (queued→claimed,
	// measured by the producer from the queue's own timestamps) and the worker
	// holding a fully prepared job with no free GPU lane (measured by
	// RenderingGen as `gpu_lane_wait_ms`). ChrononServiceMS is the Chronon
	// process service wall the engine itself measured for the render
	// (`chronon_job_job_wall_ms`). Both are diagnostics nested inside the
	// worker-owned RenderWallMS and are never added on top of it; they are what
	// turns "the render wall was 40 s" into "4.2 s of admission wait + 8.2 s of
	// engine service + the renderer's own pipeline".
	ChrononQueueWaitMS Metric `json:"chronon_queue_wait_ms"`
	ChrononServiceMS   Metric `json:"chronon_service_ms"`
	DecodeMS           Metric `json:"decode_ms"`
	CompositeMS        Metric `json:"composite_ms"`
	SubtitleRasterMS   Metric `json:"subtitle_raster_ms"`
	WatermarkRasterMS  Metric `json:"watermark_raster_ms"`
	FrameConversionMS  Metric `json:"frame_conversion_ms"`
	EncodeMS           Metric `json:"encode_ms"`
	AudioMuxMS         Metric `json:"audio_mux_ms"`

	// Engine exclusive-wall decomposition (chronon exclusive_wall_timeline).
	// These are the renderer's own phase walls INSIDE the worker-owned render
	// wall: startup/probe (above) → prepare → render_loop (which owns the
	// decode/composite/encode diagnostics) → encoder drain → mux/output
	// finalize. They let a post-mortem answer "where did the render wall go"
	// without hiding inside RenderWallMS or the UnattributedMS gap. They are
	// nested diagnostics: exclusiveAccountedMS never adds them on top of a
	// measured RenderWallMS (and never sums them as a fallback wall, because
	// render_loop already contains decode/composite/encode).
	PrepareMS     Metric `json:"prepare_ms"`
	RenderLoopMS  Metric `json:"render_loop_ms"`
	MuxFinalizeMS Metric `json:"mux_finalize_ms"`
	ValidationMS  Metric `json:"validation_ms"`
	// Render-loop wait diagnostics (chronon job.gpu aggregate waits). Each is
	// the engine's own accumulated wait across the whole loop — the numbers
	// that distinguish interop/frame-slot/decoder/encoder bottlenecks from
	// real GPU work. Bounded aggregates (never the per-frame array).
	FrameSlotWaitMS       Metric `json:"frame_slot_wait_ms"`
	CUDAVulkanWaitMS      Metric `json:"cuda_vulkan_wait_ms"`
	DecoderWaitMS         Metric `json:"decoder_wait_ms"`
	EncoderBackpressureMS Metric `json:"encoder_backpressure_ms"`

	// Receipt verification phases (Chronon's post-render media receipt,
	// `<output>.receipt.json` timing_ms): engine-side diagnostics nested
	// inside the worker-owned render wall, so the report can answer "what
	// did the post-render receipt cost" instead of burying it in the render
	// wall. decode_ms and count_frames_ms are measured only under the
	// normal/certify verification policy — the production fast policy never
	// re-decodes the freshly muxed output, so they stay NOT_INSTRUMENTED.
	ReceiptSHA256MS      Metric `json:"receipt_sha256_ms"`
	ReceiptProbeMS       Metric `json:"receipt_probe_ms"`
	ReceiptCountFramesMS Metric `json:"receipt_count_frames_ms"`
	ReceiptDecodeMS      Metric `json:"receipt_decode_ms"`
	ReceiptTotalMS       Metric `json:"receipt_total_ms"`
	// VerificationPolicy is the numeric label of the verification level the
	// receipt records as actually executed (resolved_policy): fast=1,
	// normal=2, certify=3. Reports use it to label every run instead of
	// inferring the policy from whether receipt_decode_ms exists; the
	// readable label lives in the receipt JSON itself. NOT_INSTRUMENTED when
	// the worker observed no verification block.
	VerificationPolicy Metric `json:"verification_policy"`
	// VerificationPassed is the aggregate receipt verification outcome: 1 =
	// pass, 0 = fail. NOT_INSTRUMENTED when the worker observed no
	// verification block.
	VerificationPassed Metric `json:"verification_passed"`

	// Publication is split by ownership. RendererOutputFinalizeMS is the
	// renderer-side output finalize. PublicationTotalMS is the publisher wall;
	// ArtifactPublishMS and DriveUploadMS are diagnostics nested inside it.
	RendererOutputFinalizeMS Metric `json:"renderer_finalize_ms"`
	ArtifactPublishMS        Metric `json:"artifact_publish_ms"`
	DriveUploadMS            Metric `json:"drive_upload_ms"`
	PublicationTotalMS       Metric `json:"publication_total_ms"`
	// Deprecated: PublicationTotalMS is the publication wall. PublishMS was a
	// second spelling that no writer populates.
	PublishMS Metric `json:"publish_ms,omitempty"`

	// RenderWallMS is the worker-owned top-level wall around backend selection
	// + execution. Fine-grained renderer timings are diagnostics inside this
	// wall and must not be added to it during reconciliation.
	RenderWallMS Metric `json:"render_wall_ms"`

	Frames    int     `json:"frames"`
	RenderFPS float64 `json:"render_fps"`
	TotalFPS  float64 `json:"total_fps"`
	// renderFPSMeasured records that RenderFPS was measured by the render
	// engine itself (e.g. Chronon's summary render_loop_fps), not derived by
	// Compute from a different boundary. Unexported: it is wire-invisible and
	// only meaningful while the report is being assembled (before Compute).
	renderFPSMeasured bool
	// Deprecated: RealtimeFactor is the compatibility spelling. SpeedFactor is
	// its identical alias; ProcessingXRT is the inverse (total wall / media
	// duration). New consumers must read ProcessingXRT.
	RealtimeFactor float64 `json:"realtime_factor"`
	SpeedFactor    float64 `json:"speed_factor"`
	ProcessingXRT  float64 `json:"processing_xrt"`

	GPUUploadBytes          Metric `json:"gpu_upload_bytes"`
	GPUReadbackBytes        Metric `json:"gpu_readback_bytes"`
	PeakRSSBytes            Metric `json:"peak_rss_bytes"`
	DiskReadBytes           Metric `json:"disk_read_bytes"`
	DiskWriteBytes          Metric `json:"disk_write_bytes"`
	NetworkRXBytes          Metric `json:"network_rx_bytes"`
	NetworkTXBytes          Metric `json:"network_tx_bytes"`
	EncoderStagingCopyBytes Metric `json:"encoder_staging_copy_bytes"`
	NV12ToRGBAFrames        Metric `json:"nv12_to_rgba_frames"`
	RGBAToNV12Frames        Metric `json:"rgba_to_nv12_frames"`
	CUDACompositeFrames     Metric `json:"cuda_composite_frames"`
	GPUUtilizationAvg       Metric `json:"gpu_utilization_avg"`
	GPUUtilizationPeak      Metric `json:"gpu_utilization_peak"`
	NVENCUtilizationAvg     Metric `json:"nvenc_utilization_avg"`
	NVDECUtilizationAvg     Metric `json:"nvdec_utilization_avg"`
	VRAMUsedPeakMB          Metric `json:"vram_used_peak_mb"`
	SubtitleRasterCPU       bool   `json:"subtitle_raster_cpu"`

	// TotalMS is THIS handler's wall: for a settle continuation it starts when
	// the settle job starts, not when the request was accepted. It is the
	// enclosing wall Compute reconciles phases against, and it is deliberately
	// NOT the end-to-end latency. The end-to-end measures are the four fields
	// below (CRA-01).
	TotalMS Metric `json:"total_ms"`
	// RequestToArtifactMS is acceptance → certified artifact. It is measured
	// only when the continuation carries the original AcceptedAt; otherwise it
	// stays NOT_INSTRUMENTED.
	RequestToArtifactMS Metric `json:"request_to_artifact_ms"`
	// RequestToDeliveryMS is acceptance → delivery observed terminal. On the
	// asynchronous Drive path the render job ends at a durable `pending`
	// intent, so this stays NOT_INSTRUMENTED until a transport that observes
	// the delivery completion reports it.
	RequestToDeliveryMS Metric `json:"request_to_delivery_ms"`
	// SubmitWallMS is acceptance → remote render accepted (the submit half).
	SubmitWallMS Metric `json:"submit_wall_ms"`
	// SettleWallMS is this settle handler's own wall. It is the diagnostic
	// that makes the difference between the two halves visible.
	SettleWallMS Metric `json:"settle_wall_ms"`
	// Deprecated: UnaccountedMS is the compatibility spelling. UnattributedMS
	// is the explicit name for new consumers; the two are always identical.
	UnaccountedMS  Metric `json:"unaccounted_ms"`
	UnattributedMS Metric `json:"unattributed_ms"`
}

// NewRenderMetricsV2 returns a report with every phase/counter marked
// NOT_INSTRUMENTED. Callers fill only what they actually measure.
func NewRenderMetricsV2() *RenderMetricsV2 {
	m := &RenderMetricsV2{}
	for _, p := range []*Metric{
		&m.BackendProbeMS, &m.BackendResolveMS, &m.FailedBackendMS,
		&m.AssetMaterializeMS, &m.SubtitleCompileMS,
		&m.RendererStartupMS, &m.ProbeMS, &m.ChrononQueueWaitMS, &m.ChrononServiceMS,
		&m.DecodeMS, &m.CompositeMS, &m.SubtitleRasterMS, &m.WatermarkRasterMS,
		&m.FrameConversionMS, &m.EncodeMS, &m.AudioMuxMS,
		&m.PrepareMS, &m.RenderLoopMS, &m.MuxFinalizeMS, &m.ValidationMS,
		&m.FrameSlotWaitMS, &m.CUDAVulkanWaitMS, &m.DecoderWaitMS, &m.EncoderBackpressureMS,
		&m.ReceiptSHA256MS, &m.ReceiptProbeMS, &m.ReceiptCountFramesMS, &m.ReceiptDecodeMS, &m.ReceiptTotalMS,
		&m.VerificationPolicy, &m.VerificationPassed,
		&m.RendererOutputFinalizeMS, &m.ArtifactPublishMS, &m.DriveUploadMS,
		&m.PublicationTotalMS, &m.PublishMS, &m.RenderWallMS,
		&m.GPUReadbackBytes, &m.PeakRSSBytes, &m.DiskReadBytes,
		&m.GPUUploadBytes, &m.DiskWriteBytes, &m.NetworkRXBytes, &m.NetworkTXBytes, &m.EncoderStagingCopyBytes,
		&m.NV12ToRGBAFrames, &m.RGBAToNV12Frames, &m.CUDACompositeFrames,
		&m.GPUUtilizationAvg, &m.GPUUtilizationPeak, &m.NVENCUtilizationAvg,
		&m.NVDECUtilizationAvg, &m.VRAMUsedPeakMB,
		&m.TotalMS, &m.RequestToArtifactMS, &m.RequestToDeliveryMS, &m.SubmitWallMS, &m.SettleWallMS,
		&m.UnaccountedMS, &m.UnattributedMS,
	} {
		*p = Metric(NotInstrumented)
	}
	return m
}

// SetEngineRenderFPS records a render throughput measured by the render
// engine itself (for example Chronon's summary render_loop_fps). Compute
// treats that value as authoritative and never overwrites it with a
// derivation from the worker wall or the composite accumulator. Values <= 0
// are ignored (a render with frames > 0 always has a positive throughput, so
// a non-positive input is not a measurement).
func (m *RenderMetricsV2) SetEngineRenderFPS(fps float64) {
	if m == nil || fps <= 0 {
		return
	}
	m.RenderFPS = fps
	m.renderFPSMeasured = true
}

// SetSpeedFactor records the compatibility speed pair. SpeedFactor is the
// canonical field; RealtimeFactor stays its identical alias for wire readers.
func (m *RenderMetricsV2) SetSpeedFactor(v float64) {
	if m == nil {
		return
	}
	m.SpeedFactor = v
	m.RealtimeFactor = v
}

// EngineMeasuredRenderFPS reports whether RenderFPS was recorded as an
// engine measurement (SetEngineRenderFPS) rather than derived by Compute.
func (m *RenderMetricsV2) EngineMeasuredRenderFPS() bool {
	return m != nil && m.renderFPSMeasured
}

// Merge overlays an executor-provided partial report onto this report. Only
// phases the executor actually measured (non-sentinel) win.
func (m *RenderMetricsV2) Merge(executor *RenderMetricsV2) {
	if executor == nil {
		return
	}
	merge := func(dst, src *Metric) {
		if int64(*src) != NotInstrumented {
			*dst = *src
		}
	}
	merge(&m.AssetMaterializeMS, &executor.AssetMaterializeMS)
	merge(&m.SubtitleCompileMS, &executor.SubtitleCompileMS)
	merge(&m.RendererStartupMS, &executor.RendererStartupMS)
	merge(&m.ProbeMS, &executor.ProbeMS)
	merge(&m.ChrononQueueWaitMS, &executor.ChrononQueueWaitMS)
	merge(&m.ChrononServiceMS, &executor.ChrononServiceMS)
	merge(&m.DecodeMS, &executor.DecodeMS)
	merge(&m.CompositeMS, &executor.CompositeMS)
	merge(&m.SubtitleRasterMS, &executor.SubtitleRasterMS)
	merge(&m.WatermarkRasterMS, &executor.WatermarkRasterMS)
	merge(&m.FrameConversionMS, &executor.FrameConversionMS)
	merge(&m.EncodeMS, &executor.EncodeMS)
	merge(&m.AudioMuxMS, &executor.AudioMuxMS)
	merge(&m.PrepareMS, &executor.PrepareMS)
	merge(&m.RenderLoopMS, &executor.RenderLoopMS)
	merge(&m.MuxFinalizeMS, &executor.MuxFinalizeMS)
	merge(&m.ValidationMS, &executor.ValidationMS)
	merge(&m.FrameSlotWaitMS, &executor.FrameSlotWaitMS)
	merge(&m.CUDAVulkanWaitMS, &executor.CUDAVulkanWaitMS)
	merge(&m.DecoderWaitMS, &executor.DecoderWaitMS)
	merge(&m.EncoderBackpressureMS, &executor.EncoderBackpressureMS)
	merge(&m.ReceiptSHA256MS, &executor.ReceiptSHA256MS)
	merge(&m.ReceiptProbeMS, &executor.ReceiptProbeMS)
	merge(&m.ReceiptCountFramesMS, &executor.ReceiptCountFramesMS)
	merge(&m.ReceiptDecodeMS, &executor.ReceiptDecodeMS)
	merge(&m.ReceiptTotalMS, &executor.ReceiptTotalMS)
	merge(&m.VerificationPolicy, &executor.VerificationPolicy)
	merge(&m.VerificationPassed, &executor.VerificationPassed)
	merge(&m.RendererOutputFinalizeMS, &executor.RendererOutputFinalizeMS)
	merge(&m.ArtifactPublishMS, &executor.ArtifactPublishMS)
	merge(&m.DriveUploadMS, &executor.DriveUploadMS)
	merge(&m.PublicationTotalMS, &executor.PublicationTotalMS)
	merge(&m.PublishMS, &executor.PublishMS)
	merge(&m.RenderWallMS, &executor.RenderWallMS)
	merge(&m.GPUUploadBytes, &executor.GPUUploadBytes)
	merge(&m.GPUReadbackBytes, &executor.GPUReadbackBytes)
	merge(&m.PeakRSSBytes, &executor.PeakRSSBytes)
	merge(&m.DiskReadBytes, &executor.DiskReadBytes)
	merge(&m.DiskWriteBytes, &executor.DiskWriteBytes)
	merge(&m.NetworkRXBytes, &executor.NetworkRXBytes)
	merge(&m.NetworkTXBytes, &executor.NetworkTXBytes)
	merge(&m.EncoderStagingCopyBytes, &executor.EncoderStagingCopyBytes)
	merge(&m.NV12ToRGBAFrames, &executor.NV12ToRGBAFrames)
	merge(&m.RGBAToNV12Frames, &executor.RGBAToNV12Frames)
	merge(&m.CUDACompositeFrames, &executor.CUDACompositeFrames)
	merge(&m.GPUUtilizationAvg, &executor.GPUUtilizationAvg)
	merge(&m.GPUUtilizationPeak, &executor.GPUUtilizationPeak)
	merge(&m.NVENCUtilizationAvg, &executor.NVENCUtilizationAvg)
	merge(&m.NVDECUtilizationAvg, &executor.NVDECUtilizationAvg)
	merge(&m.VRAMUsedPeakMB, &executor.VRAMUsedPeakMB)
}

func measured(m Metric) (int64, bool) {
	if int64(m) == NotInstrumented {
		return 0, false
	}
	return int64(m), true
}

// exclusiveAccountedMS returns non-overlapping wall time. Diagnostic subphase
// metrics are deliberately excluded whenever their owning wall is available.
func (m *RenderMetricsV2) exclusiveAccountedMS() int64 {
	var total int64
	add := func(metric Metric) bool {
		if v, ok := measured(metric); ok {
			total += v
			return true
		}
		return false
	}

	// Upstream work whose only available measurement is its owned subphase.
	add(m.AssetMaterializeMS)
	add(m.SubtitleCompileMS)

	// Render wall owns queue + executor service + mux and every engine
	// diagnostic. If the worker wall is unavailable, fall back to a set of
	// non-overlapping engine-owned phases. Subtitle/watermark timings are
	// nested diagnostics of CompositeMS and are never added separately.
	if !add(m.RenderWallMS) {
		add(m.RendererStartupMS)
		// ProbeMS is a diagnostic INSIDE whichever render-service wall is
		// available below: adding it next to a measured service wall would
		// count the renderer's output probe twice. It is only additive when
		// the service wall itself is unavailable.
		if _, serviceMeasured := measured(m.ChrononServiceMS); serviceMeasured {
			add(m.ChrononQueueWaitMS)
			add(m.ChrononServiceMS)
		} else {
			add(m.ProbeMS)
			add(m.ChrononQueueWaitMS)
			add(m.DecodeMS)
			add(m.CompositeMS)
			add(m.FrameConversionMS)
			add(m.EncodeMS)
			add(m.RendererOutputFinalizeMS)
		}
		add(m.AudioMuxMS)
	}

	// PublicationTotalMS owns hash + concurrent Drive uploads + taxonomy +
	// durable asset commit. Only fall back to child diagnostics if the owner
	// wall is absent; drive and artifact work can overlap, so max is safer
	// than an invalid sum in that fallback case.
	if !add(m.PublicationTotalMS) {
		artifact, artifactOK := measured(m.ArtifactPublishMS)
		drive, driveOK := measured(m.DriveUploadMS)
		switch {
		case artifactOK && driveOK:
			if artifact > drive {
				total += artifact
			} else {
				total += drive
			}
		case artifactOK:
			total += artifact
		case driveOK:
			total += drive
		}
	}
	return total
}

// Compute derives aggregate metrics from real owner-measured walls.
func (m *RenderMetricsV2) Compute(durationSec float64) {
	if int64(m.TotalMS) == NotInstrumented {
		m.UnaccountedMS = Metric(NotInstrumented)
		m.UnattributedMS = Metric(NotInstrumented)
	} else {
		accounted := m.exclusiveAccountedMS()
		total := int64(m.TotalMS)
		unattributed := total - accounted
		if unattributed < 0 {
			// Clock granularity/rounding may make a set of owner walls exceed the
			// enclosing wall by a few milliseconds. Negative mystery time is not
			// meaningful, so clamp the derived diagnostic only.
			unattributed = 0
		}
		m.UnaccountedMS = Metric(unattributed)
		m.UnattributedMS = Metric(unattributed)
	}

	if int64(m.TotalMS) != NotInstrumented && int64(m.TotalMS) > 0 && m.Frames > 0 {
		totalSec := float64(int64(m.TotalMS)) / 1000.0
		m.TotalFPS = float64(m.Frames) / totalSec
		if durationSec > 0 {
			m.SpeedFactor = durationSec / totalSec
			m.RealtimeFactor = m.SpeedFactor
		}
	}
	// RealtimeFactor is the USER-FACING speed: media duration over the
	// end-to-end request wall, when that wall was measured. TotalFPS above
	// remains the throughput of THIS job wall (labelled as such); the two
	// measures are not interchangeable on the async path.
	if v, ok := measured(m.RequestToArtifactMS); ok && v > 0 && durationSec > 0 {
		m.RealtimeFactor = durationSec / (float64(v) / 1000.0)
	}
	if int64(m.RenderWallMS) != NotInstrumented && int64(m.RenderWallMS) >= 0 && durationSec > 0 {
		renderSec := float64(int64(m.RenderWallMS)) / 1000.0
		m.ProcessingXRT = renderSec / durationSec
		if renderSec > 0 {
			m.SpeedFactor = durationSec / renderSec
		}
	}
	// RenderFPS authority: an engine-measured value (Chronon's summary
	// render_loop_fps, recorded via SetEngineRenderFPS) is the engine's own
	// throughput — frames actually pushed through the loop — and is NEVER
	// overwritten by a derivation from a different boundary. Otherwise derive
	// from the render wall only, as frames per second of the RENDER boundary.
	// RenderFPS is NEVER derived from CompositeMS: that field is a GPU
	// sub-phase accumulator (single-digit ms for hundreds of frames), so
	// dividing by it inflated render_fps by orders of magnitude (456 frames /
	// 12 ms composite reported "38 000 fps"), and it is a nested diagnostic of
	// the render wall, not a render boundary of its own. Every production
	// executor reports a wall (the clip.render worker always records
	// RenderWallMS; the engine may additionally supply its own summary fps),
	// so a missing wall means "no render throughput measurement" and the
	// report stays at 0 rather than fabricating one from a sub-phase.
	if !m.renderFPSMeasured {
		if int64(m.RenderWallMS) != NotInstrumented && int64(m.RenderWallMS) > 0 && m.Frames > 0 {
			m.RenderFPS = float64(m.Frames) / (float64(int64(m.RenderWallMS)) / 1000.0)
		}
	}
}
