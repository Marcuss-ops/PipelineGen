package renderunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestLocalizedRenderIdentityIncludesPlacementWindowAndLanguage(t *testing.T) {
	renders := []contract.LocalizedRenderResult{
		{SceneID: "intro", Language: "it", ClipID: "stock-a", PlacementIndex: 0, SourceInUS: 0, SourceOutUS: 2_000_000, SHA256: "first"},
		{SceneID: "intro", Language: "IT", ClipID: "stock-a", PlacementIndex: 1, SourceInUS: 2_000_000, SourceOutUS: 4_000_000, SHA256: "second"},
	}
	got := DedupeLocalizedRenders(renders)
	if len(got) != 2 {
		t.Fatalf("deduped renders=%+v; want both placements", got)
	}
	failures := []contract.LocalizedRenderFailure{{
		SceneID: "intro", Language: "it", ClipID: "stock-a", PlacementIndex: 1,
		SourceInUS: 2_000_000, SourceOutUS: 4_000_000, ErrorCode: "GPU_FAILED",
	}}
	if gotFailures := PruneCertifiedRenderFailures(got[:1], failures); len(gotFailures) != 1 {
		t.Fatalf("failure for second placement pruned by first: %+v", gotFailures)
	}
	if gotFailures := PruneCertifiedRenderFailures(got, failures); len(gotFailures) != 0 {
		t.Fatalf("failure survived exact successful placement: %+v", gotFailures)
	}
}

func TestLocalizedRenderIdentityDistinguishesOneMicrosecond(t *testing.T) {
	a := LocalizedRenderIdentity{SceneID: "s", Language: "it", ClipID: "c", PlacementIndex: 0, SourceInUS: 10, SourceOutUS: 20}
	b := a
	b.SourceInUS = 11
	if a == b {
		t.Fatal("identities differing by one microsecond compared equal")
	}
}

func TestResolveOutputLanguageUsesTargetBeforeCandidates(t *testing.T) {
	got, err := ResolveOutputLanguage(" IT ", "en", []contract.Language{"en"})
	if err != nil || got != "IT" {
		t.Fatalf("resolved=%q err=%v; explicit target must win before target render exists", got, err)
	}
}

func TestResolveOutputLanguageRejectsAmbiguousCandidatesStably(t *testing.T) {
	_, firstErr := ResolveOutputLanguage("", "", []contract.Language{"fr", "it"})
	_, secondErr := ResolveOutputLanguage("", "", []contract.Language{"it", "fr"})
	if firstErr == nil || secondErr == nil || firstErr.Error() != secondErr.Error() || firstErr.Error() != "output language is ambiguous: no target or source language and candidates are fr, it" {
		t.Fatalf("first=%v second=%v", firstErr, secondErr)
	}
}

func TestResolveOutputLanguageNormalizesDuplicateCandidatesDeterministically(t *testing.T) {
	first, firstErr := ResolveOutputLanguage("", "", []contract.Language{"it", "IT"})
	second, secondErr := ResolveOutputLanguage("", "", []contract.Language{"IT", "it"})
	if firstErr != nil || secondErr != nil || first != "IT" || second != first {
		t.Fatalf("first=%q (%v), second=%q (%v); duplicate normalized candidates must resolve stably", first, firstErr, second, secondErr)
	}
}
