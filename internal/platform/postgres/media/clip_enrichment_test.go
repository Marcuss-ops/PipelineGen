package media

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateEnrichClipMetadataRequest(t *testing.T) {
	if err := ValidateEnrichClipMetadataRequest(EnrichClipMetadataRequest{}); err == nil {
		t.Fatal("empty request must fail")
	}
	err := ValidateEnrichClipMetadataRequest(EnrichClipMetadataRequest{
		ClipID:   "yt_x_0_9_v1",
		Metadata: map[string]any{"content_hash": "tamper"},
	})
	if !errors.Is(err, ErrEnrichReservedKey) {
		t.Fatalf("reserved key must fail closed, got %v", err)
	}
	if err := ValidateEnrichClipMetadataRequest(EnrichClipMetadataRequest{
		ClipID:   "yt_x_0_9_v1",
		Metadata: map[string]any{"description": "desc"},
		Tags:     []string{"coscienza"},
	}); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestComputeEnrichmentRevision_Deterministic(t *testing.T) {
	meta := map[string]any{
		"content_hash":            "abc",
		"description":             "In questo video del canale YouTube X ...",
		"topics":                  []any{"coscienza", "ipnosi"},
		"index_revision":          "volatile",
		semanticDocumentHashField: "volatile",
	}
	a := computeEnrichmentRevision("abc", meta, "title desc transcript")
	meta["index_revision"] = "changed"
	meta[semanticDocumentHashField] = "changed"
	b := computeEnrichmentRevision("abc", meta, "title desc transcript")
	if a != b || !strings.HasPrefix(a, "sha") && len(a) != 64 {
		t.Fatalf("revision must ignore volatile keys and stay deterministic: a=%q b=%q", a, b)
	}
	c := computeEnrichmentRevision("abc", meta, "title desc transcript 2")
	if c == a {
		t.Fatal("different search_text must change the revision")
	}
}

func TestValuesEquivalent(t *testing.T) {
	if !valuesEquivalent([]any{"a", "b"}, []string{"a", "b"}) {
		t.Fatal("JSON array vs []string with same content must be equivalent")
	}
	if valuesEquivalent("a", "b") {
		t.Fatal("different scalars must not be equivalent")
	}
}
