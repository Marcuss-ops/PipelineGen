package vidrush

import (
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestResolveImageIntentNeverPromotesNERTopersonSurfaceToPortrait(t *testing.T) {
	cases := []struct {
		name         string
		surface      string
		entityType   string
		resolvedType string
		canonicalID  string
		intents      []string
		ids          map[string]string
		names        map[string]string
		wantPurpose  imageIntentPurpose
		wantQuery    string
	}{
		{
			name: "Belén linked person", surface: "Belén Rodríguez", entityType: "PERSON",
			resolvedType: "PERSON",
			ids:          map[string]string{"Belén Rodríguez": "person:belen-rodriguez"},
			names:        map[string]string{"Belén Rodríguez": "Belén Rodríguez"},
			wantPurpose:  imageIntentPortrait, wantQuery: "Belén Rodríguez portrait",
		},
		{
			name: "Stefano linked person", surface: "Stefano De Martino", entityType: "PERSON",
			resolvedType: "PERSON",
			ids:          map[string]string{"Stefano De Martino": "person:stefano-de-martino"},
			names:        map[string]string{"Stefano De Martino": "Stefano De Martino"},
			wantPurpose:  imageIntentPortrait, wantQuery: "Stefano De Martino portrait",
		},
		{
			name: "Domenica In linked work", surface: "Domenica In", entityType: "PERSON",
			resolvedType: "WORK_OF_ART",
			ids:          map[string]string{"Domenica In": "work:domenica-in"},
			names:        map[string]string{"Domenica In": "Domenica In"},
			intents:      []string{"Domenica In studio televisivo"},
			wantPurpose:  imageIntentContextual, wantQuery: "Domenica In studio televisivo",
		},
		{
			name: "L'ambiente di Amici unlinked person", surface: "L'ambiente di Amici", entityType: "PERSON",
			wantPurpose: imageIntentNone,
		},
		{
			name: "Leonardo da Vinci linked person", surface: "Leonardo da Vinci", entityType: "PERSON",
			resolvedType: "PERSON",
			ids:          map[string]string{"Leonardo da Vinci": "person:leonardo-da-vinci"},
			names:        map[string]string{"Leonardo da Vinci": "Leonardo da Vinci"},
			wantPurpose:  imageIntentPortrait, wantQuery: "Leonardo da Vinci portrait",
		},
		{
			name: "Robert De Niro linked person", surface: "Robert De Niro", entityType: "PERSON",
			resolvedType: "PERSON",
			ids:          map[string]string{"Robert De Niro": "person:robert-de-niro"},
			names:        map[string]string{"Robert De Niro": "Robert De Niro"},
			wantPurpose:  imageIntentPortrait, wantQuery: "Robert De Niro portrait",
		},
		{
			name: "Amici linked work", surface: "Amici", entityType: "WORK",
			resolvedType: "WORK_OF_ART",
			ids:          map[string]string{"Amici": "work:amici"},
			intents:      []string{"Amici programma televisivo"},
			wantPurpose:  imageIntentContextual, wantQuery: "Amici programma televisivo",
		},
		{
			name: "Ilary linked mononym", surface: "Ilary", entityType: "PERSON",
			resolvedType: "PERSON",
			ids:          map[string]string{"Ilary": "person:ilary-blasi"},
			names:        map[string]string{"Ilary": "Ilary Blasi"},
			wantPurpose:  imageIntentPortrait, wantQuery: "Ilary Blasi portrait",
		},
		{
			name: "Ilary unlinked mononym", surface: "Ilary", entityType: "PERSON",
			wantPurpose: imageIntentNone,
		},
		{
			name: "Mike Tyson Wikidata person", surface: "Mike Tyson", entityType: "PERSON",
			resolvedType: "PERSON",
			canonicalID:  "wd:Q190926",
			wantPurpose:  imageIntentPortrait, wantQuery: "Mike Tyson portrait",
		},
		{
			name: "Wikidata ID does not override resolved location", surface: "Santiago", entityType: "PERSON",
			resolvedType: "GPE", canonicalID: "wd:Q2887",
			intents:     []string{"Santiago capitale del Cile"},
			wantPurpose: imageIntentContextual, wantQuery: "Santiago capitale del Cile",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{
				ImageEntityCanonicalIDs:   tc.ids,
				ImageEntityCanonicalNames: tc.names,
			}}
			entity := scriptpkg.ExtractedEntity{
				Value: tc.surface, Type: tc.entityType, CanonicalID: tc.canonicalID,
				SearchIntents: tc.intents, EditorialDecision: tc.resolvedType != "",
				EditorialType: tc.resolvedType, VisualAdmission: tc.resolvedType != "",
			}
			got := resolveImageIntent(segment, entity)
			if got.Purpose != tc.wantPurpose {
				t.Fatalf("purpose = %q, want %q (reason %q)", got.Purpose, tc.wantPurpose, got.Reason)
			}
			if tc.wantQuery != "" && got.Query != tc.wantQuery {
				t.Fatalf("query = %q, want %q", got.Query, tc.wantQuery)
			}
			if tc.wantPurpose != imageIntentPortrait && strings.Contains(strings.ToLower(got.Query), "portrait") {
				t.Fatalf("non-portrait intent produced a portrait query %q", got.Query)
			}
		})
	}
}

func TestSceneScopedImageQueriesUseOnlyLinkedPersonPortraits(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{
		Entities: []scriptpkg.ExtractedEntity{
			{Value: "Belén Rodríguez", Type: "PERSON"},
			{Value: "Stefano De Martino", Type: "PERSON"},
			{Value: "Domenica In", Type: "PERSON", SearchIntents: []string{"Domenica In studio televisivo"}},
			{Value: "L'ambiente di Amici", Type: "PERSON"},
		},
		ImageEntityCanonicalIDs: map[string]string{
			"Belén Rodríguez":    "person:belen-rodriguez",
			"Stefano De Martino": "person:stefano-de-martino",
			"Domenica In":        "work:domenica-in",
		},
		ImageEntityCanonicalNames: map[string]string{
			"Belén Rodríguez":    "Belén Rodríguez",
			"Stefano De Martino": "Stefano De Martino",
			"Domenica In":        "Domenica In",
		},
	}}
	got := sceneScopedImageQueriesForTypes(segment, nil)
	want := []string{
		"Belén Rodríguez portrait",
		"Stefano De Martino portrait",
		"Domenica In studio televisivo",
	}
	if len(got) != len(want) {
		t.Fatalf("queries = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("queries = %#v, want %#v", got, want)
		}
	}
	for _, query := range got {
		if strings.Contains(strings.ToLower(query), "ambiente") {
			t.Fatalf("non-person surface leaked a portrait query: %q", query)
		}
		if strings.Contains(strings.ToLower(query), "domenica") && strings.Contains(strings.ToLower(query), "portrait") {
			t.Fatalf("work intent leaked a portrait query: %q", query)
		}
	}
}

func TestWikidataPrefixDoesNotDetermineBindingType(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{Insights: scriptpkg.SegmentInsights{
		ImageEntityCanonicalIDs: map[string]string{"Santiago": "wd:Q2887"},
	}}
	if got := canonicalImageEntityKindForSurface(segment, "Santiago", "", "", false); got != "" {
		t.Fatalf("Wikidata prefix inferred a type: %q", got)
	}
	if got := canonicalImageEntityKindForSurface(segment, "Santiago", "", "PERSON", true); got != "PERSON" {
		t.Fatalf("resolved semantic type = %q, want PERSON", got)
	}
	if got := canonicalImageEntityKindForSurface(segment, "Santiago", "", "LOCATION", true); got != "LOCATION" {
		t.Fatalf("resolved semantic type = %q, want LOCATION", got)
	}
}

func TestProjectEntityImageBindingsRejectsWorkIdentityForPersonCard(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-1", SegmentID: "segment-1", Index: 0,
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "Domenica In", CanonicalName: "Domenica In", Type: "PERSON",
			CanonicalEntityID: "work:domenica-in",
		}}},
	}}}
	segments := []scriptpkg.VidRushSegmentResult{{
		SegmentID: "segment-1", SceneID: "scene-1",
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
			readyEntityImageCandidate("domenica-asset", "Domenica In", "Domenica In"),
		}},
	}}
	got := projectEntityImageBindings(spec, segments, mediadomain.EntityImagePolicy{Enabled: true, EntityTypes: []string{"PERSON"}})
	image := got.Scenes[0].Annotations.PrimaryEntities[0].Image
	if image == nil || image.Status != "not_found" || image.FailureReason != "IDENTITY_TYPE_MISMATCH" {
		t.Fatalf("binding = %+v, want not_found with IDENTITY_TYPE_MISMATCH", image)
	}
}
