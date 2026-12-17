package rustexec

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

const ProtocolVersion = "mediaexec.v2"

type Operation string

const (
	OperationHealth             Operation = "health"
	OperationProbe              Operation = "probe"
	OperationCutBatch           Operation = "cut_batch"
	OperationNormalize          Operation = "normalize"
	OperationCutCopy            Operation = "cut_copy"
	OperationCutAndNormalize    Operation = "cut_and_normalize"
	OperationExtractFrame       Operation = "extract_frame"
	OperationGenerateProxy      Operation = "generate_proxy"
	OperationGenerateStoryboard Operation = "generate_storyboard"
	OperationRemuxHLS           Operation = "remux_hls"
	OperationTrim               Operation = "trim"
	OperationMergeInputs        Operation = "merge_inputs"
	OperationRemoveSilence      Operation = "remove_silence"
	OperationRenderAudioPlan    Operation = "render_audio_plan"
	OperationPreflight          Operation = "preflight"
)

func (o Operation) String() string { return string(o) }

func (o Operation) valid() bool {
	switch o {
	case OperationHealth, OperationProbe, OperationCutBatch, OperationNormalize,
		OperationCutCopy, OperationCutAndNormalize,
		OperationExtractFrame, OperationGenerateProxy, OperationGenerateStoryboard,
		OperationRemuxHLS, OperationTrim,
		OperationMergeInputs, OperationRemoveSilence, OperationRenderAudioPlan,
		OperationPreflight:
		return true
	default:
		return false
	}
}

type request struct {
	Version          string    `json:"version"`
	Operation        Operation `json:"operation"`
	FFmpegPath       string    `json:"ffmpeg_path,omitempty"`
	SourcePath       string    `json:"source_path,omitempty"`
	OutputPath       string    `json:"output_path,omitempty"`
	TimestampSec     float64   `json:"timestamp_sec,omitempty"`
	StartSec         float64   `json:"start_sec,omitempty"`
	EndSec           float64   `json:"end_sec,omitempty"`
	IntervalFrames   uint32    `json:"interval_frames,omitempty"`
	Columns          uint32    `json:"columns,omitempty"`
	Rows             uint32    `json:"rows,omitempty"`
	Codec            string    `json:"codec,omitempty"`
	Preset           string    `json:"preset,omitempty"`
	CRF              int       `json:"crf,omitempty"`
	Width            uint32    `json:"width,omitempty"`
	Height           uint32    `json:"height,omitempty"`
	FPSNum           uint32    `json:"fps_num,omitempty"`
	FPSDen           uint32    `json:"fps_den,omitempty"`
	KeyframeInterval uint32    `json:"keyframe_interval,omitempty"`
	AudioCodec       string    `json:"audio_codec,omitempty"`
	AudioBitrate     string    `json:"audio_bitrate,omitempty"`
	SampleRate       uint32    `json:"sample_rate,omitempty"`
	Channels         uint32    `json:"channels,omitempty"`
	// MaxParallelCuts is the Go-owned cut fanout capacity policy. Zero
	// (omitempty) keeps the Rust executor's historical default (3); the
	// executor fails closed on values above its validated ceiling.
	MaxParallelCuts uint32 `json:"max_parallel_cuts,omitempty"`
	// DecodeAccelerator is the Go-owned decode policy (auto|none|cuda|qsv|vaapi).
	// Empty (omitempty) keeps the Rust executor's historical auto behaviour,
	// where the encoder codec family selects the hwaccel backend. An explicit
	// value decouples decode from encode: a GPU can decode while libx264 emits
	// the canonical bitstream.
	DecodeAccelerator string `json:"decode_accelerator,omitempty"`
	// EncoderThreads is the opt-in encoder thread budget (`-threads`). Zero
	// (omitempty) leaves the value to FFmpeg's own heuristic.
	EncoderThreads uint32          `json:"encoder_threads,omitempty"`
	DurationSec    float64         `json:"duration_sec,omitempty"`
	KeepAudio      bool            `json:"keep_audio,omitempty"`
	NoAudio        bool            `json:"no_audio,omitempty"`
	InputPaths     []string        `json:"input_paths,omitempty"`
	Jobs           []cutRequestJob `json:"jobs,omitempty"`
	MaxDurationSec float64         `json:"max_duration_sec,omitempty"`
	AudioPlan      json.RawMessage `json:"audio_plan,omitempty"`
	AudioAssets    []audioAsset    `json:"audio_assets,omitempty"`
	// Preflight is the typed, read-only pre-render payload. The report comes
	// back in response.Preflight and Go derives the blocking decision.
	Preflight *PreflightRequest `json:"preflight,omitempty"`
	// Copyright is the opt-in anti-rematch treatment (mediaexec.v2
	// `copyright`). Absent keeps the historical byte-identical cut; present
	// makes the executor append the zoom/mirror/old-TV filters to the
	// canonical chain. cut_copy rejects it, so the caller must have selected
	// the re-encode path.
	Copyright *cutRequestCopyright `json:"copyright,omitempty"`
}

// cutRequestCopyright is the wire shape of mediaexec.v2's `copyright` object
// (BrainRust contract/mediaexec.v2/request.schema.json: zoom_percent 0..25,
// mirror, old_tv_audio). All three keys are always emitted so the treatment
// is auditable in the request log; Rust defaults each field anyway.
type cutRequestCopyright struct {
	ZoomPercent float64 `json:"zoom_percent"`
	Mirror      bool    `json:"mirror"`
	OldTVAudio  bool    `json:"old_tv_audio"`
}

// Validate checks the transport envelope and the operation-specific required
// paths before the request reaches the Rust process. Capability-specific
// profile validation remains owned by the Rust execution contract.
func (r request) Validate() error {
	if r.Version != ProtocolVersion {
		return fmt.Errorf("unsupported protocol version: %q", r.Version)
	}
	if !r.Operation.valid() {
		return fmt.Errorf("unsupported media operation: %q", r.Operation)
	}
	// Mirror the executor's fail-closed bounds so a bad treatment is a Go
	// error before the process spawn, never a failed render after a
	// successful download.
	if c := r.Copyright; c != nil {
		if math.IsNaN(c.ZoomPercent) || math.IsInf(c.ZoomPercent, 0) || c.ZoomPercent < 0 || c.ZoomPercent > 25 {
			return fmt.Errorf("copyright.zoom_percent must be between 0 and 25, got %v", c.ZoomPercent)
		}
	}
	requireSource := func() error {
		if strings.TrimSpace(r.SourcePath) == "" {
			return fmt.Errorf("%s: source_path is required", r.Operation)
		}
		return nil
	}
	requireOutput := func() error {
		if strings.TrimSpace(r.OutputPath) == "" {
			return fmt.Errorf("%s: output_path is required", r.Operation)
		}
		return nil
	}
	switch r.Operation {
	case OperationHealth:
		return nil
	case OperationMergeInputs:
		if strings.TrimSpace(r.OutputPath) == "" {
			return fmt.Errorf("%s: output_path is required", r.Operation)
		}
		if len(r.InputPaths) == 0 {
			return fmt.Errorf("%s: input_paths are required", r.Operation)
		}
		return nil
	case OperationRemoveSilence:
		if err := requireSource(); err != nil {
			return err
		}
		return requireOutput()
	case OperationRenderAudioPlan:
		if err := requireOutput(); err != nil {
			return err
		}
		if len(r.AudioPlan) == 0 || string(r.AudioPlan) == "null" {
			return fmt.Errorf("%s: audio_plan is required", r.Operation)
		}
		return nil
	case OperationPreflight:
		if r.Preflight == nil {
			return fmt.Errorf("%s: preflight is required", r.Operation)
		}
		return nil
	case OperationProbe:
		return requireSource()
	case OperationCutBatch:
		if err := requireSource(); err != nil {
			return err
		}
		if len(r.Jobs) == 0 {
			return fmt.Errorf("%s: jobs are required", r.Operation)
		}
		return nil
	case OperationCutCopy, OperationNormalize, OperationCutAndNormalize,
		OperationExtractFrame, OperationGenerateProxy,
		OperationGenerateStoryboard, OperationRemuxHLS, OperationTrim:
		if err := requireSource(); err != nil {
			return err
		}
		return requireOutput()
	default:
		return fmt.Errorf("unsupported media operation: %q", r.Operation)
	}
}

type audioAsset struct {
	AssetID string `json:"asset_id"`
	Path    string `json:"path"`
}

type response struct {
	OK         bool           `json:"ok"`
	Operation  string         `json:"operation"`
	SourcePath string         `json:"source_path"`
	Items      []cutItem      `json:"items"`
	Metadata   *mediaMetadata `json:"metadata"`
	// Metrics carries the operation's real consumption, measured in the
	// process that owns the work: the Rust media executor reports its child
	// FFmpeg wall/CPU time, input/output bytes, cache outcome and frame
	// counts. Nil (absent) means the executor did not report metrics; the
	// Go boundary then falls back to its own measurements.
	Metrics *OperationMetrics `json:"metrics,omitempty"`
	// Preflight is present only on a `preflight` response. The envelope OK
	// reports that the check ran; Preflight.OK reports that the plan passed.
	Preflight *PreflightReport `json:"preflight,omitempty"`
	// TransformReceipt is the executor-confirmed copyright proof (absent on
	// untreated renders and legacy binaries).
	TransformReceipt *kernelmedia.TransformReceipt `json:"transform_receipt,omitempty"`
	Error            string                        `json:"error"`
}

// OperationMetrics is the standard per-operation metrics block returned by
// the Rust media executor. CPU time is the child FFmpeg consumption (not an
// estimate from wall time × CPU %), so concurrent renders attribute cost to
// the right operation. Fields are zero when not applicable (e.g. frames stay
// 0 on copy-only mux paths).
type OperationMetrics struct {
	WallMS         int64 `json:"wall_ms"`
	CPUUserMS      int64 `json:"cpu_user_ms"`
	CPUSystemMS    int64 `json:"cpu_system_ms"`
	InputBytes     int64 `json:"input_bytes"`
	OutputBytes    int64 `json:"output_bytes"`
	CacheHit       bool  `json:"cache_hit"`
	FramesDecoded  int64 `json:"frames_decoded"`
	FramesEncoded  int64 `json:"frames_encoded"`
	PeakRSSBytes   int64 `json:"peak_rss_bytes"`
	DiskReadBytes  int64 `json:"disk_read_bytes"`
	DiskWriteBytes int64 `json:"disk_write_bytes"`
	NetworkRXBytes int64 `json:"network_rx_bytes"`
	NetworkTXBytes int64 `json:"network_tx_bytes"`
}

type cutRequestJob struct {
	JobID      string  `json:"job_id"`
	StartSec   float64 `json:"start_sec"`
	EndSec     float64 `json:"end_sec"`
	OutputPath string  `json:"output_path"`
}

type cutItem struct {
	JobID                string                        `json:"job_id"`
	OutputPath           string                        `json:"output_path"`
	Status               string                        `json:"status"`
	SizeBytes            int64                         `json:"size_bytes"`
	DurationSec          float64                       `json:"duration_sec"`
	SHA256               string                        `json:"sha256"`
	VideoExtradataSHA256 string                        `json:"video_extradata_sha256"`
	TransformReceipt     *kernelmedia.TransformReceipt `json:"transform_receipt,omitempty"`
	Error                string                        `json:"error"`
}

type mediaMetadata struct {
	DurationSec          float64             `json:"duration_sec"`
	Bitrate              int64               `json:"bitrate"`
	Width                uint32              `json:"width"`
	Height               uint32              `json:"height"`
	FPS                  float64             `json:"fps"`
	VideoCodec           string              `json:"video_codec"`
	VideoExtradataSHA256 string              `json:"video_extradata_sha256"`
	PixelFormat          string              `json:"pixel_format"`
	FormatName           string              `json:"format_name"`
	StreamCount          uint32              `json:"stream_count"`
	VideoStreamCount     uint32              `json:"video_stream_count"`
	AudioStreamCount     uint32              `json:"audio_stream_count"`
	AudioEdits           []audioEditMetadata `json:"audio_edits,omitempty"`
	FPSNum               uint32              `json:"fps_num"`
	FPSDen               uint32              `json:"fps_den"`
	AudioCodec           string              `json:"audio_codec"`
	AudioProfile         string              `json:"audio_profile"`
	SampleRate           uint32              `json:"sample_rate"`
	Channels             uint32              `json:"channels"`
	StartPTS             int64               `json:"start_pts"`
	HasVideo             bool                `json:"has_video"`
	HasAudio             bool                `json:"has_audio"`
	// Stage timings populated only by render_audio_plan (prepare/loudness →
	// mix → AAC encode → probe → hash). Zero everywhere else;
	// final_audio_sha256 is the digest Rust computed over the published
	// output. PrepareMS/LoudnessMS cover the pre-mix block: source probing and
	// chain resolution, of which the BGM whole-asset mean-volume measurement
	// is reported separately.
	PrepareMS        int64  `json:"prepare_ms"`
	LoudnessMS       int64  `json:"loudness_ms"`
	MixMS            int64  `json:"mix_ms"`
	AACEncodeMS      int64  `json:"aac_encode_ms"`
	ProbeMS          int64  `json:"probe_ms"`
	HashMS           int64  `json:"hash_ms"`
	FFmpegMS         int64  `json:"ffmpeg_ms"`
	FinalAudioSHA256 string `json:"final_audio_sha256"`
	// Audio copy policy outcome (copy verbatim vs one certified
	// conversion).
	AudioCopyEligible *bool `json:"audio_copy_eligible,omitempty"`
	AudioEncodePasses *int  `json:"audio_encode_passes,omitempty"`
	// AudioEncodeSegments is the number of parallel encode windows that
	// produced the master. Absent/1 = one encode command; N>1 = N windows
	// encoded concurrently and joined with an AAC stream copy.
	AudioEncodeSegments *uint32 `json:"audio_encode_segments,omitempty"`
	// GPU counters are Chronon-owned (the queue artifact metrics). The Rust
	// zero-copy counters (gpu_copy_bytes / video_zero_copy) were removed with
	// the PATH B CUDA hybrid.
	GPUUploadBytes          *uint64  `json:"gpu_upload_bytes,omitempty"`
	GPUReadbackBytes        *uint64  `json:"gpu_readback_bytes,omitempty"`
	EncoderStagingCopyBytes *uint64  `json:"encoder_staging_copy_bytes,omitempty"`
	NV12ToRGBAFrames        *uint64  `json:"nv12_to_rgba_frames,omitempty"`
	RGBAToNV12Frames        *uint64  `json:"rgba_to_nv12_frames,omitempty"`
	CUDACompositeFrames     *uint64  `json:"cuda_composite_frames,omitempty"`
	GPUUtilizationAvg       *float64 `json:"gpu_utilization_avg,omitempty"`
	GPUUtilizationPeak      *float64 `json:"gpu_utilization_peak,omitempty"`
	NVENCUtilizationAvg     *float64 `json:"nvenc_utilization_avg,omitempty"`
	NVDECUtilizationAvg     *float64 `json:"nvdec_utilization_avg,omitempty"`
	VRAMUsedPeakMB          *uint64  `json:"vram_used_peak_mb,omitempty"`
	// Fine-grained render phases are optional until the owning executor
	// measures them; nil preserves NOT_INSTRUMENTED semantics.
	DecodeMS *int64 `json:"decode_ms,omitempty"`
	EncodeMS *int64 `json:"encode_ms,omitempty"`
}

type audioEditMetadata struct {
	SourceStartUS int64 `json:"source_start_us"`
	SourceEndUS   int64 `json:"source_end_us"`
	OutputStartUS int64 `json:"output_start_us"`
	OutputEndUS   int64 `json:"output_end_us"`
}

// Wire DTOs for mediaexec.v2. These types intentionally contain only the
// transport contract; capability adapters live in the neighboring files.
