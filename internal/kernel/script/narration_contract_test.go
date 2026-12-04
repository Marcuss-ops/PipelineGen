package script

import (
	"strings"
	"testing"
)

// TestNarrationWordFloor pins the ONE floor contract shared by the ingress,
// `velox preflight` and the runner: authored narration needs
// MinimumClipSceneWords, clip cutaways and intro copy are exempt.
func TestNarrationWordFloor(t *testing.T) {
	cases := []struct {
		name    string
		segment ScriptSegment
		want    int
	}{
		{"narration uses the canonical floor", ScriptSegment{Kind: "narration"}, MinimumClipSceneWords},
		{"clip narration uses the canonical floor", ScriptSegment{Kind: "clip"}, MinimumClipSceneWords},
		{"explicit min_words wins", ScriptSegment{Kind: "narration", MinWords: 20}, 20},
		{"intro is exempt", ScriptSegment{Kind: "intro"}, 0},
		{"intro is exempt even with min_words", ScriptSegment{Kind: " Intro ", MinWords: 12}, 0},
		{"no_voiceover cutaway is exempt", ScriptSegment{Kind: "clip", NoVoiceover: true}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NarrationWordFloor(tc.segment); got != tc.want {
				t.Fatalf("NarrationWordFloor(%+v) = %d, want %d", tc.segment, got, tc.want)
			}
		})
	}
}

func TestValidateAuthoredNarration(t *testing.T) {
	short := strings.Repeat("parola ", 10) // ten words, below the floor
	long := strings.Repeat("parola ", MinimumClipSceneWords)

	t.Run("verbatim short narration is rejected at ingress", func(t *testing.T) {
		spec := ScriptSpec{
			SourceTextVerbatim: true,
			Segments: []ScriptSegment{
				{ID: "seg-01", Kind: "narration", SourceText: short},
			},
		}
		problems := ValidateAuthoredNarration(spec)
		if len(problems) != 1 {
			t.Fatalf("want 1 problem, got %v", problems)
		}
		if !strings.Contains(problems[0], "SCRIPT_SCENE_TEXT_INVALID") {
			t.Fatalf("want the runner's stable code in the message, got %q", problems[0])
		}
	})

	t.Run("verbatim narration at the floor passes", func(t *testing.T) {
		spec := ScriptSpec{
			SourceTextVerbatim: true,
			Segments:           []ScriptSegment{{ID: "seg-01", Kind: "narration", SourceText: long}},
		}
		if problems := ValidateAuthoredNarration(spec); len(problems) != 0 {
			t.Fatalf("want no problems, got %v", problems)
		}
	})

	t.Run("intro copy is exempt", func(t *testing.T) {
		spec := ScriptSpec{
			SourceTextVerbatim: true,
			Segments:           []ScriptSegment{{ID: "intro-01", Kind: "intro", SourceText: short}},
		}
		if problems := ValidateAuthoredNarration(spec); len(problems) != 0 {
			t.Fatalf("want no problems, got %v", problems)
		}
	})

	t.Run("no_voiceover cutaway is exempt", func(t *testing.T) {
		spec := ScriptSpec{
			SourceTextVerbatim: true,
			Segments:           []ScriptSegment{{ID: "clip-01", Kind: "clip", NoVoiceover: true, SourceText: short}},
		}
		if problems := ValidateAuthoredNarration(spec); len(problems) != 0 {
			t.Fatalf("want no problems, got %v", problems)
		}
	})

	t.Run("generated prose is not checked statically", func(t *testing.T) {
		spec := ScriptSpec{
			Segments: []ScriptSegment{{ID: "seg-01", Kind: "narration", SourceText: short}},
		}
		if problems := ValidateAuthoredNarration(spec); len(problems) != 0 {
			t.Fatalf("want no problems, got %v", problems)
		}
	})
}

// TestToleranceFloorWords pins the single rounding rule both gates share.
func TestToleranceFloorWords(t *testing.T) {
	cases := []struct {
		name      string
		declared  int
		tolerance float64
		want      int
	}{
		{"canonical 40% of 600", 600, SegmentWordsTolerancePercent, 360},
		{"canonical 40% of 510", 510, SegmentWordsTolerancePercent, 306},
		{"rounds down", 499, SegmentWordsTolerancePercent, 299},
		{"explicit tolerance is honored", 600, 15, 510},
		{"zero tolerance falls back to the canonical one", 600, 0, 360},
		{"no declared budget has no floor", 0, SegmentWordsTolerancePercent, 0},
		{"100% tolerance removes the floor", 600, 100, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ToleranceFloorWords(tc.declared, tc.tolerance); got != tc.want {
				t.Fatalf("ToleranceFloorWords(%d, %v) = %d, want %d", tc.declared, tc.tolerance, got, tc.want)
			}
		})
	}
}

// TestResolveWordBudget pins the SSOT resolution: an explicit min_words is a
// hard floor (never relaxed by the tolerance), a bare target_words keeps the
// percentage floor, and max_words is carried through unchanged.
func TestResolveWordBudget(t *testing.T) {
	budget := ResolveWordBudget(600, 510, 750, SegmentWordsTolerancePercent)
	if budget.Target != 600 || budget.RequestedMin != 510 || budget.HardMin != 510 || budget.Max != 750 {
		t.Fatalf("budget = %+v, want target 600 / requested 510 / hard 510 / max 750", budget)
	}
	budget = ResolveWordBudget(600, 300, 0, SegmentWordsTolerancePercent)
	if budget.RequestedMin != 300 || budget.HardMin != 300 {
		t.Fatalf("explicit min budget = %+v, want requested/hard 300", budget)
	}
	// Without min_words the requested minimum collapses to the tolerance
	// floor of the bare target.
	budget = ResolveWordBudget(600, 0, 0, SegmentWordsTolerancePercent)
	if budget.RequestedMin != 360 || budget.HardMin != 360 || budget.Max != 0 {
		t.Fatalf("budget without min_words = %+v, want requested/hard 360 and no max", budget)
	}
	// A declared min is exact even without a target.
	budget = ResolveWordBudget(0, 500, 0, 15)
	if budget.Target != 500 || budget.HardMin != 500 {
		t.Fatalf("min-only budget = %+v, want target/hard 500", budget)
	}
	// No budget at all stays a no-op instead of inventing a floor.
	if budget = ResolveWordBudget(0, 0, 0, SegmentWordsTolerancePercent); budget.HardMin != 0 || budget.Target != 0 {
		t.Fatalf("empty budget = %+v, want zero values", budget)
	}
	// A non-positive tolerance resolves to the canonical percentage for a
	// bare target, while an explicit min stays exact.
	if budget = ResolveWordBudget(100, 0, 0, 0); budget.HardMin != 60 || budget.TolerancePercent != SegmentWordsTolerancePercent {
		t.Fatalf("zero tolerance bare-target budget = %+v, want hard 60 and tolerance 40", budget)
	}
	if budget = ResolveWordBudget(100, 80, 0, 0); budget.HardMin != 80 {
		t.Fatalf("zero tolerance explicit-min budget = %+v, want hard 80", budget)
	}
}

func TestToleranceCeilingWords(t *testing.T) {
	cases := []struct {
		declared  int
		tolerance float64
		want      int
	}{
		{100, SegmentWordsTolerancePercent, 140},
		{101, SegmentWordsTolerancePercent, 142}, // 141.4 rounds up
		{100, 0, 140},
		{0, SegmentWordsTolerancePercent, 0},
	}
	for _, tc := range cases {
		if got := ToleranceCeilingWords(tc.declared, tc.tolerance); got != tc.want {
			t.Fatalf("ToleranceCeilingWords(%d, %v) = %d, want %d", tc.declared, tc.tolerance, got, tc.want)
		}
	}
}

// TestNarrationAcceptanceFloor pins the generated-text verdict: an explicit
// min_words is the exact floor (the 40% tolerance applies only to a bare
// target), while authored/verbatim copy keeps its own floor.
func TestNarrationAcceptanceFloor(t *testing.T) {
	cases := []struct {
		name    string
		segment ScriptSegment
		want    int
	}{
		{"explicit min 510 is the exact floor", ScriptSegment{Kind: "narration", TargetWords: 600, MinWords: 510}, 510},
		{"a min above the target stays authoritative", ScriptSegment{Kind: "narration", TargetWords: 600, MinWords: 900}, 900},
		{"a lower requested min is exact", ScriptSegment{Kind: "narration", TargetWords: 600, MinWords: 100}, 100},
		{"target only uses the target floor", ScriptSegment{Kind: "narration", TargetWords: 400}, 240},
		{"no declared bounds keeps the canonical floor", ScriptSegment{Kind: "clip"}, MinimumClipSceneWords},
		{"intro is exempt", ScriptSegment{Kind: "intro", TargetWords: 600, MinWords: 510}, 0},
		{"no_voiceover cutaway is exempt", ScriptSegment{Kind: "clip", NoVoiceover: true, TargetWords: 600}, 0},
		{"the anti-empty floor is never relaxed", ScriptSegment{Kind: "narration", TargetWords: 10, MinWords: 10}, MinimumClipSceneWords},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NarrationAcceptanceFloor(tc.segment); got != tc.want {
				t.Fatalf("NarrationAcceptanceFloor(%+v) = %d, want %d", tc.segment, got, tc.want)
			}
		})
	}
}

func TestNarrationAcceptanceFloorForScene(t *testing.T) {
	segments := []ScriptSegment{
		{ID: "long", Kind: "narration", TargetWords: 600, MinWords: 510},
		{ID: "intro", Kind: "intro", MinWords: 500},
	}
	if got := NarrationAcceptanceFloorForScene(segments, "long"); got != 510 {
		t.Fatalf("long scene floor = %d, want the exact min_words 510", got)
	}
	if got := NarrationAcceptanceFloorForScene(segments, "intro"); got != 0 {
		t.Fatalf("intro floor = %d, want 0", got)
	}
	if got := NarrationAcceptanceFloorForScene(segments, "unknown"); got != MinimumClipSceneWords {
		t.Fatalf("unknown scene floor = %d, want %d", got, MinimumClipSceneWords)
	}
}

// TestNarrationWordBudgetTinyTarget pins that the structural floor also lifts
// repair guidance: a 10-word target can never ask a repair for 6 words while
// the verdict requires 12.
func TestNarrationWordBudgetTinyTarget(t *testing.T) {
	budget, ok := NarrationWordBudget(ScriptSegment{Kind: "narration", TargetWords: 10}, SegmentWordsTolerancePercent)
	if !ok {
		t.Fatal("a narrated segment must own a budget")
	}
	if budget.HardMin != MinimumClipSceneWords || budget.RequestedMin != MinimumClipSceneWords {
		t.Fatalf("tiny-target budget = %+v, want hard/requested %d", budget, MinimumClipSceneWords)
	}
	if _, ok := NarrationWordBudget(ScriptSegment{Kind: "intro", TargetWords: 600}, SegmentWordsTolerancePercent); ok {
		t.Fatal("intro must stay exempt")
	}
}

func TestNarrationFloorForScene(t *testing.T) {
	segments := []ScriptSegment{
		{ID: "intro-01", Kind: "intro", MinWords: 1},
		{ID: "clip-01", Kind: "clip", NoVoiceover: true},
		{ID: "seg-01", Kind: "narration"},
	}
	if got := NarrationFloorForScene(segments, "intro-01"); got != 0 {
		t.Fatalf("intro floor = %d, want 0", got)
	}
	if got := NarrationFloorForScene(segments, "clip-01"); got != 0 {
		t.Fatalf("cutaway floor = %d, want 0", got)
	}
	if got := NarrationFloorForScene(segments, "seg-01"); got != MinimumClipSceneWords {
		t.Fatalf("narration floor = %d, want %d", got, MinimumClipSceneWords)
	}
	if got := NarrationFloorForScene(segments, "unknown"); got != MinimumClipSceneWords {
		t.Fatalf("unknown scene must keep the canonical floor, got %d", got)
	}
}
