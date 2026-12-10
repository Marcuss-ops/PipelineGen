// Package detail — materialize_item.go: the shared unit of a batched
// `asset.text.materialize` request.
//
// WHY IT LIVES IN THE KERNEL: the producer is the YouTube extraction
// fan-out (internal/capabilities/youtube/usecase) and the consumer is the
// text-track materializer (internal/capabilities/assets/texttracks). Both
// already depend on detail, and neither should import the other just to
// agree on the shape of one item. Keeping the shape here gives the batch
// payload one owner (godlike/06) without introducing a capability-to-
// capability dependency.
package detail

// MaterializeItem identifies one committed asset whose source text must be
// materialized. SourceTextHash is the hash the persistence layer wrote onto
// the READY source track; the materializer re-reads that row and fails
// closed on a mismatch, so the producer must pass the canonical value.
type MaterializeItem struct {
	AssetID        string `json:"asset_id"`
	SourceLanguage string `json:"source_language"`
	SourceTextHash string `json:"source_text_hash"`
}
