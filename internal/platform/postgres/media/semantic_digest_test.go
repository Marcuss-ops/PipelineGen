package media

import "testing"

func TestSemanticDocumentHashIgnoresOperationalFields(t *testing.T) {
	// Operational fields (folder, path, timestamps) are not parameters: the
	// same document inputs always produce the same digest, no matter which
	// row columns changed around them.
	first := ComputeSemanticDocumentHash("search text", "Title", "intfloat/multilingual-e5-base", "rev-1")
	second := ComputeSemanticDocumentHash("search text", "Title", "intfloat/multilingual-e5-base", "rev-1")
	if first != second {
		t.Fatalf("same document inputs produced %q and %q", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("digest = %q, want 64 hex chars", first)
	}
}

func TestSemanticDocumentHashChangesWithDocument(t *testing.T) {
	base := ComputeSemanticDocumentHash("search text", "Title", "model", "rev")
	cases := []struct {
		name                              string
		searchText, title, model, version string
	}{
		{"search_text", "different text", "Title", "model", "rev"},
		{"title", "search text", "Different title", "model", "rev"},
		{"embedding_model", "search text", "Title", "other-model", "rev"},
		{"embedding_version", "search text", "Title", "model", "rev-2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeSemanticDocumentHash(tc.searchText, tc.title, tc.model, tc.version)
			if got == base {
				t.Fatalf("changing %s did not change the digest", tc.name)
			}
		})
	}
}

// A normalization/re-upload changes the bytes but not the embedding document.
// No event is emitted, so the freshness stamp must move in the same commit
// (ticket 2026-12-11-saucedat-stock/06).
func TestByteIdentityRealignmentMatrix(t *testing.T) {
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const other = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	cases := []struct {
		name                string
		prevHash, prevState string
		newHash             string
		indexRequested      bool
		want                bool
	}{
		{"same bytes, indexed", hash, "INDEXED", hash, false, false},
		{"new bytes, indexed, no event", hash, "INDEXED", other, false, true},
		{"new bytes, pending (event emitted)", hash, "PENDING", other, true, false},
		{"new bytes, failed (event emitted)", hash, "FAILED", other, true, false},
		{"new bytes, no previous stamp", "", "INDEXED", other, false, false},
		{"no bytes", hash, "INDEXED", "", false, false},
		{"unchanged empty", "", "INDEXED", "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := byteIdentityRealignment(tc.prevHash, tc.newHash, tc.prevState, tc.indexRequested); got != tc.want {
				t.Fatalf("byteIdentityRealignment(%q, %q, %q, %v) = %v, want %v",
					tc.prevHash, tc.newHash, tc.prevState, tc.indexRequested, got, tc.want)
			}
		})
	}
}

func TestSemanticIndexRequestedMatrix(t *testing.T) {
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const other = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	cases := []struct {
		name                string
		prevHash, prevState string
		newHash             string
		want                bool
	}{
		{"first index (no previous row)", "", "", hash, true},
		{"same document, already indexed", hash, "INDEXED", hash, false},
		{"same document, pending", hash, "PENDING", hash, true},
		{"same document, failed recovery", hash, "FAILED", hash, true},
		{"changed document, indexed", hash, "INDEXED", other, true},
		{"changed document, pending", hash, "PENDING", other, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := semanticIndexRequested(tc.prevHash, tc.prevState, tc.newHash); got != tc.want {
				t.Fatalf("semanticIndexRequested(%q, %q, %q) = %v, want %v", tc.prevHash, tc.prevState, tc.newHash, got, tc.want)
			}
		})
	}
}
