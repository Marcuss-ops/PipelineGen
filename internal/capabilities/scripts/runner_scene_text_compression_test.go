package scriptgeneration

import (
	"context"
	"errors"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// boundsRepairingTextGenerator implements the bidirectional repair port and
// records the contract it was given, so the runner test can prove compression
// was requested with the explicit maximum and the declared fact.
type boundsRepairingTextGenerator struct {
	texts        []string
	calls        int
	minimumWords []int
	maximumWords []int
	facts        [][]string
}

func (g *boundsRepairingTextGenerator) GenerateSceneText(context.Context, GenerateRequest) ([]Scene, error) {
	return nil, errors.New("GenerateSceneText must not be called by the repair path")
}

func (g *boundsRepairingTextGenerator) RepairSceneText(ctx context.Context, req GenerateRequest, scene Scene, minimumWords int, attempt int) (Scene, error) {
	return g.RepairSceneTextWithinBounds(ctx, req, scene, minimumWords, 0, nil, attempt)
}

func (g *boundsRepairingTextGenerator) RepairSceneTextWithinBounds(_ context.Context, _ GenerateRequest, scene Scene, minimumWords, maximumWords int, requiredFacts []string, attempt int) (Scene, error) {
	g.calls++
	g.minimumWords = append(g.minimumWords, minimumWords)
	g.maximumWords = append(g.maximumWords, maximumWords)
	g.facts = append(g.facts, append([]string(nil), requiredFacts...))
	if len(g.texts) == 0 {
		return Scene{}, errors.New("no repair text configured")
	}
	index := attempt - 1
	if index >= len(g.texts) {
		index = len(g.texts) - 1
	}
	out := scene
	out.Text = make(map[Language]string, len(scene.Text))
	for lang, text := range scene.Text {
		out.Text[lang] = text
	}
	out.Text["it"] = g.texts[index]
	return out, nil
}

func compressionTestRequest() GenerateRequest {
	return GenerateRequest{
		Source:         Source{Type: SourceClips},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale-3", Topic: "Epilogo conclusivo",
			TargetWords: 70, MinWords: 55, MaxWords: 85,
			RequiredFacts: []string{"17 dicembre 2026"},
		}}},
	}
}

// TestRepairShortClipScenesCompressesOverMaximum is the Ticket 06 compression
// regression: 96 words against max_words 85 must be repaired DOWN into the
// declared range, with the explicit maximum and the required fact passed to the
// generator, before TTS.
func TestRepairShortClipScenesCompressesOverMaximum(t *testing.T) {
	repairText := repeatedWords(60) + " il 17 dicembre 2026"
	gen := &boundsRepairingTextGenerator{texts: []string{repairText}}
	runner := &Runner{textGen: gen}
	req := compressionTestRequest()
	scenes := []Scene{{
		ID: "epilogo-finale-3", Index: 0,
		Text: map[Language]string{"it": repeatedWords(95) + " il 17 dicembre 2026"},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-compress", req, scenes, nil)

	if got := attempts["epilogo-finale-3"]; got != 1 {
		t.Fatalf("repair attempts = %d, want 1", got)
	}
	if gen.calls != 1 || len(gen.maximumWords) != 1 || gen.maximumWords[0] != 85 {
		t.Fatalf("bounds repair calls=%d maximums=%v, want one call with maximum 85", gen.calls, gen.maximumWords)
	}
	if gen.minimumWords[0] != 55 {
		t.Fatalf("minimum = %d, want 55", gen.minimumWords[0])
	}
	if len(gen.facts[0]) != 1 || gen.facts[0][0] != "17 dicembre 2026" {
		t.Fatalf("required facts = %v, want the declared 17 December anchor", gen.facts[0])
	}
	words := scriptpkg.WordCount(scenes[0].Text["it"])
	if words < 55 || words > 85 {
		t.Fatalf("compressed words = %d, want 55..85", words)
	}
	if err := clipSceneValidationError(scenes[0], req, 0, attempts); err != nil {
		t.Fatalf("compressed epilogue is still invalid: %v", err)
	}
}

// A generator that only implements the legacy expansion method must still be
// able to repair a too-long draft: the runner judges the candidate by distance
// from the range, not by length alone.
func TestRepairShortClipScenesCompressesWithLegacyRepairPort(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(60) + " il 17 dicembre 2026"}}
	runner := &Runner{textGen: gen}
	req := compressionTestRequest()
	scenes := []Scene{{
		ID: "epilogo-finale-3", Index: 0,
		Text: map[Language]string{"it": repeatedWords(95) + " il 17 dicembre 2026"},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-compress-legacy", req, scenes, nil)

	if got := attempts["epilogo-finale-3"]; got != 1 {
		t.Fatalf("repair attempts = %d, want 1", got)
	}
	if words := scriptpkg.WordCount(scenes[0].Text["it"]); words < 55 || words > 85 {
		t.Fatalf("compressed words = %d, want 55..85", words)
	}
	if err := clipSceneValidationError(scenes[0], req, 0, attempts); err != nil {
		t.Fatalf("compressed epilogue is still invalid: %v", err)
	}
}
