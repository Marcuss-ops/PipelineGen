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
