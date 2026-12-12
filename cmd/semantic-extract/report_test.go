package main

import (
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

// TestBuildReportCarriesIdentityTypes pins ticket 08: the report must expose the
// linked identity type both per mention and per scene. Without it a reader has
// to re-derive PERSON/GPE from the raw bundle, which is exactly the step the
// benchmark gold labels disagree on.
func TestBuildReportCarriesIdentityTypes(t *testing.T) {
	scenes := []scriptgen.SemanticSceneInput{{SceneID: "scene_001", Text: "Totti gioca a Roma."}}
	bundles := map[string]*scriptgen.SemanticCandidateBundle{
		"scene_001": {
			Status:      "completed",
			IdentityIDs: []string{"id-totti", "id-roma"},
			Entities: []scriptgen.SemanticEntityCandidate{
				{SemanticTextCandidate: scriptgen.SemanticTextCandidate{ID: "entity-1", Text: "Totti", Kind: "person", Start: 0, End: 5}, IdentityID: "id-totti"},
				{SemanticTextCandidate: scriptgen.SemanticTextCandidate{ID: "entity-2", Text: "Roma", Kind: "place", Start: 15, End: 19}, IdentityID: "id-roma"},
			},
		},
	}
	identities := []scriptgen.SemanticIdentity{
		{ID: "id-totti", Kind: "PERSON", CanonicalName: "Francesco Totti", CanonicalSurface: "Totti",
			Mentions: []scriptgen.SemanticIdentityMention{{SceneID: "scene_001", Surface: "Totti", Start: 0, End: 5}}},
		{ID: "id-roma", Kind: "GPE", CanonicalName: "Roma", CanonicalSurface: "Roma",
			Mentions: []scriptgen.SemanticIdentityMention{{SceneID: "scene_001", Surface: "Roma", Start: 15, End: 19}}},
	}

	report := buildReport("in.txt", "analyze_script", "it", "Totti gioca a Roma.", 320, scenes, bundles, identities, nil, nil)

	if report.Input.Mode != "analyze_script" {
		t.Fatalf("input mode = %q, want analyze_script", report.Input.Mode)
	}
	if len(report.Identities) != 2 {
		t.Fatalf("identities = %d, want 2", len(report.Identities))
	}
	if report.Identities[0].Type != "PERSON" || report.Identities[1].Type != "GPE" {
		t.Fatalf("identity types = %q/%q, want PERSON/GPE", report.Identities[0].Type, report.Identities[1].Type)
	}
	scene := report.Scenes[0]
	if len(scene.Identities) != 2 {
		t.Fatalf("scene identities = %d, want 2", len(scene.Identities))
	}
	if scene.Identities[0].Mentions[0].Start != 0 || scene.Identities[0].Mentions[0].End != 5 {
		t.Fatalf("scene mention = %#v, want 0..5", scene.Identities[0].Mentions[0])
	}
	if scene.Entities[0].Type != "PERSON" || scene.Entities[1].Type != "GPE" {
		t.Fatalf("entity types = %q/%q, want PERSON/GPE", scene.Entities[0].Type, scene.Entities[1].Type)
	}
}
