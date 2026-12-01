package rustexec

import (
	"context"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestSemanticEngineRealBinaryProjectsLinkedEntities(t *testing.T) {
	binary := resolveSemanticEngineBinary()
	if binary == "" {
		t.Skip("semantic-engine release binary not installed; set VELOX_RUST_SEMANTIC_ENGINE_PATH")
	}
	executor := sharedRealSemanticEngineExecutor(binary)
	adapter, err := NewSemanticEngineAdapter(executor)
	if err != nil {
		t.Fatal(err)
	}
	semanticScript, err := adapter.SemanticScript(context.Background(), "it", []scriptgen.SemanticSceneInput{
		{SceneID: "s1", Text: "Nike ha presentato la nuova collezione sportiva. La statua di Nike è esposta al museo."},
		{SceneID: "s2", Text: "L'ESA ha lanciato un nuovo software per l'analisi dei dati."},
	})
	if err != nil {
		t.Fatalf("real semantic-engine v3 batch failed: %v", err)
	}
	bundle := semanticScript.Scenes["s1"]
	if bundle == nil || bundle.SchemaVersion != semanticManifestV3 || strings.TrimSpace(bundle.Analyzers.EntityIndex) == "" {
		t.Fatalf("v3 provenance missing: %+v", bundle)
	}
	var linked bool
	for _, identity := range semanticScript.Identities {
		if identity.CanonicalID != "" && identity.LinkStatus == "linked" && len(identity.SearchIntents) > 0 {
			linked = true
			break
		}
	}
	if !linked {
		t.Fatalf("v3 linked identities missing: %+v", semanticScript.Identities)
	}
}

func TestSemanticEngineRealBinaryKeepsPolishInflectedSurfaceGrounded(t *testing.T) {
	binary := resolveSemanticEngineBinary()
	if binary == "" {
		t.Skip("semantic-engine binary not installed; set VELOX_RUST_SEMANTIC_ENGINE_PATH")
	}
	adapter, err := NewSemanticEngineAdapter(sharedRealSemanticEngineExecutor(binary))
	if err != nil {
		t.Fatal(err)
	}
	text := "Prezydent opowiadał o Krakowie po zakończeniu nagrania."
	semanticScript, err := adapter.SemanticScript(context.Background(), "pl", []scriptgen.SemanticSceneInput{{
		SceneID: "pokoju",
		Text:    text,
	}})
	if err != nil {
		t.Fatalf("Polish inflected identity projection failed: %v", err)
	}
	bundle := semanticScript.Scenes["pokoju"]
	if bundle == nil || len(semanticScript.Identities) == 0 {
		t.Fatalf("expected Polish scene identities, got %+v", bundle)
	}
	var foundInflectedPlace bool
	for _, identity := range semanticScript.Identities {
		for _, mention := range identity.Mentions {
			if mention.Surface == "Krakowie" && mention.Start >= 0 && mention.End <= len(text) && text[mention.Start:mention.End] == mention.Surface {
				foundInflectedPlace = true
			}
		}
	}
	if !foundInflectedPlace {
		t.Fatalf("Polish inflected place surface was not grounded in the source text: %+v", semanticScript.Identities)
	}
}

func TestSemanticEngineRealBinaryAcceptsEmptyEntityProjection(t *testing.T) {
	binary := resolveSemanticEngineBinary()
	if binary == "" {
		t.Skip("semantic-engine binary not installed; set VELOX_RUST_SEMANTIC_ENGINE_PATH")
	}
	adapter, err := NewSemanticEngineAdapter(sharedRealSemanticEngineExecutor(binary))
	if err != nil {
		t.Fatal(err)
	}
	semanticScript, err := adapter.SemanticScript(context.Background(), "pl", []scriptgen.SemanticSceneInput{{
		SceneID: "no-entities",
		Text:    "Proszę zamknąć drzwi w pokoju po zakończeniu nagrania.",
	}})
	if err != nil {
		t.Fatalf("real semantic-engine rejected an empty v3 entity projection: %v", err)
	}
	if semanticScript.Scenes["no-entities"] == nil {
		t.Fatalf("empty-entity scene missing from semantic result: %+v", semanticScript.Scenes)
	}
	if len(semanticScript.Identities) != 0 {
		t.Fatalf("fixture unexpectedly produced identities: %+v", semanticScript.Identities)
	}
}
