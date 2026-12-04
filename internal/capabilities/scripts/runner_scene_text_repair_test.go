package scriptgeneration

import (
	"context"
	"errors"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// repairingTextGenerator implements both TextGenerator and SceneTextRepairer.
// GenerateSceneText is intentionally unused in these tests; the repair seam is
// the behavior under test.
type repairingTextGenerator struct {
	texts []string
	calls int
}

func (g *repairingTextGenerator) GenerateSceneText(context.Context, GenerateRequest) ([]Scene, error) {
	return nil, errors.New("GenerateSceneText must not be called by the repair path")
}

func (g *repairingTextGenerator) RepairSceneText(_ context.Context, _ GenerateRequest, scene Scene, _ int, attempt int) (Scene, error) {
	g.calls++
	if len(g.texts) == 0 {
		return Scene{}, errors.New("no repair text configured")
	}
	index := attempt - 1
	if index >= len(g.texts) {
		index = len(g.texts) - 1
	}
	out := scene
	// Copy the map: the repair seam must not mutate the caller's scene through
	// map aliasing, or a rejected candidate would still leak into the scene.
	out.Text = make(map[Language]string, len(scene.Text))
	for lang, text := range scene.Text {
		out.Text[lang] = text
	}
	out.Text["it"] = g.texts[index]
	return out, nil
}

func repairTestRequest() GenerateRequest {
	return GenerateRequest{
		Source:         Source{Type: SourceClips},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			Segments: []scriptpkg.ScriptSegment{{
				ID:          "scene-1",
				Topic:       "una storia",
				TargetWords: 650,
				MinWords:    600,
			}},
		},
	}
}

func repeatedWords(count int) string {
	return strings.TrimSpace(strings.Repeat("parola ", count))
}

func TestRepairShortClipScenesExpandsToFloor(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(650)}}
	runner := &Runner{textGen: gen}
	req := repairTestRequest()
	scenes := []Scene{{
		ID:    "scene-1",
		Index: 0,
		// 350 is below the tolerated floor of 390 (650 target, 40%).
		Text: map[Language]string{"it": repeatedWords(350)},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-repair-ok", req, scenes, nil)

	if got := attempts["scene-1"]; got != 1 {
		t.Fatalf("repair attempts = %d, want 1", got)
	}
	if got := scriptpkg.WordCount(scenes[0].Text["it"]); got != 650 {
		t.Fatalf("repaired words = %d, want 650", got)
	}
	if err := clipSceneValidationError(scenes[0], req, 0, attempts); err != nil {
		t.Fatalf("repaired scene still invalid: %v", err)
	}
	if got := gen.calls; got != 1 {
		t.Fatalf("repair calls = %d, want 1", got)
	}
}

// TestRepairShortClipScenesSkipsTextInsideBareTargetTolerance pins
// SCRIPTBUDGET-SSOT: the 40% tolerance applies to a bare target. A
// 650-word aim at 497 words is inside its 390-word floor and must not
// trigger a repair.
func TestRepairShortClipScenesSkipsTextInsideBareTargetTolerance(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(650)}}
	runner := &Runner{textGen: gen}
	req := repairTestRequest()
	// No explicit min_words: only the bare target owns the tolerance.
	req.ScriptParams.Segments[0].MinWords = 0
	scenes := []Scene{{
		ID:    "scene-1",
		Index: 0,
		Text:  map[Language]string{"it": repeatedWords(497)},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-repair-skip", req, scenes, nil)

	if len(attempts) != 0 {
		t.Fatalf("repair attempts = %v, want none for text inside the bare-target tolerance", attempts)
	}
	if got := gen.calls; got != 0 {
		t.Fatalf("repair calls = %d, want 0", got)
	}
	if got := scriptpkg.WordCount(scenes[0].Text["it"]); got != 497 {
		t.Fatalf("scene words = %d, want the untouched 497", got)
	}
	if err := clipSceneValidationError(scenes[0], req, 0, attempts); err != nil {
		t.Fatalf("497 words is inside the bare-target tolerance and must pass: %v", err)
	}
}

// TestRepairShortClipScenesRepairsBelowExplicitMinimum is the ticket
// regression: a 600-word explicit min_words is a hard bound, so 497 words
// must be repaired before the verdict (and before TTS).
func TestRepairShortClipScenesRepairsBelowExplicitMinimum(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(650)}}
	runner := &Runner{textGen: gen}
	req := repairTestRequest() // target 650, min_words 600
	scenes := []Scene{{
		ID:    "scene-1",
		Index: 0,
		Text:  map[Language]string{"it": repeatedWords(497)},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-repair-min", req, scenes, nil)

	if got := attempts["scene-1"]; got != 1 {
		t.Fatalf("repair attempts = %d, want 1 for text below the explicit minimum", got)
	}
	if got := gen.calls; got != 1 {
		t.Fatalf("repair calls = %d, want 1", got)
	}
	if got := scriptpkg.WordCount(scenes[0].Text["it"]); got != 650 {
		t.Fatalf("repaired words = %d, want 650", got)
	}
}

func TestRepairShortClipScenesStopsAfterTwoFailedRepairs(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(350), repeatedWords(350)}}
	runner := &Runner{textGen: gen}
	req := repairTestRequest()
	scenes := []Scene{{
		ID:    "scene-1",
		Index: 0,
		Text:  map[Language]string{"it": repeatedWords(350)},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-repair-fail", req, scenes, nil)

	if got := attempts["scene-1"]; got != maxSceneTextRepairAttempts {
		t.Fatalf("repair attempts = %d, want %d", got, maxSceneTextRepairAttempts)
	}
	if got := scriptpkg.WordCount(scenes[0].Text["it"]); got != 350 {
		t.Fatalf("scene words = %d, want the unchanged 350", got)
	}
	err := clipSceneValidationError(scenes[0], req, 0, attempts)
	if err == nil {
		t.Fatal("short scene must still fail validation")
	}
	if !strings.Contains(err.Error(), "SCRIPT_SCENE_TEXT_INVALID") {
		t.Fatalf("error = %v, want SCRIPT_SCENE_TEXT_INVALID", err)
	}
	if !strings.Contains(err.Error(), "repair_attempts=2") {
		t.Fatalf("error = %v, want repair_attempts=2", err)
	}
	if got := gen.calls; got != maxSceneTextRepairAttempts {
		t.Fatalf("repair calls = %d, want %d", got, maxSceneTextRepairAttempts)
	}
}

// TestRepairShortClipScenesKeepsBestCandidate pins #9/#10: a shorter repair
// must never replace a longer clean draft, even when both are below the floor.
func TestRepairShortClipScenesKeepsBestCandidate(t *testing.T) {
	gen := &repairingTextGenerator{texts: []string{repeatedWords(300), repeatedWords(280)}}
	runner := &Runner{textGen: gen}
	req := repairTestRequest()
	scenes := []Scene{{
		ID:    "scene-1",
		Index: 0,
		Text:  map[Language]string{"it": repeatedWords(350)},
	}}

	attempts := runner.repairShortClipScenes(context.Background(), "run-repair-worse", req, scenes, nil)

	if got := scriptpkg.WordCount(scenes[0].Text["it"]); got != 350 {
		t.Fatalf("scene words = %d, want the best 350-word candidate", got)
	}
	if got := attempts["scene-1"]; got != maxSceneTextRepairAttempts {
		t.Fatalf("repair attempts = %d, want %d", got, maxSceneTextRepairAttempts)
	}
}

// TestClipSceneValidationErrorAcceptsCanonicalTolerance pins the reported
// failure directly: target 600 / min_words 510 / 497 words must pass, while
// the 359-word side of the boundary must fail with the effective minimum.
func TestClipSceneValidationErrorTreatsExplicitBoundsAsHard(t *testing.T) {
	req := GenerateRequest{
		Source:         Source{Type: SourceClips},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "scene-1", Kind: "narration", TargetWords: 600, MinWords: 510,
		}}},
	}
	// An explicit min_words 510 is exact: 509 words must not be accepted,
	// and the 497-word draft of the ticket is rejected before TTS.
	cases := []struct {
		words   int
		wantErr bool
	}{
		{600, false},
		{510, false},
		{509, true},
		{497, true},
		{450, true},
		{360, true},
		{359, true},
	}
	for _, tc := range cases {
		scene := Scene{ID: "scene-1", Text: map[Language]string{"it": repeatedWords(tc.words)}}
		err := clipSceneValidationError(scene, req, 0, nil)
		if (err != nil) != tc.wantErr {
			t.Fatalf("words=%d: err=%v, wantErr=%v", tc.words, err, tc.wantErr)
		}
		if err != nil && !strings.Contains(err.Error(), "effective_minimum=510") {
			t.Fatalf("error = %v, want effective_minimum=510", err)
		}
	}
}

// TestClipSceneValidationErrorKeepsBareTargetTolerance certifies the other
// half of the contract: with no explicit min_words, the 600-word aim keeps its
// 360-word tolerated floor.
func TestClipSceneValidationErrorKeepsBareTargetTolerance(t *testing.T) {
	req := GenerateRequest{
		Source:         Source{Type: SourceClips},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "scene-1", Kind: "narration", TargetWords: 600,
		}}},
	}
	cases := []struct {
		words   int
		wantErr bool
	}{
		{600, false},
		{510, false},
		{497, false},
		{450, false},
		{360, false},
		{359, true},
	}
	for _, tc := range cases {
		scene := Scene{ID: "scene-1", Text: map[Language]string{"it": repeatedWords(tc.words)}}
		err := clipSceneValidationError(scene, req, 0, nil)
		if (err != nil) != tc.wantErr {
			t.Fatalf("words=%d: err=%v, wantErr=%v", tc.words, err, tc.wantErr)
		}
		if err != nil && !strings.Contains(err.Error(), "effective_minimum=360") {
			t.Fatalf("error = %v, want effective_minimum=360", err)
		}
	}
}

// TestClipSceneValidationErrorExemptsAuthoredIntroAndCutaway keeps the
// authored-intro and no_voiceover contracts untouched by the word budget.
func TestClipSceneValidationErrorExemptsAuthoredIntroAndCutaway(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "intro", Kind: "intro", TargetWords: 600, MinWords: 510},
			{ID: "cut", NoVoiceover: true, TargetWords: 600, MinWords: 510},
		}},
	}
	for _, id := range []string{"intro", "cut"} {
		scene := Scene{ID: id, Text: map[Language]string{"it": "breve"}}
		if err := clipSceneValidationError(scene, req, 0, nil); err != nil {
			t.Fatalf("%s must be exempt from the narration word floor: %v", id, err)
		}
		if clipSceneNeedsRepair(scene, req, 0) {
			t.Fatalf("%s must not trigger a word-budget repair", id)
		}
	}
}

func TestClipSceneValidationErrorStillBlocksStructuralDefects(t *testing.T) {
	req := repairTestRequest()
	for _, tc := range []struct {
		name string
		text string
		code string
	}{
		{"empty", "", "SCRIPT_SCENE_TEXT_INVALID"},
		{"placeholder", "Scene 1", "SCRIPT_SCENE_TEXT_INVALID"},
		{"contaminated", repeatedWords(400) + " clip description: leaked prompt", "SCRIPT_SCENE_TEXT_CONTAMINATED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scene := Scene{ID: "scene-1", Text: map[Language]string{"it": tc.text}}
			err := clipSceneValidationError(scene, req, 0, nil)
			if err == nil || !strings.Contains(err.Error(), tc.code) {
				t.Fatalf("error = %v, want %s", err, tc.code)
			}
		})
	}
}
