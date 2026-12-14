package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// TestDuplicateTTSSceneIDsFindsRepeatedSceneLanguage pins the resume-path defect:
// a copied snapshot plus a second sum listed every scene twice. The detector is
// what makes that regression visible without changing the certified audio.
func TestDuplicateTTSSceneIDsFindsRepeatedSceneLanguage(t *testing.T) {
	scenes := []contract.TTSSSceneMetric{
		{SceneID: "scene-1", Language: "it"},
		{SceneID: "scene-2", Language: "it"},
		{SceneID: "scene-1", Language: "it"},
	}
	got := duplicateTTSSceneIDs(scenes)
	if len(got) != 1 || got[0] != "scene-1/it" {
		t.Fatalf("duplicates = %v, want [scene-1/it]", got)
	}
}

func TestDuplicateTTSSceneIDsAllowsSameSceneInTwoLanguages(t *testing.T) {
	scenes := []contract.TTSSSceneMetric{
		{SceneID: "scene-1", Language: "it"},
		{SceneID: "scene-1", Language: "en"},
	}
	if got := duplicateTTSSceneIDs(scenes); len(got) != 0 {
		t.Fatalf("duplicates = %v, want none (one scene, two languages)", got)
	}
}

func TestDuplicateTTSSceneIDsEmpty(t *testing.T) {
	if got := duplicateTTSSceneIDs(nil); got != nil {
		t.Fatalf("duplicates = %v, want nil", got)
	}
}
