package overlayplan

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFilterOverlayNumericFragmentsKeepsStandaloneValues(t *testing.T) {
	text := "On December 16, 2026, 50 Cent listed claims of 15.7 million dollars."
	date, _ := findEntitySpan(text, "December 16, 2026")
	day, _ := findEntitySpan(text, "16")
	year, _ := findEntitySpan(text, "2026")
	number, _ := findEntitySpan(text, "50")
	amount, _ := findEntitySpan(text, "15.7 million dollars")
	annotation := &scriptpkg.SceneAnnotations{SecondaryEntities: []scriptpkg.AnnotatedEntity{
		{CanonicalName: "December 16, 2026", Type: "DATE", Mentions: []scriptpkg.AnnotationSpan{{StartRune: date.StartRune, EndRune: date.EndRune}}},
		{CanonicalName: "16", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{StartRune: day.StartRune, EndRune: day.EndRune}}},
		{CanonicalName: "2026", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{StartRune: year.StartRune, EndRune: year.EndRune}}},
		{CanonicalName: "50", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{StartRune: number.StartRune, EndRune: number.EndRune}}},
		{CanonicalName: "15.7 million dollars", Type: "MONEY", Mentions: []scriptpkg.AnnotationSpan{{StartRune: amount.StartRune, EndRune: amount.EndRune}}},
	}}
	consolidation := &contract.SemanticVisualConsolidation{ProductionCandidates: []contract.SemanticProductionCandidate{{
		Recipe: "entity_card", SceneID: "s1", EntityIDs: []string{"person_03"}, Title: "50 Cent",
	}}}
	got := filterOverlayNumericFragments(annotation, text, consolidation, "s1")
	if len(got.SecondaryEntities) != 2 || got.SecondaryEntities[0].CanonicalName != "December 16, 2026" || got.SecondaryEntities[1].CanonicalName != "15.7 million dollars" {
		t.Fatalf("filtered entities = %+v; want date and independent money value", got.SecondaryEntities)
	}
	if len(annotation.SecondaryEntities) != 5 {
		t.Fatalf("filter mutated source annotations: %+v", annotation.SecondaryEntities)
	}
}
