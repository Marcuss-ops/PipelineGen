package overlayplan

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestCanonicalizeDateConceptsKeepsLongestValidContiguousDate(t *testing.T) {
	got := canonicalizeDateConcepts([]scriptpkg.Entity{
		{Type: "DATE", Value: "26 settembre serve"},
		{Type: "DATE", Value: "gennaio 2000 segna quindi"},
		{Type: "DATE", Value: "2000 mostra"},
		{Type: "DATE", Value: "29 febbraio 2023"},
		{Type: "DATE", Value: "29 febbraio 2024"},
	})
	if len(got) != 4 {
		t.Fatalf("date concepts = %+v, want invalid 2023 leap date removed", got)
	}
	want := []string{"26 settembre", "gennaio 2000", "2000", "29 febbraio 2024"}
	for i := range want {
		if got[i].Value != want[i] {
			t.Fatalf("date[%d] = %q, want %q", i, got[i].Value, want[i])
		}
	}
}

func TestCanonicalizeDateConceptsDoesNotInventMissingYearOrMergeEvents(t *testing.T) {
	got := canonicalizeDateConcepts([]scriptpkg.Entity{
		{Type: "DATE", Value: "26 settembre serve"},
		{Type: "DATE", Value: "1992"},
		{Type: "DATE", Value: "1992"},
	})
	if len(got) != 2 || got[0].Value != "26 settembre" || got[1].Value != "1992" {
		t.Fatalf("partial date/year projection = %+v", got)
	}
}
