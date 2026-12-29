// Package assemblyready owns the ONE definition of "this video file can be
// packet-copied by the remote assembler" and the two operations that read and
// produce it: an ffprobe facts probe and the canonical re-encode.
//
// Why it exists: until 2026-12-06 the only place that knew a stock library was
// not VELOX_ASSEMBLY_READY_V1 was the remote worker, which discovered it in
// PUBLISHING_DOCUMENTS after voice, overlays and the render had already been
// spent (docs/tickets/produzioni-20261206/20-libreria-stock-non-assembly-ready.md).
// The bitstream facts now land in the media registry at indexing time, so the
// stock preflight can refuse the pool before submit.
//
// The canonical values are NOT re-declared here: they come from
// internal/kernel/media/canonical_video.go, the same declaration the local
// assemblers and the final-job certifier use.
package assemblyready

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// Metadata keys written by the indexer and read by the stock preflight. They
// are bare (pre-namespaced) on purpose: the existing `video_extradata_sha256`
// row already used by the gate lives in that alphabet, and keeping one family
// keeps the producer and the consumer in the same vocabulary.
const (
	MetaVideoCodec           = "video_codec"
	MetaVideoProfile         = "video_profile"
	MetaVideoLevel           = "video_level"
	MetaVideoBFrames         = "video_has_b_frames"
	MetaVideoWidth           = "video_width"
	MetaVideoHeight          = "video_height"
	MetaVideoPixelFormat     = "video_pix_fmt"
	MetaVideoFPS             = "video_fps"
	MetaVideoFrameCount      = "video_frame_count"
	MetaVideoExtradataSHA256 = "video_extradata_sha256"
	// MetaLegacyExtradataSHA256 is the pre-audit spelling. It is READ for
	// backward compatibility; every writer uses MetaVideoExtradataSHA256.
	MetaLegacyExtradataSHA256 = "extradata_sha256"
	// Pixel-geometry and VUI facts. They are part of the avcC (the SPS carries
	// the sample aspect ratio and the colour tags), so a file can match on
	// codec/level/geometry and still describe different pixels. Storing them is
	// what lets the preflight NAME an anamorphic or mistagged source instead of
	// only reporting a decoder-configuration mismatch.
	MetaVideoSAR            = "video_sar"
	MetaVideoTimeBase       = "video_time_base"
	MetaVideoColorRange     = "video_color_range"
	MetaVideoColorSpace     = "video_color_space"
	MetaVideoColorTransfer  = "video_color_transfer"
	MetaVideoColorPrimaries = "video_color_primaries"
	MetaVideoFieldOrder     = "video_field_order"
	// GOP facts. The remote certifier refuses a window whose first packet is
	// not a keyframe or whose GOP boundaries are not keyframes at the
	// canonical 48-frame grid; measuring them at ingest is what makes the
	// local verdict identical to the worker's (ticket 20).
	MetaVideoGOPFrames          = "video_gop_frames"
	MetaVideoGOPAligned         = "video_gop_aligned"
	MetaVideoFirstFrameKeyframe = "video_first_frame_keyframe"
	MetaVideoClosedGOP          = "video_closed_gop"
	MetaVideoFirstPacketPTS     = "video_first_packet_pts_time"
	// MetaVideoFirstPacketPTSKnown is the explicit "the probe measured the
	// origin" marker. Before 2026-12-11 only the PTS value was written, so a
	// failed probe that emitted 0.000000 was indistinguishable from a measured
	// zero and FromMetadata called it certified. Presence of the value is not
	// evidence: the marker is.
	MetaVideoFirstPacketPTSKnown = "video_first_packet_pts_known"
	// MetaVideoProbe is the presence marker: its value names the tool that
	// measured the facts. A row without it was indexed before the bitstream
	// audit existed, so its facts are UNKNOWN — not canonical.
	MetaVideoProbe = "video_probe"
	// MetaVideoStreamDurationMS is the measured duration of the video stream
	// (v:0), bounded by its frame count. It is part of the certificate cache
	// round-trip: losing it would widen source windows back to the container.
	MetaVideoStreamDurationMS = "video_stream_duration_ms"
)

// ProbeToolFFprobe is the MetaVideoProbe value written by this package.
const ProbeToolFFprobe = "ffprobe"

// VideoFacts is the measured video-stream profile of one file. Zero values
// mean "not observed" and are reported as deficiencies, never assumed away.
type VideoFacts struct {
	// StreamDuration is the measured duration of v:0, bounded by its frame
	// count when ffprobe also reports nb_frames. Source windows use video
	// duration, never the longer container/audio duration.
	StreamDuration time.Duration
	// FrameCount is ffprobe's measured nb_read_frames (or nb_frames when the
	// demuxer reports that exact count). Zero means no certified count.
	FrameCount  int64
	Codec       string // ffprobe codec_name, lower-case ("h264")
	Profile     string // ffprobe profile, lower-case ("high")
	Level       int    // ffprobe level (40 == 4.0)
	HasBFrames  int    // ffprobe has_b_frames
	Width       int
	Height      int
	PixelFormat string
	FPSNum      int
	FPSDen      int
	// SAR is the sample (pixel) aspect ratio. 1:1 is the only shape the
	// delivery contract accepts: a non-square ratio makes the same 1920x1080
	// frame describe different pixels.
	SARNum int
	SARDen int
	// TimeBase is the video track time base. 0/0 means unmeasured.
	TimeBaseNum int
	TimeBaseDen int
	// Color* and FieldOrder are the VUI facts the contract pins to
	// tv/bt709/bt709/bt709 and progressive.
	ColorRange      string
	ColorSpace      string
	ColorTransfer   string
	ColorPrimaries  string
	FieldOrder      string
	ExtradataSHA256 string // ffprobe extradata_hash without the SHA256: prefix
	// GOPFrames is the observed distance between the first two keyframe
	// packets. 0 means a single-GOP file, not "unknown".
	GOPFrames int
	// GOPAligned is true when every canonical GOP boundary (0, 48, 96, …)
	// carries a keyframe and no packet off that grid does. A short file whose
	// only boundary is 0 is aligned too.
	GOPAligned bool
	// FirstFrameKeyframe is the packet-level keyframe flag of frame 0.
	FirstFrameKeyframe bool
	// ClosedGOP combines the no-B-frames rule with the aligned keyframe grid:
	// every inter frame then references only pictures inside its own GOP.
	ClosedGOP bool
	// FirstPacketPTSTime is the first selected video packet PTS in seconds.
	// The remote packet-copy certifier requires a verified zero timestamp origin.
	FirstPacketPTSTime  float64
	FirstPacketPTSKnown bool
}

// FPSLabel renders the measured frame rate as num/den.
func (f VideoFacts) FPSLabel() string {
	if f.FPSDen == 0 {
		return strconv.Itoa(f.FPSNum)
	}
	return strconv.Itoa(f.FPSNum) + "/" + strconv.Itoa(f.FPSDen)
}

// SARLabel renders the sample aspect ratio with ffprobe's colon spelling.
func (f VideoFacts) SARLabel() string {
	if f.SARDen == 0 {
		return ""
	}
	return strconv.Itoa(f.SARNum) + ":" + strconv.Itoa(f.SARDen)
}

// TimeBaseLabel renders the container time base as num/den.
func (f VideoFacts) TimeBaseLabel() string {
	if f.TimeBaseDen == 0 {
		return ""
	}
	return strconv.Itoa(f.TimeBaseNum) + "/" + strconv.Itoa(f.TimeBaseDen)
}

// LevelLabel renders the measured level the way the assembly contract writes
// it ("4.0"), so a rejection names the same string the worker compares.
func (f VideoFacts) LevelLabel() string {
	if f.Level <= 0 {
		return ""
	}
	return fmt.Sprintf("%d.%d", f.Level/10, f.Level%10)
}

// Deficiencies lists every reason the file is not VELOX_ASSEMBLY_READY_V1.
// Empty means assembly-ready. Each entry names what was observed and what the
// contract requires, because the operator sees these strings in the preflight
// 422 and in the indexer log.
func (f VideoFacts) Deficiencies() []string {
	var problems []string
	if want := kernelmedia.CanonicalVideoStreamCodec; !strings.EqualFold(strings.TrimSpace(f.Codec), want) {
		problems = append(problems, fmt.Sprintf("codec=%s (atteso %s)", orUnknown(f.Codec), want))
	}
	if want := kernelmedia.CanonicalVideoCodecProfile; !strings.EqualFold(strings.TrimSpace(f.Profile), want) {
		problems = append(problems, fmt.Sprintf("profile=%s (atteso %s)", orUnknown(f.Profile), want))
	}
	if want := kernelmedia.CanonicalVideoCodecLevel; f.LevelLabel() != want {
		problems = append(problems, fmt.Sprintf("level=%s (atteso %s)", orUnknown(f.LevelLabel()), want))
	}
	if f.HasBFrames < 0 {
		problems = append(problems, "b_frames non misurato (atteso 0); re-indicizza il file")
	} else if f.HasBFrames != 0 {
		problems = append(problems, fmt.Sprintf("b_frames=%d (atteso 0)", f.HasBFrames))
	}
	if f.Width != kernelmedia.CanonicalWidth || f.Height != kernelmedia.CanonicalHeight {
		problems = append(problems, fmt.Sprintf("%dx%d (atteso %dx%d)", f.Width, f.Height, kernelmedia.CanonicalWidth, kernelmedia.CanonicalHeight))
	}
	if want := kernelmedia.CanonicalVideoPixelFormat; !strings.EqualFold(strings.TrimSpace(f.PixelFormat), want) {
		problems = append(problems, fmt.Sprintf("pix_fmt=%s (atteso %s)", orUnknown(f.PixelFormat), want))
	}
	if f.FPSNum != kernelmedia.CanonicalFPSNum || f.FPSDen != kernelmedia.CanonicalFPSDen {
		problems = append(problems, fmt.Sprintf(
			"fps=%s (atteso %d/%d)", orUnknown(f.FPSLabel()), kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen))
	}
	// Two decoder configurations are certified for an assembly source: the
	// canonical libx264 lane and the measured fixed-GOP NVENC lane. A mixed plan
	// still fails later, in the handoff negotiation, because a packet-copy mux
	// cannot carry two avcC records; here the question is only whether this row
	// is one of the certified bitstreams, not whether it matches a global lane.
	switch got := strings.ToLower(strings.TrimSpace(f.ExtradataSHA256)); {
	case got == "":
		problems = append(problems, "extradata assente (atteso uno dei profili certificati "+kernelmedia.CertifiedVideoExtradataShortList()+")")
	case kernelmedia.IsCertifiedVideoExtradata(got):
	default:
		problems = append(problems, fmt.Sprintf(
			"extradata=%s (atteso %s)", shortSHA(got), kernelmedia.CertifiedVideoExtradataShortList()))
	}
	if f.SARNum <= 0 || f.SARDen <= 0 {
		problems = append(problems, "SAR non misurata (atteso 1:1); re-indicizza il file")
	} else if f.SARNum != 1 || f.SARDen != 1 {
		problems = append(problems, fmt.Sprintf("SAR %d:%d (atteso 1:1)", f.SARNum, f.SARDen))
	}
	if f.TimeBaseNum <= 0 || f.TimeBaseDen <= 0 {
		problems = append(problems, fmt.Sprintf(
			"timebase video non misurata (atteso 1/%d o 1/%d); re-indicizza il file",
			kernelmedia.CanonicalVideoTimescale, kernelmedia.CanonicalFPSNum*512))
	} else if !kernelmedia.AssemblyVideoTimeBaseAccepted(f.TimeBaseNum, f.TimeBaseDen) {
		problems = append(problems, fmt.Sprintf(
			"timebase video %d/%d (atteso 1/%d o 1/%d)",
			f.TimeBaseNum, f.TimeBaseDen, kernelmedia.CanonicalVideoTimescale, kernelmedia.CanonicalFPSNum*512))
	}
	if f.ColorRange == "" || f.ColorSpace == "" || f.ColorTransfer == "" || f.ColorPrimaries == "" {
		problems = append(problems, "colore non misurato (atteso tv/bt709/bt709/bt709); re-indicizza il file")
	} else if f.ColorRange != kernelmedia.CanonicalVideoColorRange ||
		f.ColorSpace != kernelmedia.CanonicalVideoColorSpace ||
		f.ColorTransfer != kernelmedia.CanonicalVideoColorTransfer ||
		f.ColorPrimaries != kernelmedia.CanonicalVideoColorPrimaries {
		problems = append(problems, fmt.Sprintf("colore %s/%s/%s/%s (atteso %s/%s/%s/%s)",
			f.ColorRange, f.ColorSpace, f.ColorTransfer, f.ColorPrimaries,
			kernelmedia.CanonicalVideoColorRange, kernelmedia.CanonicalVideoColorSpace,
			kernelmedia.CanonicalVideoColorTransfer, kernelmedia.CanonicalVideoColorPrimaries))
	}
	if f.FieldOrder == "" {
		problems = append(problems, "field_order non misurato (atteso progressive); re-indicizza il file")
	} else if f.FieldOrder != "progressive" {
		problems = append(problems, fmt.Sprintf("field_order=%s (atteso progressive)", f.FieldOrder))
	}
	if !f.FirstFrameKeyframe {
		problems = append(problems, "primo frame non keyframe")
	}
	if !f.GOPAligned {
		problems = append(problems, fmt.Sprintf(
			"GOP non allineato alla griglia %d frame (keyframe osservati: %d)",
			kernelmedia.CanonicalVideoGOP, f.GOPFrames))
	}
	if !f.ClosedGOP {
		problems = append(problems, "GOP aperto (servono keyframe IDR a ogni confine e zero B-frame)")
	}
	if !f.FirstPacketPTSKnown {
		problems = append(problems, "timestamp iniziale video non misurato (atteso 0); re-indicizza il file")
	} else if math.IsNaN(f.FirstPacketPTSTime) || math.IsInf(f.FirstPacketPTSTime, 0) {
		problems = append(problems, "timestamp iniziale video non valido (atteso 0); re-indicizza il file")
	} else if f.FirstPacketPTSTime != 0 {
		problems = append(problems, fmt.Sprintf("timestamp iniziale video %.6f s (atteso 0)", f.FirstPacketPTSTime))
	}
	return problems
}

// AssemblyReady reports whether the file satisfies the whole contract.
func (f VideoFacts) AssemblyReady() bool { return len(f.Deficiencies()) == 0 }

// DecideCopyOnly is the ONE pure decision behind P2-01 #139: a source may be
// packet-copied only when its bitstream facts were actually measured and every
// certified fact matches. A missing provenance marker is not a permissive
// default — it is a fail-closed refusal with an actionable reason. Callers must
// not keep a second local rule (preflight, reprocess, extraction) that can
// disagree about the same facts.
func DecideCopyOnly(facts VideoFacts, measured bool) (bool, []string) {
	if !measured {
		return false, []string{"bitstream facts non misurati: re-indicizzare il file prima di scegliere copy-only"}
	}
	problems := facts.Deficiencies()
	return len(problems) == 0, problems
}

// Metadata renders the facts as Asset.Metadata key/value pairs. Written in the
// same transaction as the row, so the preflight never sees a half-audited file.
func (f VideoFacts) Metadata() map[string]string {
	metadata := map[string]string{
		MetaVideoProbe:              ProbeToolFFprobe,
		MetaVideoCodec:              strings.ToLower(strings.TrimSpace(f.Codec)),
		MetaVideoProfile:            strings.ToLower(strings.TrimSpace(f.Profile)),
		MetaVideoLevel:              f.LevelLabel(),
		MetaVideoBFrames:            strconv.Itoa(f.HasBFrames),
		MetaVideoWidth:              strconv.Itoa(f.Width),
		MetaVideoHeight:             strconv.Itoa(f.Height),
		MetaVideoPixelFormat:        strings.ToLower(strings.TrimSpace(f.PixelFormat)),
		MetaVideoFPS:                f.FPSLabel(),
		MetaVideoFrameCount:         strconv.FormatInt(f.FrameCount, 10),
		MetaVideoSAR:                f.SARLabel(),
		MetaVideoTimeBase:           f.TimeBaseLabel(),
		MetaVideoColorRange:         strings.ToLower(strings.TrimSpace(f.ColorRange)),
		MetaVideoColorSpace:         strings.ToLower(strings.TrimSpace(f.ColorSpace)),
		MetaVideoColorTransfer:      strings.ToLower(strings.TrimSpace(f.ColorTransfer)),
		MetaVideoColorPrimaries:     strings.ToLower(strings.TrimSpace(f.ColorPrimaries)),
		MetaVideoFieldOrder:         strings.ToLower(strings.TrimSpace(f.FieldOrder)),
		MetaVideoExtradataSHA256:    strings.ToLower(strings.TrimSpace(f.ExtradataSHA256)),
		MetaVideoGOPFrames:          strconv.Itoa(f.GOPFrames),
		MetaVideoGOPAligned:         strconv.FormatBool(f.GOPAligned),
		MetaVideoFirstFrameKeyframe: strconv.FormatBool(f.FirstFrameKeyframe),
		MetaVideoClosedGOP:          strconv.FormatBool(f.ClosedGOP),
	}
	// Write the origin only when it was measured, and always write the marker
	// that says which answer this row carries (ticket belen-stefano/01).
	ptsKnown := f.FirstPacketPTSKnown && !math.IsNaN(f.FirstPacketPTSTime) && !math.IsInf(f.FirstPacketPTSTime, 0)
	metadata[MetaVideoFirstPacketPTSKnown] = strconv.FormatBool(ptsKnown)
	if ptsKnown {
		metadata[MetaVideoFirstPacketPTS] = strconv.FormatFloat(f.FirstPacketPTSTime, 'f', 6, 64)
	}
	if f.StreamDuration > 0 {
		metadata[MetaVideoStreamDurationMS] = strconv.FormatInt(f.StreamDuration.Milliseconds(), 10)
	}
	return metadata
}

// FromMetadata rebuilds the facts a row recorded at indexing time. ok=false
// means the row predates the bitstream audit: the facts are UNKNOWN, which is
// a different answer from "non-canonical" and must be reported as such.
func FromMetadata(get func(string) string) (VideoFacts, bool) {
	if get == nil {
		return VideoFacts{}, false
	}
	if strings.TrimSpace(get(MetaVideoProbe)) == "" {
		return VideoFacts{}, false
	}
	// The marker is authoritative. A legacy row that carries the PTS value but
	// not the marker has an UNKNOWN origin: it must be re-probed, not trusted
	// because the number happens to be zero.
	facts := VideoFacts{
		Codec:              get(MetaVideoCodec),
		Profile:            get(MetaVideoProfile),
		Level:              parseLevel(get(MetaVideoLevel)),
		Width:              atoiOrZero(get(MetaVideoWidth)),
		Height:             atoiOrZero(get(MetaVideoHeight)),
		PixelFormat:        get(MetaVideoPixelFormat),
		FPSNum:             fpsPart(get(MetaVideoFPS), 0),
		FPSDen:             fpsPart(get(MetaVideoFPS), 1),
		FrameCount:         int64OrZero(get(MetaVideoFrameCount)),
		SARNum:             ratioPart(get(MetaVideoSAR), 0),
		SARDen:             ratioPart(get(MetaVideoSAR), 1),
		TimeBaseNum:        ratioPart(get(MetaVideoTimeBase), 0),
		TimeBaseDen:        ratioPart(get(MetaVideoTimeBase), 1),
		ColorRange:         get(MetaVideoColorRange),
		ColorSpace:         get(MetaVideoColorSpace),
		ColorTransfer:      get(MetaVideoColorTransfer),
		ColorPrimaries:     get(MetaVideoColorPrimaries),
		FieldOrder:         get(MetaVideoFieldOrder),
		ExtradataSHA256:    get(MetaVideoExtradataSHA256),
		GOPFrames:          atoiOrZero(get(MetaVideoGOPFrames)),
		GOPAligned:         parseBool(get(MetaVideoGOPAligned)),
		FirstFrameKeyframe: parseBool(get(MetaVideoFirstFrameKeyframe)),
		ClosedGOP:          parseBool(get(MetaVideoClosedGOP)),
	}
	if durationMS := int64OrZero(get(MetaVideoStreamDurationMS)); durationMS > 0 {
		facts.StreamDuration = time.Duration(durationMS) * time.Millisecond
	}
	// A zero B-frame count is a valid certification, so a missing or malformed
	// field cannot silently become zero. -1 is the in-memory "not measured"
	// sentinel and is reported by Deficiencies(); struct literals in tests keep
	// using 0 for a measured zero.
	bframes, bframesOK := parseNonNegativeInt(get(MetaVideoBFrames))
	if !bframesOK {
		bframes = -1
	}
	facts.HasBFrames = bframes
	if parseBool(get(MetaVideoFirstPacketPTSKnown)) {
		if pts, ok := parseFiniteFloat(get(MetaVideoFirstPacketPTS)); ok {
			facts.FirstPacketPTSTime = pts
			facts.FirstPacketPTSKnown = true
		}
	}
	return facts, true
}

func parseFiniteFloat(raw string) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

func parseNonNegativeInt(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

// parseLevel turns "4.0" (or a bare "40") into the ffprobe integer form.
func parseLevel(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if value, err := strconv.Atoi(raw); err == nil {
		return value
	}
	whole, frac, found := strings.Cut(raw, ".")
	if !found {
		return 0
	}
	high, errHigh := strconv.Atoi(whole)
	low, errLow := strconv.Atoi(frac)
	if errHigh != nil || errLow != nil {
		return 0
	}
	return high*10 + low
}

func fpsPart(raw string, index int) int {
	parts := strings.Split(strings.TrimSpace(raw), "/")
	if index >= len(parts) {
		return 0
	}
	return atoiOrZero(parts[index])
}

// ratioPart reads one side of a stored rational. SAR is written with ffprobe's
// colon spelling and the time base with a slash; both are accepted so a row
// written by either producer still parses.
func ratioPart(raw string, index int) int {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), ":", "/")
	return fpsPart(raw, index)
}

func atoiOrZero(raw string) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return value
}

func int64OrZero(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parseBool(raw string) bool {
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return value
}

func orUnknown(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "sconosciuto"
	}
	return value
}

func shortSHA(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 12 {
		return value
	}
	return value[:12] + "…"
}
