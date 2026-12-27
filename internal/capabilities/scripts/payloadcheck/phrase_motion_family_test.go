package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestPhraseMotionFamilyErrorsRejectsDriftedFamily(t *testing.T) {
	item := &scriptpkg.GenerationItemV2{ID: "ep01", PhraseMotionFamily: "not_a_certified_family"}
	errs := phraseMotionFamilyErrors(item, "ep01")
	if len(errs) != 1 || !strings.Contains(errs[0], "PHRASE_MOTION_FAMILY_EMPTY") {
		t.Fatalf("errors = %v", errs)
	}
	item.PhraseMotionFamily = "documentary_highlighting_v1"
	if errs := phraseMotionFamilyErrors(item, "ep01"); len(errs) != 0 {
		t.Fatalf("certified family rejected: %v", errs)
	}
	item.PhraseMotionFamily = ""
	if errs := phraseMotionFamilyErrors(item, "ep01"); len(errs) != 0 {
		t.Fatalf("unset family rejected: %v", errs)
	}
}
