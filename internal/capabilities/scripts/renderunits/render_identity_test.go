package renderunits

import (
	"encoding/json"
	"strings"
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

// SL-14: equal counts are not proof of a complete render set. A duplicated
// receipt for one placement and a missing receipt for another must be named.
func TestAuditRenderReceiptsSeparatesMissingDuplicateAndInvalid(t *testing.T) {
	expected := []LocalizedRenderIdentity{
		LocalizedRenderIdentityForPlacement("c01", "it", "k1", 0, 0, 10_000_000),
		LocalizedRenderIdentityForPlacement("c02", "it", "k2", 0, 0, 10_000_000),
	}
	good := func(id LocalizedRenderIdentity) contract.LocalizedRenderResult {
		return contract.LocalizedRenderResult{
			SceneID: id.SceneID, Language: contract.Language(id.Language), ClipID: id.ClipID,
			PlacementIndex: id.PlacementIndex, SourceInUS: id.SourceInUS, SourceOutUS: id.SourceOutUS,
			AssetID: "asset-" + id.ClipID, SHA256: strings.Repeat("a", 64),
		}
	}
	actual := []contract.LocalizedRenderResult{good(expected[0]), good(expected[0]), good(expected[1])}
	actual[2].SHA256 = "short"
	audit := AuditRenderReceipts(expected, actual)
	if len(audit.Duplicate) != 1 || len(audit.InvalidDigest) != 1 {
		t.Fatalf("audit = %+v, want one duplicate and one invalid digest", audit)
	}
	if audit.Complete() {
		t.Fatal("audit with a duplicate must not be complete")
	}
}

func TestAuditRenderReceiptKeysDurableProjection(t *testing.T) {
	id := LocalizedRenderIdentityForPlacement("c01", "it", "k1", 0, 0, 10_000_000)
	raw, err := json.Marshal(id)
	if err != nil {
		t.Fatal(err)
	}
	receipt := contract.LocalizedRenderResult{
		SceneID: id.SceneID, Language: contract.Language(id.Language), ClipID: id.ClipID,
		PlacementIndex: id.PlacementIndex, SourceInUS: id.SourceInUS, SourceOutUS: id.SourceOutUS,
		AssetID: "asset-k1", SHA256: strings.Repeat("a", 64),
	}
	if got := AuditRenderReceiptKeys([]string{string(raw)}, []contract.LocalizedRenderResult{receipt}); !got.Complete() {
		t.Fatalf("matching durable projection must be complete: %+v", got)
	}
	if got := AuditRenderReceiptKeys([]string{string(raw)}, nil); len(got.Missing) != 1 {
		t.Fatalf("missing receipt = %+v", got)
	}
	receipt.SHA256 = "short"
	if got := AuditRenderReceiptKeys([]string{string(raw)}, []contract.LocalizedRenderResult{receipt}); len(got.InvalidDigest) != 1 {
		t.Fatalf("invalid digest = %+v", got)
	}
	dupes := AuditRenderReceiptKeys([]string{string(raw)}, []contract.LocalizedRenderResult{receipt, receipt})
	if len(dupes.Duplicate) != 1 {
		t.Fatalf("duplicate = %+v", dupes)
	}
}
