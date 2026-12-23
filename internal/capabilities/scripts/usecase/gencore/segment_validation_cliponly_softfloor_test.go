package gencore

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestClipOnlySoftFloorIsNotRelitigated pins the 2026-12-23 failure: the
// generation ledger accepted a bounded word deficit, then the assembly-time
// clip-only gate rejected the same text 3 ms later. The tolerated set must be
// carried into the relaxed branch as well as the ordinary narration branch.
func TestClipOnlySoftFloorIsNotRelitigated(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		Model: "gemma4:e4b", Language: "it", TargetWords: 20,
		ClipEvidence: &scriptpkg.ClipEvidence{},
		Segments: []scriptpkg.ScriptSegment{{
			ID: "clip-intro", Topic: "clip", TargetWords: 20, MinWords: 10,
			ClipIDs: []string{"yt_test_0_10_v1"},
		}},
	}
	short := textOfNWords(8)
	settings := segmentValidationSettings{segmentTolerancePercent: 40, totalTolerancePercent: 40}

	withoutLedger := validateSegmentTextsWithSoftFloor(plan, []string{short}, settings, nil)
	if withoutLedger.Valid {
		t.Fatal("8 words against a 10-word declared minimum must fail without a tolerated entry")
	}
	if !strings.Contains(strings.Join(withoutLedger.Reasons, "\n"), "below effective minimum") {
		t.Fatalf("unexpected reasons without ledger: %v", withoutLedger.Reasons)
	}

	withLedger := validateSegmentTextsWithSoftFloor(plan, []string{short}, settings, map[int]struct{}{0: {}})
	if !withLedger.Valid {
		t.Fatalf("an accepted soft-floor deficit must survive clip-only revalidation: %v", withLedger.Reasons)
	}
	if len(withLedger.InvalidIndexes) != 0 {
		t.Fatalf("tolerated clip introduction must not be invalid: %v", withLedger.InvalidIndexes)
	}
}

// TestClipOnlySoftFloorStillEnforcesMaximum proves the tolerated set only
// suppresses the already-accepted minimum deficit, not the other gates.
func TestClipOnlySoftFloorStillEnforcesMaximum(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		Model: "gemma4:e4b", Language: "it", TargetWords: 20,
		ClipEvidence: &scriptpkg.ClipEvidence{},
		Segments: []scriptpkg.ScriptSegment{{
			ID: "clip-intro", Topic: "clip", TargetWords: 20, MinWords: 10, MaxWords: 12,
			ClipIDs: []string{"yt_test_0_10_v1"},
		}},
	}
	long := textOfNWords(20)
	got := validateSegmentTextsWithSoftFloor(plan, []string{long},
		segmentValidationSettings{segmentTolerancePercent: 40, totalTolerancePercent: 40},
		map[int]struct{}{0: {}})
	if got.Valid {
		t.Fatal("a tolerated minimum deficit must not disable the explicit maximum")
	}
	if !strings.Contains(strings.Join(got.Reasons, "\n"), "exceeds explicit maximum") {
		t.Fatalf("unexpected reasons: %v", got.Reasons)
	}
}

// Ticket JOBWASTE-13: a flat two-slot ledger kills a 15-scene run whose third
// small deficit is still inside the bounded tolerance. The cap scales with the
// run so editorial slack stays bounded but proportional.
func TestSoftFloorCapScalesWithRunLength(t *testing.T) {
	if got := softFloorCapForRun(2, 15); got <= 2 {
		t.Fatalf("softFloorCapForRun(2, 15) = %d, want > 2", got)
	}
	if got := softFloorCapForRun(0, 15); got != 0 {
		t.Fatalf("softFloorCapForRun(0, 15) = %d, want 0 (disabled)", got)
	}
	if got := softFloorCapForRun(2, 1); got != 2 {
		t.Fatalf("softFloorCapForRun(2, 1) = %d, want 2", got)
	}
}
