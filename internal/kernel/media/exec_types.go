// Package media — exec_types.go defines capability-neutral media execution
// contracts (encoder policy, video profile, media info). These types are
// pure data contracts; no FFmpeg, process, or transport dependencies.
package media

import (
	"fmt"
	"time"
)

// VideoProfile describes the fully resolved video artifact independently of
// configuration, transport, or encoder implementation.
// SSOT: kernel/media.VideoContract (AssemblyReadyVideoContractID). This struct is the
// media-execution-level working copy; frozen values live in kernel/media.DefaultAssemblyReadyVideoContract().
type VideoProfile struct {
	Width            int
	Height           int
	FPSNum           int `json:"fps_num"`
	FPSDen           int `json:"fps_den"`
	KeyframeInterval int
	AudioCodec       string
	AudioBitrate     string
	SampleRate       int
	Channels         int
}

// FrameRate returns rational FPS. An unset profile resolves to the canonical
// assembly contract's FPS, so the 24/1 literal has exactly one owner
// (assembly_contract.go) instead of being restated here.
func (p VideoProfile) FrameRate() (num, den int) {
	if p.FPSNum > 0 && p.FPSDen > 0 {
		return p.FPSNum, p.FPSDen
	}
	canonical := DefaultAssemblyMediaContractV2()
	return canonical.FPS.Num, canonical.FPS.Den
}

func (p VideoProfile) FPSFloat() float64 {
	n, d := p.FrameRate()
	return float64(n) / float64(d)
}

// ToVideoContract uplifts this media-execution profile to the canonical SSOT.
func (p VideoProfile) ToVideoContract() VideoContract {
	p = p.WithDefaults()
	c := DefaultAssemblyMediaContractV2()
	c.Width = p.Width
	c.Height = p.Height
	c.FPS = FrameRate{Num: p.FPSNum, Den: p.FPSDen}
	c.KeyframeInterval = p.KeyframeInterval
	return c
}

// WithDefaults makes a partially populated profile safe for direct consumers.
// Defaults are projected from the canonical V2 assembly contract so the
// frozen values stay owned by kernel/media (single source of truth).
func (p VideoProfile) WithDefaults() VideoProfile {
	c := DefaultAssemblyMediaContractV2()
	if p.Width <= 0 {
		p.Width = c.Width
	}
	if p.Height <= 0 {
		p.Height = c.Height
	}
	if p.FPSNum <= 0 || p.FPSDen <= 0 {
		p.FPSNum = c.FPS.Num
		p.FPSDen = c.FPS.Den
	}
	if p.KeyframeInterval <= 0 {
		p.KeyframeInterval = c.KeyframeInterval
	}
	if p.AudioCodec == "" {
		p.AudioCodec = c.AudioCodec
	}
	if p.AudioBitrate == "" {
		p.AudioBitrate = c.AudioBitrate
	}
	if p.SampleRate <= 0 {
		p.SampleRate = c.AudioSampleRate
	}
	if p.Channels <= 0 {
		p.Channels = c.AudioChannels
	}
	return p
}

// EncoderPolicy describes how a VideoProfile is encoded.
type EncoderPolicy struct {
	Codec  string
	Preset string
	CRF    int
}

// ExecutionConfig is the resolved media configuration passed from the
// composition root to media capabilities. Platform configuration is mapped
// into this contract once; adapters do not read platform/config themselves.
type ExecutionConfig struct {
	Profile VideoProfile
	Policy  EncoderPolicy
	// MaxParallelCuts is the Go-owned capacity policy for the cut_batch
	// worker pool (concurrent FFmpeg processes per source). Zero means
	// "unspecified": the adapter omits max_parallel_cuts from the wire and
	// the Rust executor keeps its historical default (3). Positive values
	// must respect the Rust ceiling; Oversized values fail closed in the
	// executor instead of hammering a shared worker.
	MaxParallelCuts int
	// DecodeAccelerator is the Go-owned decode policy (auto|none|cuda|qsv|vaapi).
	// Empty omits the field and keeps the Rust executor's historical auto
	// behaviour; an unknown token fails closed there.
	DecodeAccelerator string
	// EncoderThreads is the opt-in encoder thread budget (`-threads`). Zero
	// omits the field so FFmpeg keeps choosing its own thread count.
	EncoderThreads int
}

type NormalizeOptions struct {
	Profile VideoProfile
	Policy  EncoderPolicy

	Duration              int
	DisableDuration       bool
	KeepAudio             bool
	Width, Height         int
	FPSNum, FPSDen        int
	Codec, Preset         string
	CRF, KeyframeInterval int
}

type CutAndNormalizeOptions struct {
	Profile VideoProfile
	Policy  EncoderPolicy

	Width, Height  int
	FPSNum, FPSDen int
	Codec, Preset  string
	CRF            int
	NoAudio        bool
	// Copyright is the opt-in anti-rematch treatment for copyrighted
	// sources. nil keeps the historical byte-identical render. A non-nil
	// value forces a re-encode: the executor refuses stream-copy with a
	// treatment, so the cut mode must already be Normalize.
	Copyright *CopyrightTransform
}

// CopyrightTransform mirrors mediaexec.v2's `copyright` object
// (contract/mediaexec.v2/request.schema.json) and the Rust executor's
// config::CopyrightTransform. The kernel owns the shape so the capability
// layer and the infra transport share one definition instead of each
// re-declaring the three fields.
type CopyrightTransform struct {
	ZoomPercent float64
	Mirror      bool
	OldTVAudio  bool
}

// Active reports whether any effect is enabled. A present-but-inert block
// (zoom 0, no mirror, no old-TV audio) is a no-op in the executor, so the
// callers can skip forcing a re-encode for it.
func (c *CopyrightTransform) Active() bool {
	return c != nil && (c.ZoomPercent > 0 || c.Mirror || c.OldTVAudio)
}

type MediaInfo struct {
	Duration                      time.Duration
	VideoExtradataSHA256          string
	Width, Height                 int
	FPS                           float64
	BitRate                       int64
	VideoCodec, AudioCodec        string
	SampleRate, Channels          int
	HasVideo, HasAudio            bool
	PixelFormat, FormatName       string
	VideoStreamCount, StreamCount int
	AudioStreamCount              int
	FPSNum, FPSDen                int
	AudioProfile                  string
}

// CopyrightProfileRevision identifies the exact copyright filter recipe
// implemented by the media executor (BrainRust config::COPYRIGHT_PROFILE_REVISION).
const CopyrightProfileRevision = "copyright.v1"

// TransformReceipt is the executor-confirmed proof that a copyright treatment
// was actually applied to the published output bytes. Emitted by the Rust
// mediaexec.v2 response only after the filter plan succeeds.
type TransformReceipt struct {
	ProfileRevision    string  `json:"profile_revision"`
	ZoomPercent        float64 `json:"zoom_percent"`
	Mirror             bool    `json:"mirror"`
	OldTVAudio         bool    `json:"old_tv_audio"`
	VideoFilterApplied bool    `json:"video_filter_applied"`
	AudioFilterApplied bool    `json:"audio_filter_applied"`
	AudioStatus        string  `json:"audio_status"`
	OutputSHA256       string  `json:"output_sha256"`
}

// ValidateFor checks that the receipt proves the requested policy on the
// exact output file. Fail-closed: a missing/changed operation or a digest
// mismatch is an error.
func (r *TransformReceipt) ValidateFor(policy *CopyrightTransform, outputSHA256 string, noAudio bool) error {
	if policy == nil || !policy.Active() {
		return nil
	}
	if r == nil {
		return fmt.Errorf("COPYRIGHT_RECEIPT_MISSING: requested treatment has no executor receipt")
	}
	if r.ProfileRevision != CopyrightProfileRevision {
		return fmt.Errorf("COPYRIGHT_RECEIPT_PROFILE: got %q want %q", r.ProfileRevision, CopyrightProfileRevision)
	}
	if r.ZoomPercent != policy.ZoomPercent || r.Mirror != policy.Mirror || r.OldTVAudio != policy.OldTVAudio {
		return fmt.Errorf("COPYRIGHT_RECEIPT_MISMATCH: receipt policy zoom=%v mirror=%v old_tv_audio=%v, requested zoom=%v mirror=%v old_tv_audio=%v",
			r.ZoomPercent, r.Mirror, r.OldTVAudio, policy.ZoomPercent, policy.Mirror, policy.OldTVAudio)
	}
	if !r.VideoFilterApplied {
		return fmt.Errorf("COPYRIGHT_RECEIPT_UNAPPLIED: video filter was not applied")
	}
	if policy.OldTVAudio {
		if noAudio {
			return fmt.Errorf("COPYRIGHT_RECEIPT_AUDIO: old_tv_audio requested but audio was discarded")
		}
		if r.AudioStatus != "applied" || !r.AudioFilterApplied {
			return fmt.Errorf("COPYRIGHT_RECEIPT_AUDIO: status=%q applied=%v, want applied", r.AudioStatus, r.AudioFilterApplied)
		}
	} else if r.AudioFilterApplied || r.AudioStatus != "not_requested" {
		return fmt.Errorf("COPYRIGHT_RECEIPT_AUDIO: unexpected audio treatment status=%q applied=%v", r.AudioStatus, r.AudioFilterApplied)
	}
	if !isCanonicalSHA256(r.OutputSHA256) {
		return fmt.Errorf("COPYRIGHT_RECEIPT_SHA: invalid output_sha256 %q", r.OutputSHA256)
	}
	if outputSHA256 != "" && r.OutputSHA256 != outputSHA256 {
		return fmt.Errorf("COPYRIGHT_RECEIPT_SHA: got %s want %s", r.OutputSHA256, outputSHA256)
	}
	return nil
}

func isCanonicalSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
