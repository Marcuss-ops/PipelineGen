package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestEntityImageSearchQueryExpandsAmbiguousSingleTokenPerson(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{
		Entities: []scriptpkg.ExtractedEntity{
			{Value: "Natalia Augias", Type: "PERSON"},
			{Value: "Corrado Augias", Type: "PERSON"},
		},
	}}
	entity := scriptpkg.AnnotatedEntity{Text: "Natalia", CanonicalName: "Natalia", Type: "PERSON"}
	if got := entityImageSearchQuery(entity, segment); got != "Natalia Augias" {
		t.Fatalf("query = %q, want the full contextual person name", got)
	}
}

func TestEntityImageSearchQueryRefusesUnresolvedSingleTokenPerson(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{
		Entities: []scriptpkg.ExtractedEntity{{Value: "Corrado Augias", Type: "PERSON"}},
	}}
	entity := scriptpkg.AnnotatedEntity{Text: "Natalia", CanonicalName: "Natalia", Type: "PERSON"}
	if got := entityImageSearchQuery(entity, segment); got != "" {
		t.Fatalf("query = %q, want empty so an omonym is never bound", got)
	}
}

func TestEntityImageSearchQueryKeepsExternallyLinkedOrMultiTokenPerson(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{}
	linked := scriptpkg.AnnotatedEntity{Text: "Natalia", CanonicalName: "Natalia", Type: "PERSON", CanonicalEntityID: "wd:Q123"}
	if got := entityImageSearchQuery(linked, segment); got != "Natalia" {
		t.Fatalf("linked query = %q, want Natalia", got)
	}
	multi := scriptpkg.AnnotatedEntity{Text: "Corrado Augias", CanonicalName: "Corrado Augias", Type: "PERSON"}
	if got := entityImageSearchQuery(multi, segment); got != "Corrado Augias" {
		t.Fatalf("multi-token query = %q, want unchanged", got)
	}
}

func TestEntityImageSearchQueryDoesNotTrustLocalSingleTokenID(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{}
	local := scriptpkg.AnnotatedEntity{Text: "Ilary", CanonicalName: "Ilary", Type: "PERSON", CanonicalEntityID: "local:abc:person_03"}
	if got := entityImageSearchQuery(local, segment, "Ilary Blasi"); got != "Ilary Blasi" {
		t.Fatalf("script-wide alias query = %q, want canonical full name", got)
	}
	if got := entityImageSearchQuery(local, segment); got != "" {
		t.Fatalf("unresolved local alias query = %q, want no query", got)
	}
}

func TestHydrateScriptWidePersonAliasHandlesMultiTokenSurface(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-1",
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Type: "PERSON", Text: "Al Bano", CanonicalName: "Al Bano", CanonicalEntityID: "person:al-bano",
		}}},
	}}}
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{Entities: []scriptpkg.ExtractedEntity{{
		Type: "PERSON", Value: "Al Bano", CanonicalID: "local:person:al-bano",
	}}}}
	hydrateScriptWidePersonAliases(spec, &segment)
	if got := segment.Insights.Entities[0].CanonicalID; got != "person:al-bano" {
		t.Fatalf("multi-token canonical id = %q, want person:al-bano", got)
	}
	if got := segment.Insights.ImageEntityCanonicalIDs["Al Bano"]; got != "person:al-bano" {
		t.Fatalf("multi-token alias id = %q, want person:al-bano", got)
	}
}

func TestCanonicalizeScriptPersonAliasUpgradesMultiTokenName(t *testing.T) {
	entity := scriptpkg.AnnotatedEntity{
		Type: "PERSON", Text: "Romina Power", CanonicalName: "Romina Power",
		CanonicalEntityID: "local:person:romina-power",
	}
	canonicalizeScriptPersonAlias(&entity, []string{"Romina Power"})
	if entity.CanonicalEntityID != "person:romina-power" {
		t.Fatalf("canonical id = %q, want person:romina-power", entity.CanonicalEntityID)
	}
}

func TestCanonicalizeScriptPersonAliasKeepsExplicitlyUnlinkedEntityLocal(t *testing.T) {
	entity := scriptpkg.AnnotatedEntity{
		Type: "PERSON", Text: "Stefano De Martino", CanonicalName: "Stefano De Martino",
		CanonicalEntityID: "local:person:stefano-de-martino", LinkStatus: "unlinked",
	}
	canonicalizeScriptPersonAlias(&entity, []string{"Stefano De Martino"})
	if entity.CanonicalEntityID != "local:person:stefano-de-martino" {
		t.Fatalf("unlinked canonical id = %q, want local id", entity.CanonicalEntityID)
	}
}

func TestGlobalPersonCanonicalIDPreservesDocumentLocalIdentity(t *testing.T) {
	if got := scriptpkg.GlobalPersonCanonicalID("local:person:al-bano"); got != "local:person:al-bano" {
		t.Fatalf("local id = %q, want it preserved", got)
	}
	if got := scriptpkg.GlobalPersonCanonicalID("local:fingerprint:person_01"); got != "local:fingerprint:person_01" {
		t.Fatalf("scene-local object id must stay untouched, got %q", got)
	}
	if got := scriptpkg.GlobalPersonCanonicalID("person:al-bano"); got != "person:al-bano" {
		t.Fatalf("already-global id changed to %q", got)
	}
}

func TestHydrateScriptWidePersonAliasUsesUniqueFullNameAcrossScenes(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-1",
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Type: "PERSON", Text: "Ilary Blasi", CanonicalName: "Ilary Blasi", CanonicalEntityID: "person:ilary-blasi",
		}}},
	}}}
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{Entities: []scriptpkg.ExtractedEntity{{
		Type: "PERSON", Value: "Ilary", CanonicalID: "local:scene:person_03",
	}}}}
	hydrateScriptWidePersonAliases(spec, &segment)
	if got := segment.Insights.ImageEntityCanonicalNames["Ilary"]; got != "Ilary Blasi" {
		t.Fatalf("canonical alias = %q, want Ilary Blasi", got)
	}
	if got := segment.Insights.ImageEntityCanonicalIDs["Ilary"]; got != "person:ilary-blasi" {
		t.Fatalf("canonical alias id = %q, want person:ilary-blasi", got)
	}
}

func TestHydrateScriptWidePersonAliasesRejectsUnlinkedNERTitle(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-title",
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Type: "PERSON", Text: "Domenica In", CanonicalName: "Domenica In", CanonicalEntityID: "local:script:person_01",
		}}},
	}}}
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{Entities: []scriptpkg.ExtractedEntity{{
		Type: "PERSON", Value: "Domenica In", CanonicalID: "local:person:domenica-in", LinkStatus: "unlinked", SearchIntents: []string{"Domenica In"},
	}}}}
	hydrateScriptWidePersonAliases(spec, &segment)
	if _, ok := segment.Insights.ImageEntityCanonicalIDs["Domenica In"]; ok {
		t.Fatal("unlinked NER title was promoted into a person identity")
	}
	if intent := resolveImageIntent(segment, segment.Insights.Entities[0]); intent.Purpose == imageIntentPortrait {
		t.Fatalf("unlinked NER title became a portrait intent: %+v", intent)
	}
	if got := canonicalImageSearchEntityID(segment, "Domenica In"); got != "local:person:domenica-in" {
		t.Fatalf("unlinked NER title catalog id = %q, want document-scoped id", got)
	}
}
