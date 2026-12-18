package finaljob

import (
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestFinalJobVerifyDeclaredSourceIdentitiesRejectsMismatchEarly(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	native := kernelmedia.NVENCVideoExtradataSHA256
	work := laneTestWork(canonical, laneTestSource(native))
	if err := finalJobVerifyDeclaredSourceIdentities(work, ""); err == nil {
		t.Fatal("a declared NVENC source in a canonical handoff must fail before preparation")
	} else {
		for _, want := range []string{"segment-0000", strings.Repeat("", 0), "declared_avcc=" + native, "required_avcc=" + canonical} {
			if want != "" && !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q does not name %q", err.Error(), want)
			}
		}
	}
	// Matching identity passes.
	if err := finalJobVerifyDeclaredSourceIdentities(laneTestWork(native, laneTestSource(native)), native); err != nil {
		t.Fatalf("matching declared identity rejected: %v", err)
	}
	// No declared certificate keeps the byte-census path.
	undeclared := laneTestSource(canonical)
	delete(undeclared, "extradata_sha256")
	if err := finalJobVerifyDeclaredSourceIdentities(laneTestWork(canonical, undeclared), ""); err != nil {
		t.Fatalf("undeclared source rejected: %v", err)
	}
	// A stock-backed canonical handoff (identity empty) accepts canonical bytes.
	if err := finalJobVerifyDeclaredSourceIdentities(laneTestWork(canonical, laneTestSource(canonical)), ""); err != nil {
		t.Fatalf("canonical source rejected by canonical handoff: %v", err)
	}
}
