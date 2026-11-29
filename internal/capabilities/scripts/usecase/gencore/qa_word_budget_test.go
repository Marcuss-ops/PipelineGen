// Package scripts — qa_word_budget_test.go (PR-CS-1, FASE 5, DoD #6).
//
// Pins CheckWordBudget to the canonical SCRIPTBUDGET-SSOT contract: the pass
// window is the kernel tolerance (±40% by default), not the old independent
// ±25%. Each test is narrow + didactic so a regression surfaces with one
// failing sub-test + one-line diagnosis.
package gencore

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// textOfNWords builds a deterministic N-word string via
// "word word word ..." (no trailing whitespace, single spaces).
// CountWords of this string returns exactly N.
func textOfNWords(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("word ", n), " ")
}

// ── 1. target 100, actual 100 → PASS ────────────────────────────────

func TestBudget_Target100_Actual100_Pass(t *testing.T) {
	t.Parallel()
	got := CheckWordBudget(textOfNWords(100), 100)
	if !got.Pass {
		t.Fatalf("exact-target input MUST pass; got report: %+v", got)
	}
	if got.TargetWords != 100 {
		t.Errorf("TargetWords want 100, got %d", got.TargetWords)
	}
	if got.ActualWords != 100 {
		t.Errorf("ActualWords want 100, got %d", got.ActualWords)
	}
	if got.DeviationPercent != 0 {
		t.Errorf("DeviationPercent want 0, got %v", got.DeviationPercent)
	}
}

// ── 2. target 100, actual 59 → FAIL (under the 60% floor) ───────────

func TestBudget_Target100_Actual59_Fail(t *testing.T) {
	t.Parallel()
	got := CheckWordBudget(textOfNWords(59), 100)
	if got.Pass {
		t.Fatalf("59 words vs target=100 (min=60) MUST fail; got report: %+v", got)
	}
	if got.ActualWords != 59 {
		t.Errorf("ActualWords want 59, got %d", got.ActualWords)
	}
	// 59/100 -> -41%.
	if dev := got.DeviationPercent; dev != -41 {
		t.Errorf("DeviationPercent want -41, got %v", dev)
	}
}

// The old ±25% gate rejected 74; the canonical 40% tolerance must accept it.
func TestBudget_Target100_Actual74_Pass(t *testing.T) {
	t.Parallel()
	got := CheckWordBudget(textOfNWords(74), 100)
	if !got.Pass {
		t.Fatalf("74 words is inside the 40%% tolerance of target=100; got report: %+v", got)
	}
	if dev := got.DeviationPercent; dev != -26 {
		t.Errorf("DeviationPercent want -26, got %v", dev)
	}
}

// ── 3. target 100, actual 141 → FAIL (above the 140% ceiling) ───────

func TestBudget_Target100_Actual141_Fail(t *testing.T) {
	t.Parallel()
	got := CheckWordBudget(textOfNWords(141), 100)
	if got.Pass {
		t.Fatalf("141 words vs target=100 (max=140) MUST fail; got report: %+v", got)
	}
	if got.ActualWords != 141 {
		t.Errorf("ActualWords want 141, got %d", got.ActualWords)
	}
	// 141/100 -> +41%.
	if dev := got.DeviationPercent; dev != 41 {
		t.Errorf("DeviationPercent want 41, got %v", dev)
	}
}

// The old ±25% gate rejected 126; the canonical 40% tolerance must accept it.
func TestBudget_Target100_Actual126_Pass(t *testing.T) {
	t.Parallel()
	got := CheckWordBudget(textOfNWords(126), 100)
	if !got.Pass {
		t.Fatalf("126 words is inside the 40%% tolerance of target=100; got report: %+v", got)
	}
	if dev := got.DeviationPercent; dev != 26 {
		t.Errorf("DeviationPercent want 26, got %v", dev)
	}
}

// ── 4. target 0 → no gate ──────────────────────────────────────────

func TestBudget_Target0_NoGate(t *testing.T) {
	t.Parallel()
	cases := []int{0, 1, 50, 1000}
	for _, n := range cases {
		n := n
		t.Run("words_"+itoaForTest(n), func(t *testing.T) {
			t.Parallel()
			got := CheckWordBudget(textOfNWords(n), 0)
			if !got.Pass {
				t.Errorf("target=0 MUST always pass; got report: %+v", got)
			}
			if got.TargetWords != 0 {
				t.Errorf("TargetWords must echo 0, got %d", got.TargetWords)
			}
			if got.ActualWords != n {
				t.Errorf("ActualWords want %d, got %d", n, got.ActualWords)
			}
			if got.DeviationPercent != 0 {
				t.Errorf("DeviationPercent must be 0 when target=0, got %v", got)
			}
		})
	}
}

// ── 5. Short target 12 → acceptable range [7, 17] ───────────────────

func TestBudget_ShortTarget12_CanonicalRange(t *testing.T) {
	t.Parallel()
	cases := []struct {
		n    int
		pass bool
	}{
		{6, false},  // below floor 7
		{7, true},   // inclusive lower bound
		{10, true},  // mid-range
		{12, true},  // exact
		{17, true},  // inclusive upper bound
		{18, false}, // above ceiling 17
	}
	for _, tc := range cases {
		tc := tc
		t.Run("words_"+itoaForTest(tc.n), func(t *testing.T) {
			t.Parallel()
			got := CheckWordBudget(textOfNWords(tc.n), 12)
			if got.Pass != tc.pass {
				t.Fatalf("target=12 n=%d: want pass=%v, got pass=%v (report: %+v)",
					tc.n, tc.pass, got.Pass, got)
			}
		})
	}
}

// ── 6. explicit tolerance reaches the pure gate ────────────────────

func TestBudget_ExplicitTolerance(t *testing.T) {
	t.Parallel()
	// 15% of 600 is 510, so 510 is the inclusive boundary and 509 fails.
	if got := CheckWordBudgetWithTolerance(textOfNWords(510), 600, 15); !got.Pass {
		t.Fatalf("510 words at 15%% tolerance MUST pass; got %+v", got)
	}
	if got := CheckWordBudgetWithTolerance(textOfNWords(509), 600, 15); got.Pass {
		t.Fatalf("509 words at 15%% tolerance MUST fail; got %+v", got)
	}
	if got := CheckWordBudgetWithTolerance(textOfNWords(600), 600, 0); !got.Pass {
		t.Fatalf("a zero tolerance must fall back to the canonical %v%%; got %+v",
			scriptpkg.SegmentWordsTolerancePercent, got)
	}
}

// ── helpers ──────────────────────────────────────────────────────────

// itoaForTest avoids importing strconv everywhere — keeps the
// test file dependency-light. Equivalent to strconv.Itoa for
// non-negative ints.
func itoaForTest(n int) string {
	if n == 0 {
		return "0"
	}
	if n < 0 {
		return "-" + itoaForTest(-n)
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
