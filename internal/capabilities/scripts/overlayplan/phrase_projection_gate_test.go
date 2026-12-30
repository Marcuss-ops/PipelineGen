package overlayplan

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phrases"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type editorialStubSelector struct{}

func (editorialStubSelector) SelectPhrases(_ context.Context, _ phrases.PhraseSelectionRequest) ([]phrases.SelectedPhrase, error) {
	return []phrases.SelectedPhrase{
		{Text: "Non dobbiamo inventare la cerimonia."},
		{Text: "Maria De Filippi ha ricordato il suo passato."},
	}, nil
}

func TestSupplementSourceImportantPhrasesRejectsEditorialSurfaces(t *testing.T) {
	text := "Non dobbiamo inventare la cerimonia. Maria De Filippi ha ricordato il suo passato."
	ann := &scriptpkg.SceneAnnotations{ImportantPhrases: []scriptpkg.AnnotationSpan{
		{Text: "Non dobbiamo inventare la cerimonia."},
	}}
	if err := SupplementSourceImportantPhrases(context.Background(), editorialStubSelector{}, ann, text, "it", 4, nil); err != nil {
		t.Fatal(err)
	}
	for _, phrase := range ann.ImportantPhrases {
		if strings.HasPrefix(strings.ToLower(phrase.Text), "non dobbiamo") {
			t.Fatalf("editorial instruction reached the visible plan: %+v", ann.ImportantPhrases)
		}
		if phrase.Purpose == "" {
			t.Fatalf("admitted phrase lost its typed purpose: %+v", phrase)
		}
	}
	if len(ann.ImportantPhrases) == 0 {
		t.Fatal("narrative phrase must survive the gate")
	}
}
