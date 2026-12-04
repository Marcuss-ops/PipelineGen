package gencore

import "testing"

// TestRepeatedIncipitIndexesFlagsTheLaterScene pins tickets 20/21: a scene that
// opens with the previous scene's exact incipit restated a fact instead of
// advancing the story. The LATER scene is the one flagged so the already-valid
// earlier text stays frozen.
func TestRepeatedIncipitIndexesFlagsTheLaterScene(t *testing.T) {
	texts := []string{
		"Nel mille novecento ottantanove la Commissione aprì il caso di Palermo.",
		"Nel mille novecento ottantanove la Commissione chiuse il caso di Palermo.",
		"Un testimone raccontò un episodio completamente diverso.",
	}
	got := repeatedIncipitIndexes(texts)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("repeatedIncipitIndexes = %v, want [1]", got)
	}
}

// TestRepeatedIncipitIndexesIgnoresCaseAndPunctuation certifies the normalization
// the guard relies on: a model that only changes capitalization or a comma must
// not slip past the check.
func TestRepeatedIncipitIndexesIgnoresCaseAndPunctuation(t *testing.T) {
	texts := []string{
		"«Nel 1989, la Commissione aprì il caso» raccontò il pentito.",
		"nel 1989 la commissione aprì il caso, per sempre.",
	}
	if got := repeatedIncipitIndexes(texts); len(got) != 1 || got[0] != 1 {
		t.Fatalf("repeatedIncipitIndexes = %v, want the second scene flagged", got)
	}
}

// TestRepeatedIncipitIndexesLeavesDistinctOpeningsAlone pins the negative case:
// a normal script with different openers must never be rejected.
func TestRepeatedIncipitIndexesLeavesDistinctOpeningsAlone(t *testing.T) {
	texts := []string{
		"La prima inchiesta partì da una borsa rubata.",
		"La seconda inchiesta partì da una borsa rubata.",
		"Poi arrivò il pentito che cambiò tutto.",
	}
	if got := repeatedIncipitIndexes(texts); len(got) != 0 {
		t.Fatalf("repeatedIncipitIndexes = %v, want no findings", got)
	}
}

// TestRepeatedIncipitIndexesIgnoresFullyDuplicatedTexts pins the classification
// boundary: verbatim duplication is a different defect (owned by the evidence
// and budget gates), not an incipit repetition.
func TestRepeatedIncipitIndexesIgnoresFullyDuplicatedTexts(t *testing.T) {
	text := "La Commissione aprì il caso dopo la confessione del pentito."
	if got := repeatedIncipitIndexes([]string{text, text}); len(got) != 0 {
		t.Fatalf("repeatedIncipitIndexes on identical texts = %v, want none", got)
	}
}
