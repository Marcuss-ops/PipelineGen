package media

import (
	"encoding/json"
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media/mediaconstants"
)

// AssemblyMediaContract is the SSOT for the technical stream identity.
// It describes the exact codec, resolution, fps, timebase, pixel format,
// SAR, color metadata, GOP, and audio layout of the encoded video stream.
// Every clip in the concat demuxer + -c copy assembler MUST satisfy this
// contract exactly.
//
// This contract is PURELY about stream-level facts — it answers "what
// codec/pixels/audio/timebase are on disk?". It deliberately excludes
// editorial/visual choices (watermark, subtitles, overlay, zoom, scale).
// Those live in the separate CompositionContract.
//
// The AssemblyReady flag distinguishes final clips (assembly_ready=true)
// from intermediate artifacts (ProRes, alpha, proxies — assembly_ready=false).
// Only assembly-ready clips may enter the assembler.
//
// Frozen values for VELOX_ASSEMBLY_READY_V1 (legacy, 2026-08-23, unico SSOT):
//
//	container mp4, h264 high 4.0 yuv420p, 1920x1080, 24/1, 1/1 SAR,
//	timebase video 1/90000 audio 1/48000, tv/bt709 progressive,
//	GOP 48 b_frames 0 closed_gop, 1 video +1 audio (video,audio) start_pts 0,
//	AAC-LC 48000 2ch stereo 128k.
//
// Audio profile SSOT: audio.DefaultAudioProfile() in internal/capabilities/audio
// (aac, LC, 48000 Hz, 2 channels, stereo, 128k). This contract MUST stay
// in sync with that profile; the stock copy renderer gates on the same values.
// V2 carries 128k as well: the final audio mix is the only AAC encode in the
// delivery path, and 128k removes a third of its work without touching the
// video (measured on the 20-minute Obama job, 2026-11-17).
const (
	// Canonical delivery geometry. Every producer that renders, clamps, or
	// certifies a delivery frame derives these facts from here instead of
	// restating the literals in its own package.
	CanonicalWidth  = 1920
	CanonicalHeight = 1080
	// The frame grid comes from the media-constants contract, because
	// BrainRust caps its inserts with the same numbers: a 25 fps audio
	// master against a 24 fps video grid is a lip-sync break.
	CanonicalFPSNum = mediaconstants.CanonicalFPSNum
	CanonicalFPSDen = mediaconstants.CanonicalFPSDen

	// V1 remains frozen for compatibility with existing assets.
	AssemblyMediaContractID      = "VELOX_ASSEMBLY_READY_V1"
	AssemblyMediaContractVersion = 1

	// V2 is the canonical contract for newly produced assembly-ready clips.
	AssemblyMediaContractV2ID      = "VELOX_ASSEMBLY_READY_V2"
	AssemblyMediaContractV2Version = 2

	// Legacy aliases kept for source compatibility during migration.
	AssemblyReadyVideoContractID = AssemblyMediaContractID
	AssemblyReadyVideoVersion    = AssemblyMediaContractVersion

	// OverlayVideoOnlyProfileID is the current RenderingGen output profile for the
	// final job's opaque overlay compositions (packed manifest timeline):
	// H.264 High 4.0, 1920x1080@24, yuv420p, closed GOP 48, first frame IDR,
	// start PTS 0, ZERO audio streams, canonical 1/90000 timebase and canonical
	// avcC. It is a RENDER certification profile, not an assembly contract: an
	// overlay is an input to the assembler, so ValidateExact keeps rejecting it
	// on purpose. The value is declared here so the plan that requests it and
	// the producer that certifies it name the same profile. V3 is the current
	// cache lane: RenderingGen canonicalizes the final encode before publishing
	// it, so the final-job handoff can mark the artifact copy_ready=true. V2 (the
	// previous lane) keeps copy_ready=false and is normalized by the fragment
	// producer; V1 remains historical.
	OverlayVideoOnlyProfileID = "VELOX_OVERLAY_VIDEO_ONLY_V3"
	OverlayVideoOnlyLegacyID  = "VELOX_OVERLAY_VIDEO_ONLY_V1"
	// OverlayVideoOnlyPreviousID is the previous V2 renderer-source lane. It is
	// retained for reading cached/legacy artifacts and for the producer's
	// normalization gate; new final-job plans use OverlayVideoOnlyProfileID.
	OverlayVideoOnlyPreviousID = "VELOX_OVERLAY_VIDEO_ONLY_V2"
	// OverlayVideoOnlyAssemblyProfileID is the assembly-compatible overlay lane.
	// V3 pins the canonical 1/90000 timebase and avcC; RenderingGen emits those
	// facts via its V3 canonicalization pass, and the final-job handoff marks
	// V3 artifacts copy_ready=true.
	OverlayVideoOnlyAssemblyProfileID = "VELOX_OVERLAY_VIDEO_ONLY_V3"

	// CanonicalVideoExtradataSHA256 is the SHA-256 of the exact
	// AVCDecoderConfigurationRecord (the MP4 `avcC` payload: SPS + PPS +
	// their VUI) that every packet-copy assembly input MUST carry. Profile,
	// level, geometry, fps and pixel format are NOT sufficient: three streams
	// can agree on all of them and still carry different SPS/PPS, and a
	// `concat -c copy` writes only the first segment's avcC. The decoder then
	// applies those parameter sets to slices encoded with different ones — the
	// green/rainbow flash defect. This hash is the single bitstream identity
	// the producer, the copy gate, the assembler and the final mux all compare.
	CanonicalVideoExtradataSHA256 = "7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a"

	// NVENCVideoExtradataSHA256 is the SECOND certified decoder
	// configuration: the avcC the fixed-GOP NVENC lane emits at 1920x1080@24.
	// It is measured, not declared: three identical renders on the render
	// worker produced this exact SHA-256, with High 4.0, 24/1 fps, closed GOP
	// 48, no B-frames and container timescale 1/12288 (the 1/90000 timebase is
	// restored by the packet-copy remux).
	//
	// It is NOT a replacement for CanonicalVideoExtradataSHA256 and it is not
	// a wildcard: the two hashes are the only bitstream identities the gates
	// accept, and every consumer that compares a SOURCE asks the shared
	// predicate (IsCertifiedVideoExtradata) instead of hard-coding one lane.
	// A different NVENC driver or encoder version can emit different SPS/PPS;
	// the hash must then be re-measured and re-certified, never guessed.
	NVENCVideoExtradataSHA256 = "fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d"

	// CanonicalVideoProfileRevision names the exact encoder lane behind
	// CanonicalVideoExtradataSHA256. Profile and level alone are not a version:
	// the same High 4.0 nominal profile can be produced with different reference
	// counts, cadence, colour VUI or track timescale. Producers embed this
	// revision in their work/cache identity, so changing the encoder contract
	// invalidates previously certified artifacts even when the avcC bytes happen
	// to stay equal. It is a revision of VELOX_ASSEMBLY_READY_V1 (High 4.0),
	// never of the High 4.1 V2 contract.
	CanonicalVideoProfileRevision = "velox-avc1-high40-ref1-bt709-v1"

	// NVENCVideoProfileRevision names the encoder lane behind
	// NVENCVideoExtradataSHA256. The revision travels with the identity in the
	// render certificate: an artifact claiming the NVENC avcC must also name
	// the lane that produced it, so an older x264 artifact can never be read as
	// the NVENC lane (or vice versa) just because one fact matches.
	NVENCVideoProfileRevision = "velox-avc1-high40-nvenc-fixedgop-v1"
)

// FrameRate is a rational framerate. Exact equality via cross-multiplication
// (no float, no epsilon). Use FPSFloat() only for logs/UI.
type FrameRate struct {
	Num int `json:"num"`
	Den int `json:"den"`
}

func (f FrameRate) FPSFloat() float64 {
	if f.Den == 0 {
		return 0
	}
	return float64(f.Num) / float64(f.Den)
}

func (f FrameRate) Equal(o FrameRate) bool {
	return f.Num*o.Den == o.Num*f.Den
}

func (f FrameRate) Valid() bool { return f.Num > 0 && f.Den > 0 && f.Num <= 120*f.Den }

// Rational is a generic num/den pair (SAR, timebase).
type Rational struct {
	Num int `json:"num"`
	Den int `json:"den"`
}

func (r Rational) Equal(o Rational) bool { return r.Num*o.Den == o.Num*r.Den }
func (r Rational) Valid() bool           { return r.Num > 0 && r.Den > 0 }

// AssemblyMediaContract is the full technical stream identity.
// It is PURELY about what codec/pixels/audio/timebase is on disk.
// Editorial/visual choices (watermark, subtitles, overlay, zoom, scale)
// live in the separate CompositionContract.
type AssemblyMediaContract struct {
	ID      string `json:"id"`
	Version int    `json:"version"`

	// AssemblyReady is true for final assembly-ready clips.
	// Intermediate artifacts (ProRes, alpha, proxies) set this to false
	// and must never enter the assembler.
	AssemblyReady bool `json:"assembly_ready"`

	Container string `json:"container"`

	VideoCodec   string `json:"video_codec"`
	VideoProfile string `json:"video_profile"`
	VideoLevel   string `json:"video_level"`
	// VideoExtradataSHA256 is the exact SPS/PPS (avcC) identity. It is not a
	// redundant profile field: two High 4.0 streams can carry different
	// parameter sets. Empty is a contract violation, never a wildcard.
	VideoExtradataSHA256 string `json:"video_extradata_sha256"`
	PixelFormat          string `json:"pixel_format"`

	Width  int       `json:"width"`
	Height int       `json:"height"`
	FPS    FrameRate `json:"fps"`

	VideoTimeBase Rational `json:"video_time_base"`
	AudioTimeBase Rational `json:"audio_time_base"`

	SAR            Rational `json:"sar"`
	ColorRange     string   `json:"color_range"`
	ColorSpace     string   `json:"color_space"`
	ColorTransfer  string   `json:"color_transfer"`
	ColorPrimaries string   `json:"color_primaries"`
	FieldOrder     string   `json:"field_order"`

	KeyframeInterval int  `json:"keyframe_interval"` // GOP
	BFrames          int  `json:"b_frames"`          // 0 = no B-frames
	ClosedGOP        bool `json:"closed_gop"`        // must be true for assembly-ready

	AudioCodec         string `json:"audio_codec"`
	AudioProfile       string `json:"audio_profile"`
	AudioSampleRate    int    `json:"audio_sample_rate"`
	AudioChannels      int    `json:"audio_channels"`
	AudioChannelLayout string `json:"audio_channel_layout"`
	AudioBitrate       string `json:"audio_bitrate"`

	VideoStreams int   `json:"video_streams"`
	AudioStreams int   `json:"audio_streams"`
	StartPTS     int64 `json:"start_pts"`
}

// VideoContract is a backward-compatible alias for AssemblyMediaContract.
// Deprecated: use AssemblyMediaContract directly.
type VideoContract = AssemblyMediaContract

// DefaultAssemblyMediaContract returns the frozen v1 contract.
// Deprecated: use DefaultAssemblyMediaContractV2 for newly produced clips.
func DefaultAssemblyMediaContract() AssemblyMediaContract {
	return AssemblyMediaContract{
		ID:                   AssemblyMediaContractID,
		Version:              AssemblyMediaContractVersion,
		AssemblyReady:        true,
		Container:            "mp4",
		VideoCodec:           "h264",
		VideoProfile:         "high",
		VideoLevel:           "4.0",
		VideoExtradataSHA256: CanonicalVideoExtradataSHA256,
		PixelFormat:          "yuv420p",
		Width:                CanonicalWidth,
		Height:               CanonicalHeight,
		FPS:                  FrameRate{Num: CanonicalFPSNum, Den: CanonicalFPSDen},
		VideoTimeBase:        Rational{Num: 1, Den: 90000},
		AudioTimeBase:        Rational{Num: 1, Den: 48000},
		SAR:                  Rational{Num: 1, Den: 1},
		ColorRange:           "tv",
		ColorSpace:           "bt709",
		ColorTransfer:        "bt709",
		ColorPrimaries:       "bt709",
		FieldOrder:           "progressive",
		KeyframeInterval:     48,
		BFrames:              0,
		ClosedGOP:            true,
		AudioCodec:           "aac",
		AudioProfile:         "LC",
		AudioSampleRate:      48000,
		AudioChannels:        2,
		AudioChannelLayout:   "stereo",
		AudioBitrate:         "128k",
		VideoStreams:         1,
		AudioStreams:         1,
		StartPTS:             0,
	}
}

// DefaultAssemblyMediaContractV2 returns the canonical contract for newly
// produced assembly-ready clips. V1 is intentionally left unchanged because
// its contract ID is already present on legacy assets.
func DefaultAssemblyMediaContractV2() AssemblyMediaContract {
	c := DefaultAssemblyMediaContract()
	c.ID = AssemblyMediaContractV2ID
	c.Version = AssemblyMediaContractV2Version
	// V2 does NOT raise the H.264 level. The level is coded inside the SPS, so
	// it is part of CanonicalVideoExtradataSHA256: declaring 4.1 here while the
	// one certified decoder configuration is High 4.0 made the contract
	// unsatisfiable (either the level or the extradata had to fail) and any
	// producer pinned to the canonical lane would have been rejected by its own
	// contract. A future 4.1 lane needs its own measured extradata constant
	// before it can declare this field.
	c.VideoLevel = CanonicalVideoCodecLevel
	// The delivery audio is 128k: see the audio profile SSOT note above.
	c.AudioBitrate = "128k"
	return c
}

// ValidateExact checks every dimension exactly (no float epsilon for FPS).
func (c AssemblyMediaContract) ValidateExact() error {
	if c.ID != AssemblyMediaContractID && c.ID != AssemblyMediaContractV2ID {
		return fmt.Errorf("contract id %q is not a supported assembly contract", c.ID)
	}
	if c.Version != AssemblyMediaContractVersion && c.Version != AssemblyMediaContractV2Version {
		return fmt.Errorf("contract version %d is unsupported", c.Version)
	}
	if c.Container != "mp4" || c.VideoCodec != "h264" || c.VideoProfile != "high" || c.PixelFormat != "yuv420p" {
		return fmt.Errorf("video codec/container mismatch: %s/%s/%s/%s", c.Container, c.VideoCodec, c.VideoProfile, c.PixelFormat)
	}
	if c.Width != CanonicalWidth || c.Height != CanonicalHeight {
		return fmt.Errorf("geometry %dx%d != %dx%d", c.Width, c.Height, CanonicalWidth, CanonicalHeight)
	}
	if !c.FPS.Equal(FrameRate{Num: CanonicalFPSNum, Den: CanonicalFPSDen}) {
		return fmt.Errorf("fps %d/%d != %d/%d", c.FPS.Num, c.FPS.Den, CanonicalFPSNum, CanonicalFPSDen)
	}
	if !c.VideoTimeBase.Equal(Rational{Num: 1, Den: 90000}) {
		return fmt.Errorf("video timebase %d/%d != 1/90000", c.VideoTimeBase.Num, c.VideoTimeBase.Den)
	}
	if !c.AudioTimeBase.Equal(Rational{Num: 1, Den: 48000}) {
		return fmt.Errorf("audio timebase %d/%d != 1/48000", c.AudioTimeBase.Num, c.AudioTimeBase.Den)
	}
	if !c.SAR.Equal(Rational{Num: 1, Den: 1}) {
		return fmt.Errorf("SAR %d/%d != 1/1", c.SAR.Num, c.SAR.Den)
	}
	if c.ColorRange != "tv" || c.ColorSpace != "bt709" || c.ColorTransfer != "bt709" || c.ColorPrimaries != "bt709" {
		return fmt.Errorf("color %s/%s/%s/%s != tv/bt709", c.ColorRange, c.ColorSpace, c.ColorTransfer, c.ColorPrimaries)
	}
	if c.FieldOrder != "progressive" {
		return fmt.Errorf("field_order %q != progressive", c.FieldOrder)
	}
	if c.KeyframeInterval != 48 {
		return fmt.Errorf("GOP %d != 48", c.KeyframeInterval)
	}
	// Both contracts share the certified video identity, level included: the
	// level lives in the SPS that CanonicalVideoExtradataSHA256 pins, so a
	// contract cannot declare a level the certified bytes do not carry.
	expectedLevel, expectedBitrate := CanonicalVideoCodecLevel, "128k"
	if c.VideoLevel != expectedLevel {
		return fmt.Errorf("level %q != %s", c.VideoLevel, expectedLevel)
	}
	// Two certified decoder configurations exist: the canonical libx264 lane and
	// the measured fixed-GOP NVENC lane. Accepting the second one here does not
	// relax the gate to "any avcC": both hashes carry High 4.0 / 1920x1080@24 /
	// closed GOP 48 and differ only in the encoder that produced them.
	if _, certified := CertifiedVideoIdentityFor(c.VideoExtradataSHA256); !certified {
		return fmt.Errorf("video extradata %q is not a certified decoder configuration (%s)",
			c.VideoExtradataSHA256, CertifiedVideoExtradataShortList())
	}
	if c.AudioCodec != "aac" || c.AudioProfile != "LC" || c.AudioSampleRate != 48000 || c.AudioChannels != 2 || c.AudioChannelLayout != "stereo" || c.AudioBitrate != expectedBitrate {
		return fmt.Errorf("audio %s/%s/%d/%d/%s/%s mismatch", c.AudioCodec, c.AudioProfile, c.AudioSampleRate, c.AudioChannels, c.AudioChannelLayout, c.AudioBitrate)
	}
	if c.VideoStreams != 1 || c.AudioStreams != 1 {
		return fmt.Errorf("stream count video %d audio %d != 1/1", c.VideoStreams, c.AudioStreams)
	}
	if c.StartPTS != 0 {
		return fmt.Errorf("start_pts %d != 0", c.StartPTS)
	}
	if c.BFrames != 0 {
		return fmt.Errorf("b_frames %d != 0", c.BFrames)
	}
	if !c.ClosedGOP {
		return fmt.Errorf("closed_gop must be true")
	}
	if !c.AssemblyReady {
		return fmt.Errorf("assembly_ready must be true for ValidateExact")
	}
	return nil
}

// StreamSignature is the exact ffprobe-derived signature for copy-gate.
type StreamSignature struct {
	VideoCodec           string    `json:"video_codec"`
	VideoProfile         string    `json:"video_profile"`
	VideoLevel           string    `json:"video_level"`
	VideoExtradataSHA256 string    `json:"video_extradata_sha256"`
	PixelFormat          string    `json:"pixel_format"`
	Width                int       `json:"width"`
	Height               int       `json:"height"`
	SAR                  Rational  `json:"sar"`
	FPS                  FrameRate `json:"fps"`
	VideoTimeBase        Rational  `json:"video_time_base"`
	AudioTimeBase        Rational  `json:"audio_time_base"`
	ColorRange           string    `json:"color_range"`
	ColorSpace           string    `json:"color_space"`
	ColorTransfer        string    `json:"color_transfer"`
	ColorPrimaries       string    `json:"color_primaries"`
	FieldOrder           string    `json:"field_order"`
	AudioCodec           string    `json:"audio_codec"`
	AudioProfile         string    `json:"audio_profile"`
	AudioSampleRate      int       `json:"audio_sample_rate"`
	AudioChannels        int       `json:"audio_channels"`
	AudioChannelLayout   string    `json:"channel_layout"`
	VideoStreams         int       `json:"video_streams"`
	AudioStreams         int       `json:"audio_streams"`
	StreamOrder          string    `json:"stream_order"` // e.g. "v:0,a:1"
}

// Fingerprint returns sha256 of canonical JSON.
func (s StreamSignature) Fingerprint() string {
	b, _ := json.Marshal(s)
	return digest.SHA256Bytes(b)
}

// ── CompositionContract ───────────────────────────────────────────────
//
// CompositionContract describes what is VISUALLY in the video — the editorial
// choices applied during rendering. It is intentionally separate from
// AssemblyMediaContract, which describes only the technical stream identity.
//
// You can have the same technical stream (h264, 1920x1080, 24fps) with
// different composition facts (watermark yes/no, subtitles yes/no). The
// assembler gates on both: contract_id + stream_signature for technical
// compatibility, plus CompositionContract for editorial completeness.

type CompositionContract struct {
	WatermarkApplied bool   `json:"watermark_already_applied"`
	SubtitlesBurned  bool   `json:"subtitles_already_burned"`
	OverlayApplied   bool   `json:"overlay_already_applied"`
	SlowZoom         bool   `json:"slow_zoom"`
	ScaleMode        string `json:"scale_mode"` // "cover" | "contain" | "fill" | "none"
}

// DefaultCompositionContract returns the canonical composition contract
// for an assembly-ready clip: watermark applied, subtitles burned, no overlay.

// Validate checks the composition fields are populated with valid values.
