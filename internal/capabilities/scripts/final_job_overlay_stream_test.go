package scriptgeneration

import (
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestFinalJobOverlayStreamWireSeparatesCanonicalFromLegacy(t *testing.T) {
	canonical := finalJobOverlayStreamWire(nil, &RenderArtifact{ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID})
	if canonical == nil || !canonical.CopyReady ||
		canonical.ExtradataSHA256 != kernelmedia.CanonicalVideoExtradataSHA256 ||
		canonical.TimeBaseDen != 90000 {
		t.Fatalf("canonical V3 stream = %+v", canonical)
	}
	legacy := finalJobOverlayStreamWire(nil, &RenderArtifact{ProfileID: kernelmedia.OverlayVideoOnlyPreviousID})
	if legacy == nil || legacy.CopyReady {
		t.Fatalf("legacy V2 stream = %+v", legacy)
	}
	if kernelmedia.OverlayVideoOnlyProfileID != kernelmedia.OverlayVideoOnlyAssemblyProfileID {
		t.Fatal("the final-job default must be the canonical V3 profile")
	}
	if kernelmedia.OverlayVideoOnlyPreviousID == kernelmedia.OverlayVideoOnlyAssemblyProfileID {
		t.Fatal("the V2 previous lane must remain distinct from V3")
	}
	if legacy.ExtradataSHA256 != "" {
		t.Fatalf("legacy V2 must not claim canonical avcC: %+v", legacy)
	}
	if got := finalJobOverlayStreamWire(nil, &RenderArtifact{}); got != nil {
		t.Fatalf("unprofiled artifact must not emit a stream claim: %+v", got)
	}
}

// The second certified lane travels with its own encoder revision. A declared
// NVENC avcC + NVENC revision is a proven copy_ready claim; the same hash with
// the libx264 revision is a contradiction and must not be relayed.
func TestFinalJobOverlayStreamWireRelaysCertifiedNVENCLane(t *testing.T) {
	stream := &capmodel.OverlayManifestStream{
		ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID, ExtradataSHA256: kernelmedia.NVENCVideoExtradataSHA256,
		TimeBaseNum: 1, TimeBaseDen: 90000, EncoderRevision: kernelmedia.NVENCVideoProfileRevision,
	}
	got := finalJobOverlayStreamWire(&capmodel.OverlayManifest{Stream: stream}, &RenderArtifact{ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID})
	if got == nil || !got.CopyReady || got.ExtradataSHA256 != kernelmedia.NVENCVideoExtradataSHA256 ||
		got.EncoderRevision != kernelmedia.NVENCVideoProfileRevision || got.TimeBaseDen != 90000 {
		t.Fatalf("certified NVENC declared stream = %+v", got)
	}

	contradictory := *stream
	contradictory.EncoderRevision = kernelmedia.CanonicalVideoProfileRevision
	got = finalJobOverlayStreamWire(&capmodel.OverlayManifest{Stream: &contradictory}, &RenderArtifact{ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID})
	if got == nil || got.CopyReady || got.ExtradataSHA256 != "" {
		t.Fatalf("NVENC avcC with an x264 revision must not be copy_ready: %+v", got)
	}
}

func TestFinalJobOverlayStreamWireRefusesUnprovenCanonicalClaims(t *testing.T) {
	canonicalStream := &capmodel.OverlayManifestStream{
		ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID, ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		TimeBaseNum: 1, TimeBaseDen: 90000, EncoderRevision: kernelmedia.CanonicalVideoProfileRevision,
	}
	ok := finalJobOverlayStreamWire(&capmodel.OverlayManifest{Stream: canonicalStream}, &RenderArtifact{ProfileID: kernelmedia.OverlayVideoOnlyAssemblyProfileID})
	if ok == nil || !ok.CopyReady || ok.ExtradataSHA256 != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("canonical declared stream = %+v", ok)
	}

	badAVCC := *canonicalStream
	badAVCC.ExtradataSHA256 = strings.Repeat("a", 64)
	for name, tc := range map[string]struct {
		stream   *capmodel.OverlayManifestStream
		artifact string
	}{
		"wrong avcC":               {stream: &badAVCC, artifact: kernelmedia.OverlayVideoOnlyAssemblyProfileID},
		"wrong timebase":           {stream: &capmodel.OverlayManifestStream{ProfileID: canonicalStream.ProfileID, ExtradataSHA256: canonicalStream.ExtradataSHA256, TimeBaseNum: 1, TimeBaseDen: 12288, EncoderRevision: canonicalStream.EncoderRevision}, artifact: kernelmedia.OverlayVideoOnlyAssemblyProfileID},
		"stream/artifact mismatch": {stream: canonicalStream, artifact: kernelmedia.OverlayVideoOnlyPreviousID},
	} {
		got := finalJobOverlayStreamWire(&capmodel.OverlayManifest{Stream: tc.stream}, &RenderArtifact{ProfileID: tc.artifact})
		if got == nil || got.CopyReady {
			t.Fatalf("%s: got %+v, want copy_ready=false", name, got)
		}
		if got.ExtradataSHA256 != "" {
			t.Fatalf("%s: must not transport an unproven extradata: %+v", name, got)
		}
	}
}
