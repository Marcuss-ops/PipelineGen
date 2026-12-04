// Package scriptgeneration — word_budget_ticket_test.go pins the runner's
// pre-TTS verdict for the 2026-12-03 tickets: an explicit max_words is a
// ceiling and a declared fact must appear in the accepted narration.
package scriptgeneration

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestClipSceneVerdictEnforcesMaximumAndRequiredFacts(t *testing.T) {
	req := GenerateRequest{
		Source:         Source{Type: SourceClips},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale-3", Kind: "outro", TargetWords: 70, MinWords: 55, MaxWords: 85,
			RequiredFacts: []string{"17 dicembre 2026"},
		}}},
	}

	// Missing the declared date: rejected before TTS even though the word
	// range is satisfied.
	withoutFacts := Scene{ID: "epilogo-finale-3", Text: map[Language]string{"it": repeatedWords(60)}}
	err := clipSceneValidationError(withoutFacts, req, 0, nil)
	if err == nil || !strings.Contains(err.Error(), "SCRIPT_SCENE_TEXT_MISSING_FACTS") {
		t.Fatalf("missing required fact verdict = %v, want SCRIPT_SCENE_TEXT_MISSING_FACTS", err)
	}

	// Over the explicit ceiling: rejected with the explicit maximum named.
	tooLong := Scene{ID: "epilogo-finale-3", Text: map[Language]string{
		"it": repeatedWords(90) + " il 17 dicembre 2026",
	}}
	err = clipSceneValidationError(tooLong, req, 0, nil)
	if err == nil || !strings.Contains(err.Error(), "explicit_maximum=85") {
		t.Fatalf("over-maximum verdict = %v, want explicit_maximum=85", err)
	}

	// Inside the declared range and carrying the fact: accepted.
	valid := Scene{ID: "epilogo-finale-3", Text: map[Language]string{
		"it": repeatedWords(55) + " il 17 dicembre 2026",
	}}
	if err := clipSceneValidationError(valid, req, 0, nil); err != nil {
		t.Fatalf("in-range narration with the required fact must pass: %v", err)
	}
}
