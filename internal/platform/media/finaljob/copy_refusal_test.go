package finaljob

import (
	"strings"
	"testing"

	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// Criterion 5 of audit-lean 05: a foreign decoder configuration must ask for
// normalization, never for a local re-encode. Runtime preparation is copy-only,
// and this refusal is the contract that keeps it that way.
func TestForeignDecoderConfigurationRequiresNormalizationNotEncode(t *testing.T) {
	request := segment.VideoSegmentRequest{SegmentID: "segment-0042"}
	err := finalJobLocalEncodeForbidden(request, "asset-1", "drive-1", strings.Repeat("c", 64), finalJobReasonSourceDecoder)
	if err == nil {
		t.Fatal("a non-copyable source must be refused")
	}
	for _, want := range []string{
		"LOCAL_ENCODE_FORBIDDEN",
		"segment-0042",
		"asset-1",
		"drive-1",
		finalJobReasonSourceDecoder,
		"normalize and certify the source off-runtime",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal %q is missing %q", err, want)
		}
	}
}

// The detailed refusal names the measured and required decoder configuration,
// the profile, provenance and window so an operator can regenerate the exact
// incompatible variant without re-running the whole episode.
func TestLocalEncodeRefusalNamesIdentityProfileProvenanceAndWindow(t *testing.T) {
	request := segment.VideoSegmentRequest{SegmentID: "segment-0004", SourceInUS: 2_000_000, FrameCount: 48}
	census := finalJobSourceCensus{extradataSHA256: "fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d"}
	err := finalJobLocalEncodeForbiddenDetailed(request, "asset-1", "drive-1", strings.Repeat("c", 64), finalJobReasonSourceDecoder, census, "", "VELOX_OVERLAY_VIDEO_ONLY_V3", "overlay")
	if err == nil {
		t.Fatal("expected refusal")
	}
	for _, want := range []string{
		"required_avcc=7201ce80",
		"measured_avcc=fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d",
		"profile=VELOX_OVERLAY_VIDEO_ONLY_V3",
		"provenance=overlay",
		"window=[2000000,2000048) frames=48",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal %q is missing %q", err, want)
		}
	}
}
