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
