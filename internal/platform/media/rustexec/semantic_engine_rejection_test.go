package rustexec

import (
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

// TestValidateSemanticSceneOutcomeSurfacesPartialRejection pins ticket 11: a
// refused scene is not an error for the script, but it must be visible. Before
// this, a script with one rejected scene and eleven valid ones reported nothing
// at all, and the empty scene looked like a text with no facts.
func TestValidateSemanticSceneOutcomeSurfacesPartialRejection(t *testing.T) {
	result := &semantic.ScriptSemanticResult{Scenes: map[string]*semantic.SemanticCandidateBundle{
		"s01": {Status: "rejected", Reason: "model_missing"},
		"s02": {Status: "valid"},
		"s03": {Status: ""},
	}}
	if err := validateSemanticSceneOutcome(result); err != nil {
		t.Fatalf("partial rejection must not fail the script: %v", err)
	}
	if len(result.RejectedScenes) != 1 {
		t.Fatalf("RejectedScenes = %+v, want exactly one", result.RejectedScenes)
	}
	if got := result.RejectedScenes[0]; got.SceneID != "s01" || got.Reason != "model_missing" {
		t.Fatalf("rejection = %+v, want s01/model_missing", got)
	}
	if result.RejectedSceneCount() != 1 {
		t.Fatalf("count = %d", result.RejectedSceneCount())
	}
}

func TestValidateSemanticSceneOutcomeRejectsTheWholeScript(t *testing.T) {
	result := &semantic.ScriptSemanticResult{Scenes: map[string]*semantic.SemanticCandidateBundle{
		"s01": {Status: "rejected", Reason: "model_missing"},
		"s02": {Status: "rejected"},
	}}
	err := validateSemanticSceneOutcome(result)
	if !errors.Is(err, ErrSemanticAnalysisRejected) {
		t.Fatalf("err = %v, want ErrSemanticAnalysisRejected", err)
	}
	if len(result.RejectedScenes) != 2 {
		t.Fatalf("RejectedScenes = %+v, want two entries even on failure", result.RejectedScenes)
	}
}

func TestValidateSemanticSceneOutcomeKeepsOrderDeterministic(t *testing.T) {
	result := &semantic.ScriptSemanticResult{Scenes: map[string]*semantic.SemanticCandidateBundle{
		"s10": {Status: "rejected", Reason: "a"},
		"s02": {Status: "rejected", Reason: "b"},
		"s07": {Status: "rejected", Reason: "c"},
	}}
	if err := validateSemanticSceneOutcome(result); err == nil {
		t.Fatal("all-rejected script must fail")
	}
	want := []string{"s02", "s07", "s10"}
	for i, id := range want {
		if result.RejectedScenes[i].SceneID != id {
			t.Fatalf("RejectedScenes[%d] = %q, want %q (stable order)", i, result.RejectedScenes[i].SceneID, id)
		}
	}
}
