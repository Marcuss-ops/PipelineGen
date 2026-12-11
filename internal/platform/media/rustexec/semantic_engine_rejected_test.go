package rustexec

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Ticket asset-semantic-hardening/04: a scene the worker refused keeps its
// Status/Reason, and a batch in which every scene was refused is an analysis
// failure, not a valid extraction with zero entities.
func TestSemanticEngineRejectsAnAllRejectedBatch(t *testing.T) {
	fixture := strings.ReplaceAll(semanticFixture,
		`"status": "valid", "reason": null`,
		`"status": "rejected", "reason": "ner_model_unavailable"`)
	if fixture == semanticFixture {
		t.Fatal("fixture status replacement did not apply")
	}
	adapter, err := NewSemanticEngineAdapter(executorForSemantic(&semanticRunner{output: []byte(fixture)}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.SemanticBundles(context.Background(), "en", semanticScenes()); !errors.Is(err, ErrSemanticAnalysisRejected) {
		t.Fatalf("error = %v, want ErrSemanticAnalysisRejected", err)
	}
}

func TestSemanticEngineKeepsARejectedSceneVisibleWhenOthersAreValid(t *testing.T) {
	fixture := strings.Replace(semanticFixture,
		`"scene_id": "scene_01", "status": "valid", "reason": null`,
		`"scene_id": "scene_01", "status": "rejected", "reason": "input_invalid"`, 1)
	if fixture == semanticFixture {
		t.Fatal("fixture status replacement did not apply")
	}
	adapter, err := NewSemanticEngineAdapter(executorForSemantic(&semanticRunner{output: []byte(fixture)}))
	if err != nil {
		t.Fatal(err)
	}
	bundles, err := adapter.SemanticBundles(context.Background(), "en", semanticScenes())
	if err != nil {
		t.Fatalf("a partially rejected batch must remain inspectable: %v", err)
	}
	rejected := bundles["scene_01"]
	if rejected == nil || rejected.Status != "rejected" || rejected.Reason != "input_invalid" {
		t.Fatalf("rejected bundle = %+v, want status/reason preserved", rejected)
	}
	if valid := bundles["scene_02"]; valid == nil || valid.Status != "valid" || len(valid.Temporal) != 1 {
		t.Fatalf("valid sibling bundle = %+v, want its normal projection", valid)
	}
}
