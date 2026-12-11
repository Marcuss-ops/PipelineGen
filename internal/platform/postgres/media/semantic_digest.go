package media

// semantic_digest.go owns the question "would re-embedding this row produce
// the same document vector?". The digest covers ONLY inputs that enter the
// embedding document: the search text, the searchable title, the embedding
// model identity and the composition version. Folder ids, Drive paths,
// updated_at and other operational columns are deliberately absent, so a
// folder move or a no-op metadata republication cannot request a re-index.
//
// The database remains the authority: a digest match only suppresses the
// outbox request; a row that is not INDEXED is always re-requested, which is
// what keeps the initial commit and a failed enrichment recoverable.

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// semanticHashSchemaVersion is part of the digest input: changing the
// composition of search_text must invalidate every stored digest instead of
// silently reusing a vector produced by the old document.
const semanticHashSchemaVersion = "v1"

// semanticIndexedState is the terminal index state. A row in any other state
// is not searchable yet and must always be (re)requested.
const semanticIndexedState = "INDEXED"

// ComputeSemanticDocumentHash returns the canonical SHA-256 of the exact
// document inputs. extra carries additional parts that are part of the
// document for a specific writer (for example an index revision that folds a
// text-track change); callers that do not need it pass none.
func ComputeSemanticDocumentHash(searchText, title, embeddingModel, embeddingModelVersion string, extra ...string) string {
	parts := make([]string, 0, 5+len(extra))
	parts = append(parts,
		semanticHashSchemaVersion,
		strings.TrimSpace(searchText),
		strings.TrimSpace(title),
		strings.TrimSpace(embeddingModel),
		strings.TrimSpace(embeddingModelVersion),
	)
	for _, part := range extra {
		parts = append(parts, strings.TrimSpace(part))
	}
	return digest.Fingerprint(parts...)
}

// semanticIndexRequested reports whether a write must enqueue
// asset.index.requested. A changed digest is a change in the embedder input;
// an unchanged digest on a non-INDEXED row is still a recovery (first index or
// an enrichment that failed before the vector was written).
func semanticIndexRequested(prevHash, prevState, newHash string) bool {
	if !strings.EqualFold(strings.TrimSpace(prevState), semanticIndexedState) {
		return true
	}
	return strings.TrimSpace(prevHash) != strings.TrimSpace(newHash)
}

// byteIdentityRealignment reports whether the freshness stamp must follow a
// byte change that leaves the embedding document untouched. The stamp is the
// proof the current vector covers this row, so it moves in the same commit as
// content_hash; no index event (and no re-embedding) is emitted.
func byteIdentityRealignment(prevContentHash, newContentHash, prevIndexState string, indexRequested bool) bool {
	if indexRequested {
		// The outbox worker's fence will write the stamp when it indexes.
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(prevIndexState), semanticIndexedState) {
		return false
	}
	prev := strings.TrimSpace(prevContentHash)
	next := strings.TrimSpace(newContentHash)
	return prev != "" && next != "" && prev != next
}

// semanticDocumentHashField is the metadata_json key, referenced through the
// single mediaregistry owner so a rename has one edit site.
const semanticDocumentHashField = mediaregistry.SemanticDocumentHashField
