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

func TestHydrateScriptWidePersonAliasUsesUniqueFullNameAcrossScenes(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-1",
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Type: "PERSON", Text: "Ilary Blasi", CanonicalName: "Ilary Blasi", CanonicalEntityID: "local:script:person_02",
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
