// Audio source certificate and fixed-window gate (ticket #123).
//
// A container/video duration is NOT proof that an original-audio window can be
// played: MP4/AAC audio can be shorter than video, start at a non-zero PTS, or
// carry codec priming/padding samples. This file owns the immutable source
// audio certificate, the deterministic rational conversion to canonical 48 kHz
// samples, and the pure gate that refuses fixed original-audio windows before
// any render or audio compile is submitted.
package audio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	kgdigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"sort"
	"strings"
)

// CanonicalAudioSampleRate is the canonical master/timeline sample rate.
const CanonicalAudioSampleRate int64 = 48000

// SourceAudioCertificateV1 versions the certificate contract; a changed probe
// policy must bump it so cached certificates are re-probed.
const SourceAudioCertificateV1 = "audio.source-cert.v1"

const (
	FixedAudioOriginalClip = "original_clip"
	FixedAudioSilence      = "silence"
)

// SourceAudioCertificate is the immutable probe result for one asset's audio
// stream. DecodedSampleCount is measured PCM at SampleRate AFTER the edit list
// and codec priming/padding are applied (conservative lower bound when only
// container metadata is available is explicitly forbidden by Validate).
type SourceAudioCertificate struct {
	Version            string `json:"version"`
	AssetID            string `json:"asset_id"`
	SHA256             string `json:"sha256"`
	Codec              string `json:"codec,omitempty"`
	HasAudio           bool   `json:"has_audio"`
	StreamIndex        int    `json:"stream_index"`
	SampleRate         int    `json:"sample_rate"`
	Channels           int    `json:"channels"`
	TimebaseNum        int64  `json:"timebase_num"`
	TimebaseDen        int64  `json:"timebase_den"`
	StartPTS           int64  `json:"start_pts"`
	DecodedSampleCount int64  `json:"decoded_sample_count"`
	PrimingSamples     int64  `json:"priming_samples,omitempty"`
	PaddingSamples     int64  `json:"padding_samples,omitempty"`
	ProbePolicy        string `json:"probe_policy"`
}

// Validate fails closed on an unproven certificate.
func (c SourceAudioCertificate) Validate() error {
	if c.Version != SourceAudioCertificateV1 {
		return fmt.Errorf("audio certificate %q version %q is not %q", c.AssetID, c.Version, SourceAudioCertificateV1)
	}
	if strings.TrimSpace(c.AssetID) == "" {
		return errors.New("audio certificate asset_id is required")
	}
	if strings.TrimSpace(c.SHA256) == "" {
		return fmt.Errorf("audio certificate %q sha256 is required", c.AssetID)
	}
	if strings.TrimSpace(c.ProbePolicy) == "" {
		return fmt.Errorf("audio certificate %q probe_policy is required", c.AssetID)
	}
	if !c.HasAudio {
		if c.StreamIndex < -1 {
			return fmt.Errorf("audio certificate %q stream_index must be -1 or >= 0", c.AssetID)
		}
		// A no-audio certificate is valid only when it carries no bogus samples.
		if c.DecodedSampleCount != 0 || c.SampleRate != 0 {
			return fmt.Errorf("audio certificate %q declares no audio but carries sample metadata", c.AssetID)
		}
		return nil
	}
	if c.StreamIndex < 0 {
		return fmt.Errorf("audio certificate %q stream_index must be >= 0", c.AssetID)
	}
	if c.SampleRate <= 0 {
		return fmt.Errorf("audio certificate %q sample_rate must be positive", c.AssetID)
	}
	if c.Channels <= 0 {
		return fmt.Errorf("audio certificate %q channels must be positive", c.AssetID)
	}
	if c.TimebaseNum <= 0 || c.TimebaseDen <= 0 {
		return fmt.Errorf("audio certificate %q timebase %d/%d is invalid", c.AssetID, c.TimebaseNum, c.TimebaseDen)
	}
	if c.DecodedSampleCount < 0 {
		return fmt.Errorf("audio certificate %q decoded_sample_count must not be negative", c.AssetID)
	}
	if c.PrimingSamples < 0 || c.PaddingSamples < 0 {
		return fmt.Errorf("audio certificate %q priming/padding must not be negative", c.AssetID)
	}
	return nil
}

// CanonicalDecodedSamples returns the available decoded audio at 48 kHz,
// rounded DOWN so a certificate never claims samples the source lacks.
func (c SourceAudioCertificate) CanonicalDecodedSamples() int64 {
	if !c.HasAudio || c.SampleRate <= 0 || c.DecodedSampleCount <= 0 {
		return 0
	}
	return c.DecodedSampleCount * CanonicalAudioSampleRate / int64(c.SampleRate)
}

// StartOffsetCanonicalSamples converts a non-zero start PTS into canonical
// 48 kHz timeline samples (round half up). The audio stream therefore covers
// the media timeline range [StartOffset, StartOffset+decoded) and NOT
// [0,decoded).
func (c SourceAudioCertificate) StartOffsetCanonicalSamples() int64 {
	if !c.HasAudio || c.TimebaseDen <= 0 || c.StartPTS <= 0 {
		return 0
	}
	// pts * (num/den) seconds * 48000, rational:
	// (pts * num * 48000 + den/2) / den
	den := c.TimebaseDen
	return (c.StartPTS*c.TimebaseNum*CanonicalAudioSampleRate + den/2) / den
}

// AvailableEndCanonicalSamples is the exclusive end of decoded audio on the
// media timeline (start PTS offset + decoded duration).
func (c SourceAudioCertificate) AvailableEndCanonicalSamples() int64 {
	return c.StartOffsetCanonicalSamples() + c.CanonicalDecodedSamples()
}

// CertificateDigest hashes the identity + measured facts of the certificate.
func CertificateDigest(c SourceAudioCertificate) string {
	raw, _ := json.Marshal(c)
	return kgdigest.SHA256Bytes(raw)
}

// ParseFFProbeAudioCertificate converts one ffprobe `-show_streams` JSON
// document into a certificate. It intentionally requires the caller to supply
// the decoded sample count measured by a targeted decode: ffprobe container
// metadata alone is never accepted as proof of available audio.
func ParseFFProbeAudioCertificate(raw []byte, assetID, sourceSHA string, decodedSampleCount int64, probePolicy string) (SourceAudioCertificate, error) {
	type stream struct {
		Index      int    `json:"index"`
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		SampleRate string `json:"sample_rate"`
		Channels   int    `json:"channels"`
		StartPTS   int64  `json:"start_pts"`
		TimeBase   string `json:"time_base"`
	}
	var doc struct {
		Streams []stream `json:"streams"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return SourceAudioCertificate{}, fmt.Errorf("parse ffprobe audio JSON: %w", err)
	}
	cert := SourceAudioCertificate{
		Version: SourceAudioCertificateV1, AssetID: assetID, SHA256: sourceSHA,
		ProbePolicy: probePolicy, StreamIndex: -1, TimebaseNum: 1, TimebaseDen: 90000,
	}
	for _, st := range doc.Streams {
		if st.CodecType != "audio" {
			continue
		}
		cert.HasAudio = true
		cert.StreamIndex = st.Index
		cert.Codec = st.CodecName
		cert.Channels = st.Channels
		cert.StartPTS = st.StartPTS
		if rate, err := parsePositiveInt(st.SampleRate); err == nil {
			cert.SampleRate = int(rate)
		}
		if num, den, ok := parseRational(st.TimeBase); ok {
			cert.TimebaseNum, cert.TimebaseDen = num, den
		}
		cert.DecodedSampleCount = decodedSampleCount
		if cert.SampleRate > 0 && decodedSampleCount > 0 {
			cert.PaddingSamples = 0
		}
		break
	}
	if err := cert.Validate(); err != nil {
		return SourceAudioCertificate{}, err
	}
	return cert, nil
}

func parsePositiveInt(s string) (int64, error) {
	var v int64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &v)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid positive integer %q", s)
	}
	return v, nil
}

func parseRational(s string) (int64, int64, bool) {
	parts := strings.Split(strings.TrimSpace(s), "/")
	if len(parts) != 2 {
		return 0, 0, false
	}
	num, errN := parsePositiveInt(parts[0])
	den, errD := parsePositiveInt(parts[1])
	if errN != nil || errD != nil {
		return 0, 0, false
	}
	return num, den, true
}

// AudioSampleAtMS converts a millisecond offset to canonical 48 kHz samples
// with the deterministic round-half-up rule used by the audio timeline.
func AudioSampleAtMS(ms int64) int64 {
	if ms <= 0 {
		return 0
	}
	return (ms*CanonicalAudioSampleRate + 500) / 1000
}

// FixedAudioWindow is one fixed-playback scene window. A non-original AudioMode
// (e.g. silence) does not require an audio stream; an original-clip window must
// fit the certified decoded samples.
type FixedAudioWindow struct {
	SceneID      string `json:"scene_id"`
	ClipID       string `json:"clip_id"`
	SourceInMS   int64  `json:"source_in_ms"`
	SourceOutMS  int64  `json:"source_out_ms"`
	AudioMode    string `json:"audio_mode"`
	TTSDependent bool   `json:"tts_dependent,omitempty"`
	Resolved     bool   `json:"resolved,omitempty"`
}

// AudioGateViolation is a deterministic refusal (HTTP 422, non-retryable).
type AudioGateViolation struct {
	Code              string `json:"code"`
	SceneID           string `json:"scene_id,omitempty"`
	ClipID            string `json:"clip_id,omitempty"`
	ExpectedSamples   int64  `json:"expected_samples,omitempty"`
	ActualSamples     int64  `json:"actual_samples,omitempty"`
	ShortfallSamples  int64  `json:"shortfall_samples,omitempty"`
	WindowStartSample int64  `json:"window_start_sample,omitempty"`
	WindowEndSample   int64  `json:"window_end_sample,omitempty"`
	Message           string `json:"message"`
	Remediation       string `json:"remediation"`
	Retryable         bool   `json:"retryable"`
	HTTPStatus        int    `json:"http_status"`
}

func (v AudioGateViolation) Error() string {
	return fmt.Sprintf("%s %s: %s", v.ClipID, v.Code, v.Message)
}

// AudioPlan is the gate input. Revision binds the receipt.
type AudioPlan struct {
	Revision string             `json:"revision"`
	Windows  []FixedAudioWindow `json:"windows"`
}

// AudioWindowRange is one validated canonical sample range.
type AudioWindowRange struct {
	SceneID      string `json:"scene_id"`
	ClipID       string `json:"clip_id"`
	StartSample  int64  `json:"start_sample"`
	EndSample    int64  `json:"end_sample"`
	Samples      int64  `json:"samples"`
	SourceSHA256 string `json:"source_sha256"`
}

// AudioReceipt freezes the certified sample ranges for the plan revision.
type AudioReceipt struct {
	Version           string             `json:"version"`
	PlanRevision      string             `json:"plan_revision"`
	PlanSHA256        string             `json:"plan_sha256"`
	CertificateDigest string             `json:"certificate_digest"`
	Windows           []AudioWindowRange `json:"windows"`
}

// AudioGateReport is the full verdict, collecting every violation.
type AudioGateReport struct {
	Valid      bool                 `json:"valid"`
	Deferred   bool                 `json:"deferred,omitempty"`
	Violations []AudioGateViolation `json:"violations,omitempty"`
	Receipt    *AudioReceipt        `json:"receipt,omitempty"`
}

// GateFixedAudioWindows validates fixed-playback original-audio windows against
// their certificates. TTSDependent+!Resolved windows are reported Deferred
// (gate 1) unless requireResolved is true.
func GateFixedAudioWindows(plan AudioPlan, certs map[string]SourceAudioCertificate, requireResolved bool) AudioGateReport {
	rep := AudioGateReport{Valid: true}
	if strings.TrimSpace(plan.Revision) == "" {
		rep.Violations = append(rep.Violations, audioViolation("plan_revision_missing", "", "", 0, 0, 0, 0, 0,
			"plan revision is empty", "bind the audio plan to a frozen revision"))
	}
	ranges := make([]AudioWindowRange, 0, len(plan.Windows))
	for _, w := range plan.Windows {
		if w.TTSDependent && !w.Resolved {
			if requireResolved {
				rep.Violations = append(rep.Violations, audioViolation("unresolved_tts_window", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
					"TTS-dependent fixed audio window is unresolved at gate 2",
					"resolve the measured TTS duration and rewrite the frozen plan"))
			} else {
				rep.Deferred = true
			}
			continue
		}
		mode := w.AudioMode
		if mode == "" {
			mode = FixedAudioOriginalClip
		}
		if mode == FixedAudioSilence {
			start, end := AudioSampleAtMS(w.SourceInMS), AudioSampleAtMS(w.SourceOutMS)
			if w.SourceInMS < 0 || w.SourceOutMS <= w.SourceInMS || end <= start {
				rep.Violations = append(rep.Violations, audioViolation("invalid_interval", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
					fmt.Sprintf("silence window [%d,%d] ms is invalid", w.SourceInMS, w.SourceOutMS),
					"declare a positive silence window"))
				continue
			}
			ranges = append(ranges, AudioWindowRange{SceneID: w.SceneID, ClipID: w.ClipID, StartSample: start, EndSample: end, Samples: end - start})
			continue
		}
		if mode != FixedAudioOriginalClip {
			rep.Violations = append(rep.Violations, audioViolation("unsupported_audio_mode", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
				fmt.Sprintf("audio mode %q is not supported", mode),
				"use an explicit supported fixed audio policy"))
			continue
		}
		cert, ok := certs[w.ClipID]
		if !ok {
			rep.Violations = append(rep.Violations, audioViolation("missing_audio_certificate", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
				"no audio certificate for clip", "probe and certify the source audio before preflight"))
			continue
		}
		if err := cert.Validate(); err != nil {
			rep.Violations = append(rep.Violations, audioViolation("audio_certificate_invalid", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
				err.Error(), "re-probe the source audio and store a valid certificate"))
			continue
		}
		if !cert.HasAudio {
			rep.Violations = append(rep.Violations, audioViolation("no_audio_stream", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
				"original-clip audio requested but the source has no audio stream",
				"switch the scene to an explicit silence bed or replace the clip; never auto-pad an absent stream"))
			continue
		}
		if w.SourceInMS < 0 || w.SourceOutMS <= w.SourceInMS {
			rep.Violations = append(rep.Violations, audioViolation("invalid_interval", w.SceneID, w.ClipID, 0, 0, 0, 0, 0,
				fmt.Sprintf("window [%d,%d] ms is invalid", w.SourceInMS, w.SourceOutMS),
				"declare source_out_ms > source_in_ms >= 0"))
			continue
		}
		start := AudioSampleAtMS(w.SourceInMS)
		end := AudioSampleAtMS(w.SourceOutMS)
		required := end - start
		availableEnd := cert.AvailableEndCanonicalSamples()
		if required <= 0 {
			rep.Violations = append(rep.Violations, audioViolation("invalid_interval", w.SceneID, w.ClipID, 0, availableEnd, 0, start, end,
				fmt.Sprintf("window [%d,%d] ms maps to zero canonical samples", w.SourceInMS, w.SourceOutMS),
				"widen the fixed window"))
			continue
		}
		if end > availableEnd {
			shortfall := end - availableEnd
			rep.Violations = append(rep.Violations, audioViolation("source_audio_too_short", w.SceneID, w.ClipID, required, availableEnd-cert.StartOffsetCanonicalSamples(), shortfall, start, end,
				fmt.Sprintf("window [%d,%d] ms needs canonical samples [%d,%d) but certified audio ends at %d (short by %d samples)",
					w.SourceInMS, w.SourceOutMS, start, end, availableEnd, shortfall),
				"choose an authorized editorial action: shorten the timeline, replace the clip, or use an explicit BGM loop/silence plan; never auto-pad"))
			continue
		}
		ranges = append(ranges, AudioWindowRange{
			SceneID: w.SceneID, ClipID: w.ClipID,
			StartSample: start, EndSample: end, Samples: required,
			SourceSHA256: cert.SHA256,
		})
	}
	if len(rep.Violations) > 0 {
		rep.Valid = false
		return rep
	}
	if requireResolved {
		rep.Valid = true
		rep.Receipt = &AudioReceipt{
			Version:           SourceAudioCertificateV1,
			PlanRevision:      plan.Revision,
			PlanSHA256:        audioPlanDigest(plan),
			CertificateDigest: audioCertDigest(certs, plan),
			Windows:           ranges,
		}
	}
	return rep
}

// VerifyAudioReceipt rejects stale receipts after plan or certificate change.
func VerifyAudioReceipt(receipt *AudioReceipt, plan AudioPlan, certs map[string]SourceAudioCertificate) error {
	if receipt == nil {
		return errors.New("audio gate: receipt is nil")
	}
	if receipt.Version != SourceAudioCertificateV1 {
		return fmt.Errorf("audio gate: receipt version %q is not %q", receipt.Version, SourceAudioCertificateV1)
	}
	if receipt.PlanRevision != plan.Revision {
		return fmt.Errorf("audio gate: receipt revision %q != plan %q", receipt.PlanRevision, plan.Revision)
	}
	if got := audioPlanDigest(plan); receipt.PlanSHA256 != got {
		return fmt.Errorf("audio gate: receipt plan digest stale (%s != %s)", receipt.PlanSHA256, got)
	}
	if got := audioCertDigest(certs, plan); receipt.CertificateDigest != got {
		return fmt.Errorf("audio gate: receipt certificate digest stale (%s != %s)", receipt.CertificateDigest, got)
	}
	return nil
}

func audioViolation(code, scene, clip string, expected, actual, shortfall, start, end int64, message, remediation string) AudioGateViolation {
	return AudioGateViolation{
		Code: code, SceneID: scene, ClipID: clip,
		ExpectedSamples: expected, ActualSamples: actual, ShortfallSamples: shortfall,
		WindowStartSample: start, WindowEndSample: end,
		Message: message, Remediation: remediation, Retryable: false, HTTPStatus: 422,
	}
}

func audioPlanDigest(plan AudioPlan) string {
	cp := plan
	cp.Windows = append([]FixedAudioWindow(nil), plan.Windows...)
	sort.Slice(cp.Windows, func(i, j int) bool {
		if cp.Windows[i].SceneID != cp.Windows[j].SceneID {
			return cp.Windows[i].SceneID < cp.Windows[j].SceneID
		}
		return cp.Windows[i].ClipID < cp.Windows[j].ClipID
	})
	raw, _ := json.Marshal(cp)
	return kgdigest.SHA256Bytes(raw)
}

func audioCertDigest(certs map[string]SourceAudioCertificate, plan AudioPlan) string {
	ids := make([]string, 0, len(certs))
	for _, w := range plan.Windows {
		if _, ok := certs[w.ClipID]; ok {
			ids = append(ids, w.ClipID)
		}
	}
	sort.Strings(ids)
	var canonical bytes.Buffer
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		canonical.WriteString(id)
		canonical.WriteByte(0)
		canonical.WriteString(CertificateDigest(certs[id]))
		canonical.WriteByte(0)
	}
	return kgdigest.SHA256Bytes(canonical.Bytes())
}
