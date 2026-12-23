package payloadcheck

import (
	"strings"
	"testing"

	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func canaryEditorialItem(clipCount int, clipDurationMS int64, epilogueWords int) *scriptpkg.GenerationItemV2 {
	segments := make([]scriptpkg.ScriptSegment, 0, clipCount*2+1)
	for n := 0; n < clipCount; n++ {
		segments = append(segments,
			scriptpkg.ScriptSegment{ID: "bridge-" + string(rune('a'+n%26)), Kind: "narration", SourceText: strings.Repeat("ponte ", 30), TargetWords: 30},
			scriptpkg.ScriptSegment{ID: "clip-" + string(rune('a'+n%26)), Kind: "clip", ClipIDs: []string{"clip"}, NoVoiceover: true, DurationMS: clipDurationMS},
		)
	}
	segments = append(segments, scriptpkg.ScriptSegment{ID: "epilogo-finale", Kind: "narration", SourceText: strings.Repeat("epilogo ", epilogueWords), TargetWords: epilogueWords})
	return &scriptpkg.GenerationItemV2{
		Audio:        scriptpkg.AudioOutputConfig{MixPolicy: kernelaudio.MixVoiceoverOnly},
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 35 * 60_000, MaxDurationMS: 45 * 60_000, Segments: segments},
	}
}

func TestEditorialBudgetAcceptsUserRequestedLongformShape(t *testing.T) {
	item := canaryEditorialItem(32, 48_000, 1100) // 25m36s original clip audio.
	if got := editorialBudgetErrors(item, "canary"); len(got) != 0 {
		t.Fatalf("errors = %v, want requested 25m+ clips and 6–9m epilogue to pass", got)
	}
}

func TestEditorialBudgetRejectsShortClipAudioAndEpilogue(t *testing.T) {
	item := canaryEditorialItem(25, 30_000, 500)
	got := strings.Join(editorialBudgetErrors(item, "short"), "\n")
	for _, want := range []string{"CLIP_AUDIO_BUDGET_SHORTFALL", "EPILOGUE_WORD_BUDGET_MISSING"} {
		if !strings.Contains(got, want) {
			t.Fatalf("errors = %q, want %s", got, want)
		}
	}
}

func TestEditorialBudgetFindingsAreWarningsUnlessStrictIsRequested(t *testing.T) {
	item := canaryEditorialItem(25, 30_000, 500)
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{*item}}
	containsEditorial := func(findings []string) bool {
		for _, finding := range findings {
			if strings.Contains(finding, "CLIP_AUDIO_BUDGET_SHORTFALL") || strings.Contains(finding, "EPILOGUE_WORD_BUDGET_MISSING") {
				return true
			}
		}
		return false
	}
	if containsEditorial(SubmissionErrors(env)) {
		t.Fatal("default editorial budget findings must not reject the payload")
	}
	if !containsEditorial(SubmissionWarnings(env)) {
		t.Fatal("default editorial budget findings must be reported as warnings")
	}
	env.Items[0].EditorialGatePolicy = "strict"
	if !containsEditorial(SubmissionErrors(env)) {
		t.Fatal("strict editorial budget findings must reject the payload")
	}
}

func TestEditorialBudgetRejectsTrailingNarrationAfterLastClip(t *testing.T) {
	item := canaryEditorialItem(32, 48_000, 1100)
	// A narrated coda after the last clip (not the declared epilogue) longer
	// than the epilogue ceiling: accepted here it would fail the runtime
	// measured budget after TTS.
	item.ScriptParams.Segments = append(item.ScriptParams.Segments,
		scriptpkg.ScriptSegment{ID: "coda-narrata", Kind: "narration", SourceText: strings.Repeat("coda ", 1500), TargetWords: 1500})
	got := strings.Join(editorialBudgetErrors(item, "canary"), "\n")
	if !strings.Contains(got, "EPILOGUE_WORD_BUDGET_EXCEEDED trailing narration after the last clip") {
		t.Fatalf("errors = %q, want EPILOGUE_WORD_BUDGET_EXCEEDED on the trailing coda", got)
	}
}
