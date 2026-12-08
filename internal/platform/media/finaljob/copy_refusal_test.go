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
