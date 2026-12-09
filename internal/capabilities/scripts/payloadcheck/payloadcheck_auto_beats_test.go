package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func autoBeatsEnvelope(target int, autoBeats bool) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID:    "longform",
		Model: "gemma4:e4b",
		ScriptParams: scriptpkg.ScriptSpec{
			AutoBeats: autoBeats,
			Segments: []scriptpkg.ScriptSegment{{
				ID: "s1", Kind: "text", TargetWords: target,
			}},
		},
	}}}
}

// TestSubmissionAcceptsLongFormWithAutoBeats pins ticket 07's native long-form
// path: a 900-word scene is no longer refused when the generator is allowed to
// split the budget into beats. The video keeps its declared duration.
func TestSubmissionAcceptsLongFormWithAutoBeats(t *testing.T) {
	for _, err := range SubmissionErrors(autoBeatsEnvelope(900, true)) {
		if strings.Contains(err, "SEGMENT_TARGET_TOO_LARGE") {
			t.Fatalf("auto_beats payload refused: %s", err)
		}
	}
	warnings := SubmissionWarnings(autoBeatsEnvelope(900, true))
	found := false
	for _, warning := range warnings {
		if strings.Contains(warning, "BEATS_PLANNED") {
			found = true
			if !strings.Contains(warning, "[220 220 220 240]") {
				t.Fatalf("beat plan not named: %s", warning)
			}
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want a BEATS_PLANNED finding naming the beat plan", warnings)
	}
}

// TestSubmissionStillRefusesLongFormWithoutAutoBeats keeps the old gate: the
// opt-in is explicit, so an accidental 900-word scene is still refused before
// it burns a run — and the message now names the beat remedy.
func TestSubmissionStillRefusesLongFormWithoutAutoBeats(t *testing.T) {
	errs := SubmissionErrors(autoBeatsEnvelope(900, false))
	if len(errs) != 1 || !strings.Contains(errs[0], "SEGMENT_TARGET_TOO_LARGE") {
		t.Fatalf("errors = %v, want one SEGMENT_TARGET_TOO_LARGE", errs)
	}
	if !strings.Contains(errs[0], "auto_beats=true") {
		t.Fatalf("message does not offer the beat remedy: %s", errs[0])
	}
	// The only mention of shortening must be the prohibition itself: the
	// remedy list has to leave the episode length untouched.
	if !strings.Contains(errs[0], "Do NOT shorten the requested video") {
		t.Fatalf("message does not forbid shortening: %s", errs[0])
	}
	if strings.Contains(errs[0], "reduce the duration") || strings.Contains(errs[0], "fewer words") {
		t.Fatalf("message suggests degrading the narration: %s", errs[0])
	}
}
