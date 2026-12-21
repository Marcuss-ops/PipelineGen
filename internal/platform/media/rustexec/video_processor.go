package rustexec

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	kerneldigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"go.uber.org/zap"
)

type VideoProcessor struct {
	client  *Client
	policy  mediaexec.EncoderPolicy
	profile mediaexec.VideoProfile
	// maxParallelCuts is the Go-owned cut fanout capacity policy. Zero
	// keeps the wire default (the Rust executor's historical 3).
	maxParallelCuts int
	// decodeAccelerator is the Go-owned decode policy (auto|none|cuda|qsv|vaapi).
	// Empty keeps the executor's historical auto behaviour.
	decodeAccelerator string
	// encoderThreads is the opt-in encoder thread budget (-threads). Zero
	// leaves the value to FFmpeg's heuristic.
	encoderThreads int
	// certifier proves a cut stock clip starts at PTS 0 before it is
	// published (ticket belen-stefano-postmortem/01). Nil keeps the legacy
	// unit-test fixtures that do not produce real mp4 bytes; every production
	// constructor sets it.
	certifier stockClipCertifier
}

// CombinedAudioRenderer is the production bridge from the durable script
// workflow to the Rust audio execution plane. Timing decisions are completed
// before this adapter is called.
type CombinedAudioRenderer struct{ processor *VideoProcessor }

func NewCombinedAudioRenderer(processor *VideoProcessor) (*CombinedAudioRenderer, error) {
	if processor == nil {
		return nil, fmt.Errorf("combined audio renderer requires a video processor")
	}
	return &CombinedAudioRenderer{processor: processor}, nil
}

func (r *CombinedAudioRenderer) Render(ctx context.Context, plan audio.CompiledAudioPlan, assets audio.ResolvedAudioAssets) (kernelaudio.FinalAudioReference, kernelaudio.AudioPipelineMetrics, error) {
	if r == nil || r.processor == nil {
		return kernelaudio.FinalAudioReference{}, kernelaudio.AudioPipelineMetrics{}, fmt.Errorf("combined audio renderer is not configured")
	}
	if plan.PlanSHA256 == "" {
		return kernelaudio.FinalAudioReference{}, kernelaudio.AudioPipelineMetrics{}, fmt.Errorf("combined audio plan hash is missing")
	}
	output, err := audio.FinalAudioOutputPath(plan.PlanSHA256)
	if err != nil {
		return kernelaudio.FinalAudioReference{}, kernelaudio.AudioPipelineMetrics{}, err
	}
	started := time.Now()
	asset, stageMetrics, err := r.processor.RenderAudioPlanWithMetrics(ctx, plan, assets, output)
	if err != nil {
		return kernelaudio.FinalAudioReference{}, kernelaudio.AudioPipelineMetrics{}, err
	}
	metrics := stageMetrics
	metrics.TotalMS = time.Since(started).Milliseconds()
	metrics.AudioDurationMS = asset.DurationMS
	// The single-encode contract is enforced by the Rust execution plane
	// (render_audio_plan AAC-encodes the master exactly once; the mix runs as
	// parallel lossless stem passes reported in MixMS); the report value
	// comes from there. This fallback only covers an older binary that did
	// not emit the count.
	if metrics.AudioEncodePasses <= 0 {
		metrics.AudioEncodePasses = 1
	}
	if metrics.AudioEncodeSegments <= 0 {
		metrics.AudioEncodeSegments = 1
	}
	return kernelaudio.FinalAudioReference{
		AssetID: asset.AssetID, Path: output, Container: strings.TrimPrefix(filepath.Ext(output), "."),
		AudioContractVersion: asset.AudioContractVersion,
		AudioPlanVersion:     asset.AudioPlanVersion, PlanSHA256: asset.AudioPlanSHA256,
		FinalAudioSHA256: asset.FinalAudioSHA256, Codec: asset.Codec, Profile: asset.Profile,
		SampleRate: asset.SampleRate, Channels: asset.Channels, ChannelLayout: asset.ChannelLayout,
		Bitrate: asset.Bitrate, DurationUS: asset.DurationMS * 1000, DurationMS: asset.DurationMS,
		StartPTS: asset.StartPTS, SizeBytes: asset.SizeBytes, FinalMix: asset.FinalMix, CopyEligible: asset.CopyEligible,
	}, metrics, nil
}

func NewVideoProcessor(binaryPath, ffmpegPath string, log *zap.Logger) *VideoProcessor {
	return NewVideoProcessorWithExecutor(NewExecutor(binaryPath, ffmpegPath, log), log)
}

func NewVideoProcessorWithExecutor(executor *Executor, log *zap.Logger) *VideoProcessor {
	return &VideoProcessor{client: NewClientWithExecutor(executor, log), certifier: stdioStockClipCertifier{}}
}

// NewConfiguredVideoProcessor binds the single Go-owned encoder policy to all
// encoding capabilities exposed by this adapter. Probe and copy operations do
// not use it; encoded operations fail closed when it is absent.
func NewConfiguredVideoProcessor(binaryPath, ffmpegPath string, policy mediaexec.EncoderPolicy, profile mediaexec.VideoProfile, log *zap.Logger) *VideoProcessor {
	processor := NewConfiguredVideoProcessorWithExecutor(NewExecutor(binaryPath, ffmpegPath, log), policy, profile, log)
	processor.certifier = stdioStockClipCertifier{ffmpegPath: ffmpegPath}
	return processor
}

func NewConfiguredVideoProcessorWithExecutor(executor *Executor, policy mediaexec.EncoderPolicy, profile mediaexec.VideoProfile, log *zap.Logger) *VideoProcessor {
	return &VideoProcessor{client: NewClientWithExecutor(executor, log), policy: policy, profile: profile}
}

// NewConfiguredVideoProcessorWithExecutionConfig binds the FULL Go-owned
// media execution contract — encoder policy, artifact profile, and cut
// capacity policy — to the capabilities this adapter exposes. Callers that
// only carry policy/profile keep the historical constructor; only the
// cut_batch path consumes the capacity value.
func NewConfiguredVideoProcessorWithExecutionConfig(executor *Executor, exec mediaexec.ExecutionConfig, log *zap.Logger) *VideoProcessor {
	return &VideoProcessor{
		client: NewClientWithExecutor(executor, log), policy: exec.Policy, profile: exec.Profile,
		maxParallelCuts: exec.MaxParallelCuts, decodeAccelerator: exec.DecodeAccelerator,
		encoderThreads: exec.EncoderThreads,
	}
}

func (p *VideoProcessor) policyFor(codec, preset string, crf int) (string, string, int, error) {
	if codec == "" {
		codec = p.policy.Codec
	}
	if preset == "" {
		preset = p.policy.Preset
	}
	if crf <= 0 {
		crf = p.policy.CRF
	}
	if codec == "" || preset == "" || crf <= 0 {
		return "", "", 0, fmt.Errorf("ENCODER_POLICY_REQUIRED: Go did not provide a complete video encoder policy")
	}
	return codec, preset, crf, nil
}

func (p *VideoProcessor) Normalize(ctx context.Context, input, output string, opts mediaexec.NormalizeOptions) error {
	codec, preset, crf, err := p.policyFor(normalizeCodec(opts), normalizePreset(opts), normalizeCRF(opts))
	if err != nil {
		return err
	}
	profile, err := p.resolvedProfile(normalizeProfile(opts))
	if err != nil {
		return err
	}
	if err := validateCanonicalEncode(codec, preset, crf, profile); err != nil {
		return err
	}
	if err := p.run(ctx, request{
		Operation: "normalize", SourcePath: input, OutputPath: output,
		Width: uint32(profile.Width), Height: uint32(profile.Height), FPSNum: uint32(profile.FPSNum), FPSDen: uint32(profile.FPSDen),
		KeyframeInterval: uint32(profile.KeyframeInterval),
		AudioCodec:       profile.AudioCodec, AudioBitrate: profile.AudioBitrate,
		SampleRate: uint32(profile.SampleRate), Channels: uint32(profile.Channels),
		Codec: codec, Preset: preset, CRF: crf,
		DurationSec: durationSeconds(opts), KeepAudio: opts.KeepAudio,
	}); err != nil {
		return err
	}
	return p.verifyCanonicalVideoOutput(ctx, output)
}

func durationSeconds(opts mediaexec.NormalizeOptions) float64 {
	if opts.DisableDuration {
		return 0
	}
	return float64(opts.Duration)
}

func durationFromSeconds(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}

// parseTimeSeconds converts a media timestamp to seconds. It accepts BOTH
// the plain float-seconds form used by stock/audio callers ("0", "15.5")
// and the HH:MM:SS.mmm form produced by youtube_pipeline.formatTime
// ("00:00:15.000"). Previously only strconv.ParseFloat was used, so the
// formatted timestamps failed to parse and degraded to endSec=0, which made
// the Rust cut run `-t 0` and publish an empty 262-byte MP4 stub while
// still returning ok=true (the root cause of the silent stub clips).
func parseTimeSeconds(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty timestamp")
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
		return v, nil
	}
	// HH:MM:SS.mmm (or HH:MM:SS) — split on ':' so the seconds field keeps
	// its optional fractional part ("15.000" → 15.0).
	parts := strings.Split(s, ":")
	if len(parts) == 2 || len(parts) == 3 {
		var secs float64
		for i, part := range parts {
			v, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid timestamp %q: %w", s, err)
			}
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) || (i > 0 && v >= 60) {
				return 0, fmt.Errorf("invalid timestamp %q", s)
			}
			secs = secs*60 + v
		}
		return secs, nil
	}
	return 0, fmt.Errorf("invalid timestamp %q", s)
}

func parseCutRange(start, end string, allowEmpty bool) (float64, float64, error) {
	if allowEmpty && strings.TrimSpace(start) == "" && strings.TrimSpace(end) == "" {
		return 0, 0, nil
	}
	startSec, err := parseTimeSeconds(start)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid start timestamp: %w", err)
	}
	endSec, err := parseTimeSeconds(end)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid end timestamp: %w", err)
	}
	if endSec <= startSec {
		return 0, 0, fmt.Errorf("invalid timestamp range: end must be after start")
	}
	return startSec, endSec, nil
}

func (p *VideoProcessor) CutCopy(ctx context.Context, input, output, start, end string, noAudio bool) error {
	startSec, endSec, err := parseCutRange(start, end, true)
	if err != nil {
		return err
	}
	return p.run(ctx, request{Operation: "cut_copy", SourcePath: input, OutputPath: output, StartSec: startSec, EndSec: endSec, NoAudio: noAudio})
}

func (p *VideoProcessor) CutAndNormalize(ctx context.Context, input, output, start, end string, opts mediaexec.CutAndNormalizeOptions) error {
	_, err := p.CutAndNormalizeWithReceipt(ctx, input, output, start, end, opts)
	return err
}

// CutAndNormalizeWithReceipt is the receipt-returning canonical cut. When a
// copyright treatment is requested the executor receipt is verified against
// the requested policy AND the final output SHA-256 before the result is
// accepted; any mismatch removes the unpublished output and fails closed.
func (p *VideoProcessor) CutAndNormalizeWithReceipt(ctx context.Context, input, output, start, end string, opts mediaexec.CutAndNormalizeOptions) (mediaexec.TransformReceipt, error) {
	startSec, endSec, err := parseCutRange(start, end, false)
	if err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	profile, err := p.resolvedProfile(cutProfile(opts))
	if err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	codec, preset, crf, err := p.policyFor(cutCodec(opts), cutPreset(opts), cutCRF(opts))
	if err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	if err := validateCanonicalEncode(codec, preset, crf, profile); err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	resp, err := p.client.call(ctx, p.cutAndNormalizeWire(input, output, startSec, endSec, opts, profile, codec, preset, crf))
	if err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	var receipt mediaexec.TransformReceipt
	if opts.Copyright.Active() {
		if resp.TransformReceipt == nil {
			_ = os.Remove(output)
			return mediaexec.TransformReceipt{}, fmt.Errorf("COPYRIGHT_RECEIPT_MISSING: rust media cut_and_normalize returned no transform_receipt")
		}
		receipt = *resp.TransformReceipt
		outputSHA, _, hashErr := kerneldigest.SHA256File(output)
		if hashErr != nil {
			_ = os.Remove(output)
			return mediaexec.TransformReceipt{}, fmt.Errorf("COPYRIGHT_RECEIPT_SHA: hash final output: %w", hashErr)
		}
		if err := receipt.ValidateFor(opts.Copyright, outputSHA, opts.NoAudio); err != nil {
			_ = os.Remove(output)
			return mediaexec.TransformReceipt{}, err
		}
	}
	if err := p.verifyCanonicalVideoOutput(ctx, output); err != nil {
		return mediaexec.TransformReceipt{}, err
	}
	return receipt, nil
}

// cutAndNormalizeWire builds the executor request for a canonical clip cut.
// It is separate from CutAndNormalize so the wire-level capacity knobs can be
// asserted without spawning FFmpeg.
func (p *VideoProcessor) cutAndNormalizeWire(input, output string, startSec, endSec float64, opts mediaexec.CutAndNormalizeOptions, profile mediaexec.VideoProfile, codec, preset string, crf int) request {
	return request{
		Operation: "cut_and_normalize", SourcePath: input, OutputPath: output,
		StartSec: startSec, EndSec: endSec, NoAudio: opts.NoAudio,
		Width: uint32(profile.Width), Height: uint32(profile.Height), FPSNum: uint32(profile.FPSNum), FPSDen: uint32(profile.FPSDen),
		KeyframeInterval: uint32(profile.KeyframeInterval),
		AudioCodec:       profile.AudioCodec, AudioBitrate: profile.AudioBitrate,
		SampleRate: uint32(profile.SampleRate), Channels: uint32(profile.Channels),
		Codec: codec, Preset: preset, CRF: crf,
		// Same opt-in thread budget Cut already passes. Without it
		// CutAndNormalize left the field at 0, so every concurrent x264
		// encode used FFmpeg's ~1.5x-cores heuristic. 0 still omits the
		// field entirely (historical bit-reproducible default).
		EncoderThreads: uint32(p.encoderThreads),
		Copyright:      copyrightWire(opts.Copyright),
	}
}

// copyrightWire carries the treatment into the mediaexec.v2 request. nil in,
// nil out — an untreated render must stay byte-identical and key-free.
func copyrightWire(in *kernelmedia.CopyrightTransform) *cutRequestCopyright {
	if in == nil {
		return nil
	}
	return &cutRequestCopyright{
		ZoomPercent: in.ZoomPercent,
		Mirror:      in.Mirror,
		OldTVAudio:  in.OldTVAudio,
	}
}

func validateCanonicalEncode(codec, preset string, crf int, profile mediaexec.VideoProfile) error {
	contract := kernelmedia.DefaultAssemblyMediaContractV2()
	if !kernelmedia.IsCanonicalVideoEncoder(codec, preset, crf) {
		return fmt.Errorf("CANONICAL_VIDEO_ENCODER_REQUIRED: expected %s/%s/crf%d, got %s/%s/crf%d", kernelmedia.CanonicalVideoCodec, kernelmedia.CanonicalVideoPreset, kernelmedia.CanonicalVideoCRF, codec, preset, crf)
	}
	if profile.Width != contract.Width || profile.Height != contract.Height || profile.FPSNum != contract.FPS.Num || profile.FPSDen != contract.FPS.Den || profile.KeyframeInterval != contract.KeyframeInterval {
		return fmt.Errorf("CANONICAL_VIDEO_PROFILE_REQUIRED: expected %dx%d@%d/%d GOP %d", contract.Width, contract.Height, contract.FPS.Num, contract.FPS.Den, contract.KeyframeInterval)
	}
	return nil
}

func (p *VideoProcessor) verifyCanonicalVideoOutput(ctx context.Context, path string) error {
	result, err := p.client.call(ctx, request{Operation: OperationProbe, SourcePath: path})
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("probe encoded video output: %w", err)
	}
	// This gate certifies the OUTPUT of the local canonical encoder, so it stays
	// pinned to the libx264 record: admitting the NVENC identity here would let
	// an encoder-policy regression pass as a canonical encode. Source-facing
	// gates use IsCertifiedVideoExtradata instead.
	if result.Metadata == nil || !kerneldigest.IsCanonicalSHA256(result.Metadata.VideoExtradataSHA256) || result.Metadata.VideoExtradataSHA256 != kernelmedia.CanonicalVideoExtradataSHA256 {
		got := ""
		if result.Metadata != nil {
			got = result.Metadata.VideoExtradataSHA256
		}
		_ = os.Remove(path)
		return fmt.Errorf("CANONICAL_VIDEO_EXTRADATA_MISMATCH: output avcC SHA-256 %q, expected %s", got, kernelmedia.CanonicalVideoExtradataSHA256)
	}
	return nil
}

func (p *VideoProcessor) RemuxHLS(ctx context.Context, sourceURL, output string) error {
	return p.run(ctx, request{Operation: "remux_hls", SourcePath: sourceURL, OutputPath: output})
}

func (p *VideoProcessor) Probe(ctx context.Context, path string) (*mediaexec.MediaInfo, error) {
	result, err := p.client.call(ctx, request{Operation: "probe", SourcePath: path})
	if err != nil {
		return nil, err
	}
	if result.Metadata == nil {
		return nil, fmt.Errorf("rust media probe returned no metadata")
	}
	m := result.Metadata
	return &mediaexec.MediaInfo{
		Duration:             durationFromSeconds(m.DurationSec),
		VideoExtradataSHA256: m.VideoExtradataSHA256,
		Width:                int(m.Width), Height: int(m.Height), FPS: m.FPS,
		VideoCodec: m.VideoCodec, AudioCodec: m.AudioCodec,
		SampleRate: int(m.SampleRate), Channels: int(m.Channels),
		HasVideo: m.HasVideo, HasAudio: m.HasAudio,
		PixelFormat:      m.PixelFormat,
		FormatName:       m.FormatName,
		VideoStreamCount: int(m.VideoStreamCount),
		StreamCount:      int(m.StreamCount),
		AudioStreamCount: int(m.AudioStreamCount),
		FPSNum:           int(m.FPSNum),
		FPSDen:           int(m.FPSDen),
		AudioProfile:     m.AudioProfile,
	}, nil
}

func (p *VideoProcessor) ExtractFrame(ctx context.Context, input, output string, timestamp float64) error {
	return p.run(ctx, request{Operation: "extract_frame", SourcePath: input, OutputPath: output, TimestampSec: timestamp})
}

func (p *VideoProcessor) GenerateProxy(ctx context.Context, input, output string) error {
	codec, preset, crf, err := p.policyFor("", "", 0)
	if err != nil {
		return err
	}
	profile, err := p.resolvedProfile(mediaexec.VideoProfile{})
	if err != nil {
		return err
	}
	return p.run(ctx, request{Operation: "generate_proxy", SourcePath: input, OutputPath: output, Codec: codec, Preset: preset, CRF: crf,
		Width: uint32(profile.Width), Height: uint32(profile.Height), FPSNum: uint32(profile.FPSNum), FPSDen: uint32(profile.FPSDen), KeyframeInterval: uint32(profile.KeyframeInterval),
		AudioCodec: profile.AudioCodec, AudioBitrate: profile.AudioBitrate, SampleRate: uint32(profile.SampleRate), Channels: uint32(profile.Channels)})
}

func (p *VideoProcessor) GenerateStoryboard(ctx context.Context, input, output string, intervalFrames, cols, rows int) error {
	return p.run(ctx, request{Operation: "generate_storyboard", SourcePath: input, OutputPath: output, IntervalFrames: uint32(intervalFrames), Columns: uint32(cols), Rows: uint32(rows)})
}

func (p *VideoProcessor) MergeInputs(ctx context.Context, inputs []string, output string) error {
	return p.run(ctx, request{Operation: OperationMergeInputs, InputPaths: inputs, OutputPath: output})
}

func (p *VideoProcessor) RemoveSilence(ctx context.Context, input, output string) error {
	return p.run(ctx, request{Operation: OperationRemoveSilence, SourcePath: input, OutputPath: output})
}

// RemoveSilenceWithEdits returns the source-to-cleaned timeline edit map
// emitted by the media executor so speech timings can follow removed pauses.
func (p *VideoProcessor) RemoveSilenceWithEdits(ctx context.Context, input, output string) ([]audio.AudioEdit, error) {
	result, err := p.client.call(ctx, request{Operation: OperationRemoveSilence, SourcePath: input, OutputPath: output})
	if err != nil {
		return nil, err
	}
	if result.Metadata == nil {
		return nil, fmt.Errorf("remove_silence returned no edit metadata")
	}
	edits := make([]audio.AudioEdit, len(result.Metadata.AudioEdits))
	for i, edit := range result.Metadata.AudioEdits {
		edits[i] = audio.AudioEdit{SourceStartUS: edit.SourceStartUS, SourceEndUS: edit.SourceEndUS, OutputStartUS: edit.OutputStartUS, OutputEndUS: edit.OutputEndUS}
	}
	return edits, nil
}

func (p *VideoProcessor) RenderAudioPlan(ctx context.Context, plan audio.CompiledAudioPlan, assets audio.ResolvedAudioAssets, output string) (audio.FinalAudioAsset, error) {
	asset, _, err := p.RenderAudioPlanWithMetrics(ctx, plan, assets, output)
	return asset, err
}

// RenderAudioPlanWithMetrics is the same combined-audio render as
// RenderAudioPlan but also returns the per-stage timing metrics (mix, AAC
// encode, probe, hash) so the script runner can persist them durably.
func (p *VideoProcessor) RenderAudioPlanWithMetrics(ctx context.Context, plan audio.CompiledAudioPlan, assets audio.ResolvedAudioAssets, output string) (audio.FinalAudioAsset, kernelaudio.AudioPipelineMetrics, error) {
	if err := plan.Validate(); err != nil {
		return audio.FinalAudioAsset{}, kernelaudio.AudioPipelineMetrics{}, err
	}
	ctx = withRustExecutionTimeout(ctx, audioPlanExecutionTimeout(plan))
	planJSON, err := json.Marshal(plan)
	if err != nil {
		return audio.FinalAudioAsset{}, kernelaudio.AudioPipelineMetrics{}, fmt.Errorf("marshal audio plan: %w", err)
	}
	wireAssets := make([]audioAsset, len(assets))
	for i, asset := range assets {
		wireAssets[i] = audioAsset{AssetID: asset.AssetID, Path: asset.Path}
	}
	result, err := p.client.call(ctx, request{Operation: OperationRenderAudioPlan, OutputPath: output, AudioPlan: planJSON, AudioAssets: wireAssets})
	if err != nil {
		return audio.FinalAudioAsset{}, kernelaudio.AudioPipelineMetrics{}, err
	}
	if result.Metadata == nil {
		return audio.FinalAudioAsset{}, kernelaudio.AudioPipelineMetrics{}, fmt.Errorf("render_audio_plan returned no probe metadata")
	}
	var metrics kernelaudio.AudioPipelineMetrics
	metrics.PrepareMS = result.Metadata.PrepareMS
	metrics.LoudnessMS = result.Metadata.LoudnessMS
	metrics.MixMS = result.Metadata.MixMS
	metrics.AACEncodeMS = result.Metadata.AACEncodeMS
	metrics.ProbeMS = result.Metadata.ProbeMS
	metrics.HashMS = result.Metadata.HashMS
	// The execution plane (Rust) reports the AAC encode-pass count from the
	// point where the encode command is built; prefer it over any local
	// assumption so the report reflects the pipeline shape that actually ran.
	if result.Metadata.AudioEncodePasses != nil {
		metrics.AudioEncodePasses = *result.Metadata.AudioEncodePasses
	}
	// Parallel encode windows: reported by the Rust lane that split a long
	// linear master. 1 means a single encode command.
	if result.Metadata.AudioEncodeSegments != nil {
		metrics.AudioEncodeSegments = int(*result.Metadata.AudioEncodeSegments)
	}

	stat, err := os.Stat(output)
	if err != nil {
		return audio.FinalAudioAsset{}, metrics, fmt.Errorf("stat rendered audio: %w", err)
	}
	asset := audio.FinalAudioAsset{AssetID: output, AudioContractVersion: audio.AudioContractVersion, AudioPlanVersion: plan.Version, AudioPlanSHA256: plan.PlanSHA256, FinalAudioSHA256: result.Metadata.FinalAudioSHA256, Codec: result.Metadata.AudioCodec, Profile: result.Metadata.AudioProfile, SampleRate: int(result.Metadata.SampleRate), Channels: int(result.Metadata.Channels), ChannelLayout: plan.Output.ChannelLayout, Bitrate: result.Metadata.Bitrate, DurationMS: int64(result.Metadata.DurationSec*1000 + 0.5), StartPTS: result.Metadata.StartPTS, SizeBytes: stat.Size(), FinalMix: true, CopyEligible: true}
	if err := audio.ValidateFinalAudio(asset, plan); err != nil {
		return audio.FinalAudioAsset{}, metrics, fmt.Errorf("rendered audio certification failed: %w", err)
	}
	return asset, metrics, nil
}

// audioPlanExecutionTimeout matches the Rust renderer's finite long-form
// budget. The generic executor timeout is suitable for short media operations
// but would cancel a valid 40+ minute audio master before Rust can finish.
func audioPlanExecutionTimeout(plan audio.CompiledAudioPlan) time.Duration {
	durationUS := plan.DurationUS
	if plan.MasterDurationUS > durationUS {
		durationUS = plan.MasterDurationUS
	}
	durationSecs := float64(durationUS) / 1_000_000
	const fixedMarginSecs = 10 * 60.0
	const maximumTimeoutSecs = 6 * 60 * 60.0
	budgetSecs := math.Ceil(durationSecs*3 + fixedMarginSecs)
	if budgetSecs < fixedMarginSecs {
		budgetSecs = fixedMarginSecs
	}
	if budgetSecs > maximumTimeoutSecs {
		budgetSecs = maximumTimeoutSecs
	}
	return time.Duration(budgetSecs) * time.Second
}

// SetObservedExecutor attaches the single measurement point decorator to
// this processor's client (every operation it runs is then measured once).
// Nil-safe; nil disables per-operation measurement.
func (p *VideoProcessor) SetObservedExecutor(observed *ObservedExecutor) {
	if p != nil {
		p.client.SetObservedExecutor(observed)
	}
}

var _ mediaexec.AudioProcessor = (*VideoProcessor)(nil)

func (p *VideoProcessor) run(ctx context.Context, req request) error {
	_, err := p.client.call(ctx, req)
	return err
}

// AdminMediaProcessor adapts the Rust capabilities to the operator media
// ports. Drive traversal and publication remain in Go.
