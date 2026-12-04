// Package gencore — word_budget_ticket_test.go pins the 2026-12-03 tickets:
// a clip introduction declaring 15–24 words (target 18) and an epilogue
// declaring 55–85 words (target 70) must be accepted only inside the explicit
// range, and a declared factual anchor must be present before TTS.
package gencore

import (
	"fmt"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func ticketValidationSettings() segmentValidationSettings {
	return segmentValidationSettings{segmentTolerancePercent: 15, totalTolerancePercent: 10}
}

// TestValidateSegmentTexts_ClipIntroExplicitRangeIsHard reproduces the v6
// incident: 10 of 23 introductions exceeded max_words 24, the longest at 36
// (exactly the 2x-target ceiling the clip-only bypass used to grant).
func TestValidateSegmentTexts_ClipIntroExplicitRangeIsHard(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords:  18,
		ClipEvidence: &scriptpkg.ClipEvidence{},
		Segments: []scriptpkg.ScriptSegment{{
			ID: "contesto-14", Topic: "Le contestazioni della Procura", ClipIDs: []string{"yt_clip"},
			TargetWords: 18, MinWords: 15, MaxWords: 24,
		}},
	}
	for _, words := range []int{15, 18, 24} {
		if got := validateSegmentTexts(plan, []string{textOfNWords(words)}, ticketValidationSettings()); !got.Valid {
			t.Fatalf("%d words must pass the declared 15–24 range: %+v", words, got)
		}
	}
	for _, words := range []int{14, 25, 26, 32, 36} {
		got := validateSegmentTexts(plan, []string{textOfNWords(words)}, ticketValidationSettings())
		if got.Valid {
			t.Fatalf("%d words must be rejected outside the declared 15–24 range: %+v", words, got)
		}
	}
	// The rejection names the explicit maximum, not a 2x-target ceiling.
	got := validateSegmentTexts(plan, []string{textOfNWords(36)}, ticketValidationSettings())
	if !strings.Contains(strings.Join(got.Reasons, " "), "explicit maximum=24") {
		t.Fatalf("36-word intro reason = %v, want explicit maximum=24", got.Reasons)
	}
}

// TestValidateSegmentTexts_TwentyThreeClipIntrosStayInRange certifies the
// delivered v6 shape end to end at the batch validator: 23 clip-bound
// introductions declaring 15–24 words accept only text inside the range.
func TestValidateSegmentTexts_TwentyThreeClipIntrosStayInRange(t *testing.T) {
	segments := make([]scriptpkg.ScriptSegment, 0, 23)
	texts := make([]string, 0, 23)
	for i := 0; i < 23; i++ {
		segments = append(segments, scriptpkg.ScriptSegment{
			ID: fmt.Sprintf("contesto-%02d", i+1), Topic: "clip intro", ClipIDs: []string{"yt_clip"},
			TargetWords: 18, MinWords: 15, MaxWords: 24,
		})
		texts = append(texts, textOfNWords(15+(i%10)))
	}
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 18, ClipEvidence: &scriptpkg.ClipEvidence{}, Segments: segments,
	}
	if got := validateSegmentTexts(plan, texts, ticketValidationSettings()); !got.Valid {
		t.Fatalf("23 in-range introductions must be accepted: %+v", got)
	}
	// contesto-14 was the 36-word regression, exactly the old 2x-target cap.
	texts[13] = textOfNWords(36)
	got := validateSegmentTexts(plan, texts, ticketValidationSettings())
	if got.Valid {
		t.Fatalf("the 36-word contesto-14 must be rejected in the 23-scene batch: %+v", got)
	}
	if len(got.InvalidIndexes) != 1 || got.InvalidIndexes[0] != 13 {
		t.Fatalf("invalid indexes = %v, want only contesto-14 at index 13", got.InvalidIndexes)
	}
}

// TestValidateSegmentTexts_EpilogueExplicitMinimumIsHard reproduces the third
// epilogue: 46 words against a declared 55–85 range was accepted because the
// 40% tolerance lowered the 55-word floor to 42.
func TestValidateSegmentTexts_EpilogueExplicitMinimumIsHard(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 70,
		Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale-3", Kind: "outro", Topic: "Epilogo conclusivo",
			TargetWords: 70, MinWords: 55, MaxWords: 85,
		}},
	}
	for _, words := range []int{55, 57, 70, 85} {
		if got := validateSegmentTexts(plan, []string{textOfNWords(words)}, ticketValidationSettings()); !got.Valid {
			t.Fatalf("%d words must pass the declared 55–85 range: %+v", words, got)
		}
	}
	for _, words := range []int{46, 54, 86} {
		got := validateSegmentTexts(plan, []string{textOfNWords(words)}, ticketValidationSettings())
		if got.Valid {
			t.Fatalf("%d words must be rejected outside the declared 55–85 range: %+v", words, got)
		}
	}
}

// TestValidateSegmentTexts_TrilogyEpilogueMinimumStaysAtEighty pins ticket 48:
// raising the 18-part epilogue target 120→150 for runtime must not raise its
// minimum with it. The failing V2 part produced 89 words: accepted at the
// delivered min_words 80, rejected at the transient 100 floor.
func TestValidateSegmentTexts_TrilogyEpilogueMinimumStaysAtEighty(t *testing.T) {
	epilogue := func(minimum int) *scriptpkg.ResolvedGenerationPlan {
		segments := make([]scriptpkg.ScriptSegment, 18)
		for i := range segments {
			segments[i] = scriptpkg.ScriptSegment{
				ID: fmt.Sprintf("epilogo-finale-%02d", i+1), Kind: "narration",
				Topic: "Epilogo", TargetWords: 150, MinWords: minimum, MaxWords: 200,
			}
		}
		return &scriptpkg.ResolvedGenerationPlan{
			TargetWords: 2700, MinWords: 18 * minimum, Segments: segments,
		}
	}
	// Numbered words keep every part's incipit distinct, so the repeated-opening
	// gate cannot mask the word-budget verdict under test.
	numberedWords := func(count, part int) string {
		words := make([]string, count)
		for i := range words {
			words[i] = fmt.Sprintf("parola%d_%d", part, i)
		}
		return strings.Join(words, " ")
	}
	texts := make([]string, 18)
	for i := range texts {
		texts[i] = numberedWords(150, i)
	}
	texts[15] = numberedWords(89, 15) // V2 epilogo-finale-16 (ticket 48)

	delivered := epilogue(80)
	if got := validateSegmentTexts(delivered, texts, ticketValidationSettings()); !got.Valid {
		t.Fatalf("an 89-word part must pass the delivered 150/80/200 epilogue budget: %+v", got)
	}
	raised := epilogue(100)
	got := validateSegmentTexts(raised, texts, ticketValidationSettings())
	if got.Valid {
		t.Fatal("an 89-word part must fail the transient 150/100/200 floor this regression replaces")
	}
	if len(got.InvalidIndexes) != 1 || got.InvalidIndexes[0] != 15 {
		t.Fatalf("invalid indexes = %v, want only the 89-word epilogue part at index 15", got.InvalidIndexes)
	}
}

// TestValidateSegmentTexts_RequiredFactsMustAppear pins the factual-beat gate:
// the 17 December hearing date must not be silently dropped from the closing
// beat, even when the word range is satisfied.
func TestValidateSegmentTexts_RequiredFactsMustAppear(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 70,
		Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale-3", Kind: "outro", Topic: "Epilogo conclusivo",
			TargetWords: 70, MinWords: 55, MaxWords: 85,
			RequiredFacts: []string{"17 dicembre 2026", "2 dicembre 2026"},
		}},
	}
	settings := ticketValidationSettings()
	withFacts := textOfNWords(60) + " come riportato il 2 dicembre 2026, l'udienza del 17 dicembre 2026"
	if got := validateSegmentTexts(plan, []string{withFacts}, settings); !got.Valid {
		t.Fatalf("narration carrying both declared facts must pass: %+v", got)
	}
	withoutDate := strings.Replace(withFacts, "17 dicembre 2026", "una data", 1)
	got := validateSegmentTexts(plan, []string{withoutDate}, settings)
	if got.Valid {
		t.Fatalf("narration missing the 17 December anchor must be rejected: %+v", got)
	}
	if !strings.Contains(strings.Join(got.Reasons, " "), "missing required facts") {
		t.Fatalf("reason = %v, want a missing required facts diagnostic", got.Reasons)
	}
}
