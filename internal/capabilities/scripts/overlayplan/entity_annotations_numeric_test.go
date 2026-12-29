package overlayplan

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestAppendGroundedNumberEntitiesIncludesItalianMetrics(t *testing.T) {
	text := "45 milioni di euro, 12.500 spettatori, 786 presenze, 307 gol e 84 per cento."
	ann := &scriptpkg.SceneAnnotations{}
	appendGroundedNumberEntities(ann, text)
	if got, want := len(ann.SecondaryEntities), 5; got != want {
		t.Fatalf("grounded entities = %d, want %d: %#v", got, want, ann.SecondaryEntities)
	}
	want := []string{"45 milioni di euro", "12.500 spettatori", "786 presenze", "307 gol", "84 per cento"}
	for i, value := range want {
		entity := ann.SecondaryEntities[i]
		if entity.Text != value || len(entity.Mentions) != 1 {
			t.Errorf("entity[%d] = %#v, want %q with one grounded span", i, entity, value)
			continue
		}
		span := entity.Mentions[0]
		if got := []rune(text)[span.StartRune:span.EndRune]; string(got) != value {
			t.Errorf("entity[%d] span = %q, want %q", i, string(got), value)
		}
	}
}

func TestEntitySourcesDropNumericFragmentsInsideDateButDoNotInventPerson(t *testing.T) {
	text := "On December 16, 2026, 50 Cent posted the clip."
	date, _ := findEntitySpan(text, "December 16, 2026")
	day, _ := findEntitySpan(text, "16")
	year, _ := findEntitySpan(text, "2026")
	number, _ := findEntitySpan(text, "50")
	ann := &scriptpkg.SceneAnnotations{SecondaryEntities: []scriptpkg.AnnotatedEntity{
		{CanonicalName: "December 16, 2026", Type: "DATE", Mentions: []scriptpkg.AnnotationSpan{{Text: date.Text, StartRune: date.StartRune, EndRune: date.EndRune}}},
		{CanonicalName: "16", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{Text: day.Text, StartRune: day.StartRune, EndRune: day.EndRune}}},
		{CanonicalName: "2026", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{Text: year.Text, StartRune: year.StartRune, EndRune: year.EndRune}}},
		{CanonicalName: "50", Type: "NUMBER", Mentions: []scriptpkg.AnnotationSpan{{Text: number.Text, StartRune: number.StartRune, EndRune: number.EndRune}}},
	}}
	sources := EntitySourcesFromAnnotations(ann, text)
	if len(sources) != 2 || sources[0].Name != "December 16, 2026" || sources[1].Name != "50" {
		t.Fatalf("date fragments must be removed while preserving unrelated number: %+v", sources)
	}
	sources = dropNumericFragmentsOverlappingEntities(sources)
	if len(sources) != 2 || sources[1].Name != "50" || sources[1].Type != "NUMBER" {
		t.Fatalf("unconfirmed semantic identity must not become a PERSON timeline source: %+v", sources)
	}
}
