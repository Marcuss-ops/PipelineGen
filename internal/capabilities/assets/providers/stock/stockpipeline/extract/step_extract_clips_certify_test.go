package extract

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

type stubCertifier struct {
	facts assemblyready.VideoFacts
	err   error
	paths []string
}

func (s *stubCertifier) CertifyClip(_ context.Context, path string) (assemblyready.VideoFacts, error) {
	s.paths = append(s.paths, path)
	if s.err != nil {
		return assemblyready.VideoFacts{}, s.err
	}
	return s.facts, nil
}

type certifierRunner struct {
	certifier core.ClipCertifier
}

func (r certifierRunner) ClipCertifier() core.ClipCertifier { return r.certifier }

func readyClipFacts() assemblyready.VideoFacts {
	return assemblyready.VideoFacts{
		Codec: "h264", Profile: "high", Level: 40, HasBFrames: 0,
		Width: 1920, Height: 1080, PixelFormat: "yuv420p", FPSNum: 24, FPSDen: 1,
		SARNum: 1, SARDen: 1, TimeBaseNum: 1, TimeBaseDen: kernelmedia.CanonicalVideoTimescale,
		ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
		FieldOrder: "progressive", ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames: 48, GOPAligned: true, FirstFrameKeyframe: true, ClosedGOP: true,
		FirstPacketPTSKnown: true,
	}
}

func TestCertifyCutRunsTheWiredCertifier(t *testing.T) {
	certifier := &stubCertifier{facts: readyClipFacts()}
	certified, facts, err := certifyCut(context.Background(), certifierRunner{certifier: certifier}, "/tmp/clip.mp4")
	if err != nil {
		t.Fatalf("certifyCut returned %v", err)
	}
	if !certified {
		t.Fatal("a wired certifier must report the clip as certified")
	}
	if !facts.FirstPacketPTSKnown {
		t.Fatalf("facts = %+v, want the certifier facts", facts)
	}
	if len(certifier.paths) != 1 || certifier.paths[0] != "/tmp/clip.mp4" {
		t.Fatalf("certifier paths = %v", certifier.paths)
	}
}

func TestCertifyCutRejectsCertifierReturningDeficiencies(t *testing.T) {
	certifier := &stubCertifier{facts: assemblyready.VideoFacts{FirstPacketPTSKnown: true}}
	certified, facts, err := certifyCut(context.Background(), certifierRunner{certifier: certifier}, "/tmp/clip.mp4")
	if err == nil || certified {
		t.Fatalf("certifyCut returned (%v, %v), want fail-closed deficiency error", certified, err)
	}
	if len(facts.Deficiencies()) == 0 {
		t.Fatal("returned facts must retain the measured deficiencies for diagnosis")
	}
}

func TestCertifyCutIsOptionalForRunnersWithoutTheCapability(t *testing.T) {
	certified, _, err := certifyCut(context.Background(), struct{}{}, "/tmp/clip.mp4")
	if err != nil || certified {
		t.Fatalf("certifyCut without a capability = (%v, %v), want (false, nil)", certified, err)
	}
}

func TestCertifyCutPropagatesProbeFailure(t *testing.T) {
	certifier := &stubCertifier{err: errors.New("ffprobe exploded")}
	certified, _, err := certifyCut(context.Background(), certifierRunner{certifier: certifier}, "/tmp/clip.mp4")
	if err == nil {
		t.Fatal("a failed probe must abort the clip")
	}
	if certified {
		t.Fatal("a failed probe must not report the clip as certified")
	}
}

func TestBuildRichAssetCarriesCertifiedProbeFacts(t *testing.T) {
	facts := assemblyready.VideoFacts{
		Codec:               "h264",
		Width:               1920,
		Height:              1080,
		FirstPacketPTSKnown: true,
		StreamDuration:      5 * time.Second,
	}
	clip := buildRichStockAsset(core.ClipPlan{OutputLogicalID: "clip-1"}, 0, 0, "/tmp/stock_cut_1_0_0.mp4", "hash", true, facts)
	if got := clip.VideoProbe(); got != assemblyready.ProbeToolFFprobe {
		t.Fatalf("video_probe = %q, want %q", got, assemblyready.ProbeToolFFprobe)
	}
	if got := clip.GetMetadataString(assemblyready.MetaVideoFirstPacketPTSKnown); got != "true" {
		t.Fatalf("%s = %q, want true", assemblyready.MetaVideoFirstPacketPTSKnown, got)
	}
	if got := clip.GetMetadataString("video_stream_duration_ms"); got != "5000" {
		t.Fatalf("video_stream_duration_ms = %q, want 5000", got)
	}
}

// The measured facts must survive into ChunkState, but only the video_* audit:
// crossing the boundary with the whole metadata map would let a chunk overwrite
// the finalize taxonomy (ticket 2026-12-11-saucedat-stock/02).
func TestStockVideoFactsCarriesOnlyTheBitstreamAudit(t *testing.T) {
	facts := assemblyready.VideoFacts{
		Codec:               "h264",
		ExtradataSHA256:     "7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a",
		FirstPacketPTSKnown: true,
		StreamDuration:      5 * time.Second,
	}
	clip := buildRichStockAsset(core.ClipPlan{OutputLogicalID: "clip-1"}, 0, 0, "/tmp/stock_cut_1_0_0.mp4", "hash", true, facts)
	got := stockVideoFacts(clip)
	if got[assemblyready.MetaVideoFirstPacketPTSKnown] != "true" {
		t.Fatalf("video facts = %#v, want the measured PTS marker", got)
	}
	if got["video_extradata_sha256"] == "" {
		t.Fatalf("video facts = %#v, want the measured extradata", got)
	}
	for key := range got {
		if len(key) < len("video_") || key[:len("video_")] != "video_" {
			t.Fatalf("stockVideoFacts leaked non-video key %q", key)
		}
	}
	if stockVideoFacts(nil) != nil {
		t.Fatal("nil asset must yield nil facts")
	}
}

func TestBuildRichAssetWithoutCertificationKeepsLegacyMetadata(t *testing.T) {
	clip := buildRichStockAsset(core.ClipPlan{OutputLogicalID: "clip-1"}, 0, 0, "/tmp/stock_cut_1_0_0.mp4", "hash", false, assemblyready.VideoFacts{})
	if got := clip.VideoProbe(); got != "" {
		t.Fatalf("uncertified clip wrote video_probe = %q", got)
	}
}
