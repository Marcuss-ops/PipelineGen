package gencore

import (
	"strings"
	"testing"
)

// Ticket 06: an over-max draft is a compression request. The old suffix said
// "short by 0 words" and left the model to infer the ceiling; the targeted
// suffix must say the draft is over the maximum and ask for a compressed range.
func TestSegmentRepairSuffixCompressesOverExplicitMaximum(t *testing.T) {
	suffix := segmentRepairSuffix(
		segmentBudget{Target: 18, Min: 15, RequestedMin: 15, Max: 24},
		textOfNWords(36), 36, 0,
	)
	lower := strings.ToLower(suffix)
	for _, want := range []string{"over the maximum of 24", "compress", "15–24", "existing draft"} {
		if !strings.Contains(lower, strings.ToLower(want)) {
			t.Fatalf("compression suffix %q lacks %q", suffix, want)
		}
	}
	if strings.Contains(lower, "short by") {
		t.Fatalf("compression suffix still claims a shortfall: %q", suffix)
	}
}

// The expansion wording must be unchanged for an under-minimum draft.
func TestSegmentRepairSuffixStillExpandsBelowMinimum(t *testing.T) {
	suffix := segmentRepairSuffix(
		segmentBudget{Target: 70, Min: 55, RequestedMin: 55, Max: 85},
		textOfNWords(46), 46, 9,
	)
	lower := strings.ToLower(suffix)
	for _, want := range []string{"short by 9 words", "expand", "do not exceed 85 words"} {
		if !strings.Contains(lower, strings.ToLower(want)) {
			t.Fatalf("expansion suffix %q lacks %q", suffix, want)
		}
	}
}
