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
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 35 * 60_000, MaxDurationMS: 50 * 60_000, Segments: segments},
	}
}

func TestEditorialBudgetAcceptsUserRequestedLongformShape(t *testing.T) {
	item := canaryEditorialItem(32, 48_000, 1810) // 25m36s original clip audio.
	if got := editorialBudgetErrors(item, "canary"); len(got) != 0 {
		t.Fatalf("errors = %v, want requested 25m+ clips and 10–15m epilogue to pass", got)
	}
}

func TestEditorialBudgetRejectsShortClipAudioAndEpilogue(t *testing.T) {
	item := canaryEditorialItem(25, 45_000, 900)
	got := strings.Join(editorialBudgetErrors(item, "short"), "\n")
	for _, want := range []string{"CLIP_AUDIO_BUDGET_SHORTFALL", "EPILOGUE_WORD_BUDGET_MISSING"} {
		if !strings.Contains(got, want) {
			t.Fatalf("errors = %q, want %s", got, want)
		}
	}
}
