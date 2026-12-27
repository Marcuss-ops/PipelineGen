package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestEntityImageFailureReasonDistinguishesDisabledNotExecutedAndProviderEmpty(t *testing.T) {
	entity := scriptpkg.AnnotatedEntity{CanonicalName: "John Gotti", Type: "PERSON"}
	noQuery := scriptpkg.VidRushSegmentResult{SegmentID: "s1"}
	if got := entityImageFailureReason(entity, noQuery); got != "SEARCH_NOT_EXECUTED" {
		t.Fatalf("no-query reason = %q, want SEARCH_NOT_EXECUTED", got)
	}
	disabled := scriptpkg.VidRushSegmentResult{SegmentID: "s1"}
	disabled.Cache.InternetImages = "BYPASSED"
	if got := entityImageFailureReason(entity, disabled); got != "SEARCH_DISABLED" {
		t.Fatalf("disabled-search reason = %q, want SEARCH_DISABLED", got)
	}
	providerEmpty := scriptpkg.VidRushSegmentResult{
		SegmentID: "s1",
		Insights:  scriptpkg.SegmentInsights{ImageQueries: []string{"John Gotti"}},
		Cache:     scriptpkg.SegmentCacheState{InternetImagesProviderSearches: 1},
	}
	if got := entityImageFailureReason(entity, providerEmpty); got != "PROVIDER_EMPTY" {
		t.Fatalf("provider-empty reason = %q, want PROVIDER_EMPTY", got)
	}
}

func TestEntityImageFailureReasonDetectsIdentityMismatch(t *testing.T) {
	entity := scriptpkg.AnnotatedEntity{CanonicalName: "John Gotti", Type: "PERSON"}
	segment := scriptpkg.VidRushSegmentResult{
		SegmentID: "s1",
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{{
			Provider: "internet_images", Entity: "John Doe", Query: "John Doe portrait",
		}}},
		Insights: scriptpkg.SegmentInsights{ImageQueries: []string{"John Gotti"}},
	}
	if got := entityImageFailureReason(entity, segment); got != "IDENTITY_MISMATCH" {
		t.Fatalf("identity-mismatch reason = %q, want IDENTITY_MISMATCH", got)
	}
}
