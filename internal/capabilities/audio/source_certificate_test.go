package audio

import (
	"testing"
)

func validAudioCert(asset string, rate int, samples int64) SourceAudioCertificate {
	return SourceAudioCertificate{
		Version: SourceAudioCertificateV1, AssetID: asset, SHA256: "sha-" + asset,
		HasAudio: true, StreamIndex: 1, Codec: "aac", SampleRate: rate, Channels: 2,
		TimebaseNum: 1, TimebaseDen: 48000, DecodedSampleCount: samples,
		ProbePolicy: "ffprobe-v1",
	}
}

func TestFixedWindowRejectsShortAudioThatVideoDurationHides(t *testing.T) {
	// Reported incident: a 15s window on 1.633s of available audio, and 12s
	// on 7.805s; the container/video duration is long enough but audio is not.
	cert15 := validAudioCert("clip-short", 48000, 1633*48)
	plan := AudioPlan{Revision: "rev-1", Windows: []FixedAudioWindow{{
		SceneID: "s1", ClipID: "clip-short", SourceInMS: 0, SourceOutMS: 15000, AudioMode: FixedAudioOriginalClip,
	}}}
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"clip-short": cert15}, true)
	if rep.Valid || len(rep.Violations) != 1 {
		t.Fatalf("report = %+v, want source_audio_too_short", rep)
	}
	v := rep.Violations[0]
	if v.Code != "source_audio_too_short" || v.ShortfallSamples != 15*48000-1633*48 || v.HTTPStatus != 422 || v.Retryable {
		t.Fatalf("violation = %+v", v)
	}
	if rep.Receipt != nil {
		t.Fatal("rejected plan must not produce a receipt")
	}
}

func TestFixedWindowNoAudioStreamAndSilencePolicy(t *testing.T) {
	cert := SourceAudioCertificate{
		Version: SourceAudioCertificateV1, AssetID: "mute", SHA256: "sha", HasAudio: false,
		StreamIndex: -1, ProbePolicy: "ffprobe-v1",
	}
	plan := AudioPlan{Revision: "r", Windows: []FixedAudioWindow{{
		SceneID: "s", ClipID: "mute", SourceInMS: 0, SourceOutMS: 5000, AudioMode: FixedAudioOriginalClip,
	}}}
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"mute": cert}, true)
	if rep.Valid || len(rep.Violations) != 1 || rep.Violations[0].Code != "no_audio_stream" {
		t.Fatalf("report = %+v, want no_audio_stream", rep)
	}
	// Explicit silence bed does not require any audio stream.
	plan.Windows[0].AudioMode = FixedAudioSilence
	rep = GateFixedAudioWindows(plan, nil, true)
	if !rep.Valid || rep.Receipt == nil || rep.Receipt.Windows[0].Samples != 5000*48 {
		t.Fatalf("silence report = %+v, want valid 240000 samples", rep)
	}
}

func TestCanonicalConversion44100To48000AndLastFractionSample(t *testing.T) {
	// 44100 source resampled to 48 kHz: 44100 samples = 48000 canonical.
	cert := validAudioCert("rate", 44100, 44100)
	if got := cert.CanonicalDecodedSamples(); got != 48000 {
		t.Fatalf("CanonicalDecodedSamples = %d, want 48000", got)
	}
	if AudioSampleAtMS(1000) != 48000 {
		t.Fatalf("AudioSampleAtMS(1000) = %d", AudioSampleAtMS(1000))
	}
	// Last fraction of a millisecond rounds deterministically (half up):
	// 0.5ms = 24 samples, 1ms = 48.
	if got := AudioSampleAtMS(1); got != 48 {
		t.Fatalf("1ms = %d samples, want 48", got)
	}
	// Window requiring the exact available end is accepted; one sample more is refused.
	plan := AudioPlan{Revision: "r", Windows: []FixedAudioWindow{{
		SceneID: "s", ClipID: "rate", SourceInMS: 0, SourceOutMS: 1000, AudioMode: FixedAudioOriginalClip,
	}}}
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"rate": cert}, true)
	if !rep.Valid || rep.Receipt.Windows[0].EndSample != 48000 {
		t.Fatalf("exact-end window rejected: %+v", rep)
	}
	plan.Windows[0].SourceOutMS = 1001
	rep = GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"rate": cert}, true)
	if rep.Valid || rep.Violations[0].ShortfallSamples != 48 {
		t.Fatalf("over-end window = %+v, want shortfall 48", rep)
	}
}

func TestAACPrimingAndNonZeroStartPTSShiftAvailability(t *testing.T) {
	cert := validAudioCert("pts", 48000, 48000) // 1s decoded
	cert.TimebaseNum, cert.TimebaseDen = 1, 90000
	cert.StartPTS = 45000 // 0.5s
	cert.PrimingSamples = 1024
	// 0.5s offset + 1s decoded => audio covers [24000,72000), ends at 1.5s.
	if got := cert.StartOffsetCanonicalSamples(); got != 24000 {
		t.Fatalf("StartOffsetCanonicalSamples = %d, want 24000", got)
	}
	if got := cert.AvailableEndCanonicalSamples(); got != 72000 {
		t.Fatalf("AvailableEndCanonicalSamples = %d, want 72000", got)
	}
	plan := AudioPlan{Revision: "r", Windows: []FixedAudioWindow{{
		SceneID: "s", ClipID: "pts", SourceInMS: 1000, SourceOutMS: 1500, AudioMode: FixedAudioOriginalClip,
	}}}
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"pts": cert}, true)
	if !rep.Valid {
		t.Fatalf("window ending at 1.5s should fit offset+decoded: %+v", rep.Violations)
	}
	plan.Windows[0].SourceOutMS = 1501
	rep = GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"pts": cert}, true)
	if rep.Valid || rep.Violations[0].Code != "source_audio_too_short" {
		t.Fatalf("window past 1.5s = %+v, want source_audio_too_short", rep)
	}
}

func TestAudioCertificateRejectsUnprovenNoAudioWithMetadata(t *testing.T) {
	cert := SourceAudioCertificate{Version: SourceAudioCertificateV1, AssetID: "x", SHA256: "s", HasAudio: false, SampleRate: 48000, ProbePolicy: "p"}
	if err := cert.Validate(); err == nil {
		t.Fatal("no-audio cert with sample_rate must be rejected")
	}
	cert = SourceAudioCertificate{Version: SourceAudioCertificateV1, AssetID: "x", SHA256: "s", ProbePolicy: "p", StreamIndex: -1}
	if err := cert.Validate(); err != nil {
		t.Fatalf("valid no-audio cert rejected: %v", err)
	}
}

func TestAudioReceiptRejectsStaleCertificateCache(t *testing.T) {
	cert := validAudioCert("clip", 48000, 48000*2)
	plan := AudioPlan{Revision: "r1", Windows: []FixedAudioWindow{{
		SceneID: "s", ClipID: "clip", SourceInMS: 0, SourceOutMS: 1000, AudioMode: FixedAudioOriginalClip,
	}}}
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"clip": cert}, true)
	if !rep.Valid {
		t.Fatalf("unexpected violations: %+v", rep.Violations)
	}
	if err := VerifyAudioReceipt(rep.Receipt, plan, map[string]SourceAudioCertificate{"clip": cert}); err != nil {
		t.Fatalf("fresh receipt rejected: %v", err)
	}
	stale := cert
	stale.DecodedSampleCount = 100
	if err := VerifyAudioReceipt(rep.Receipt, plan, map[string]SourceAudioCertificate{"clip": stale}); err == nil {
		t.Fatal("stale receipt accepted after certificate change")
	}
}

func TestParseFFProbeAudioCertificateNoAudioAndAudio(t *testing.T) {
	raw := []byte(`{"streams":[{"index":0,"codec_type":"video"},{"index":1,"codec_type":"audio","codec_name":"aac","sample_rate":"48000","channels":2,"start_pts":0,"time_base":"1/48000"}]}`)
	cert, err := ParseFFProbeAudioCertificate(raw, "asset-1", "sha", 96000, "ffprobe-v1")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !cert.HasAudio || cert.StreamIndex != 1 || cert.SampleRate != 48000 || cert.TimebaseNum != 1 || cert.TimebaseDen != 48000 {
		t.Fatalf("cert = %+v", cert)
	}
	noAudio, err := ParseFFProbeAudioCertificate([]byte(`{"streams":[{"index":0,"codec_type":"video"}]}`), "asset-2", "sha", 0, "ffprobe-v1")
	if err != nil {
		t.Fatalf("no-audio parse: %v", err)
	}
	if noAudio.HasAudio {
		t.Fatal("video-only probe must produce HasAudio=false")
	}
	// Missing decoded sample count for an audio stream is rejected by the gate
	// contract when the window needs audio samples (zero available).
	plan := AudioPlan{Revision: "r", Windows: []FixedAudioWindow{{SceneID: "s", ClipID: "asset-1", SourceInMS: 0, SourceOutMS: 500, AudioMode: FixedAudioOriginalClip}}}
	zero, _ := ParseFFProbeAudioCertificate(raw, "asset-1", "sha", 0, "ffprobe-v1")
	rep := GateFixedAudioWindows(plan, map[string]SourceAudioCertificate{"asset-1": zero}, true)
	if rep.Valid || rep.Violations[0].Code != "source_audio_too_short" {
		t.Fatalf("zero decoded samples must not satisfy a window: %+v", rep)
	}
}
