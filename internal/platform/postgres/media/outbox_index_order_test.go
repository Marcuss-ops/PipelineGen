package media

import (
	"strings"
	"testing"
)

// The commit writes metadata.enrich.requested and asset.index.requested in one
// transaction. Without the claim predicate the index can be processed first,
// embedding the raw text and letting the delivery barrier observe INDEXED while
// enrichment is still running. The predicate must:
//   - apply only to asset.index.requested (every other event is unaffected);
//   - look at the SAME aggregate;
//   - treat pending AND processing enrichment as "not ready yet";
//   - NOT treat dead_letter as blocking (a failed enrichment must not make a
//     clip permanently unsearchable).
func TestOutboxIndexWaitsForEnrichmentPredicate(t *testing.T) {
	predicate := outboxIndexWaitsForEnrichment
	if !strings.Contains(predicate, "event_type <> 'asset.index.requested'") {
		t.Fatal("predicate must exempt every non-index event")
	}
	if !strings.Contains(predicate, "enrich.aggregate_id = outbox_events.aggregate_id") {
		t.Fatal("predicate must be scoped to the same aggregate")
	}
	if !strings.Contains(predicate, "enrich.event_type = 'metadata.enrich.requested'") {
		t.Fatalf("predicate must look at the enrichment event: %s", predicate)
	}
	if !strings.Contains(predicate, "enrich.status IN ('pending', 'processing')") {
		t.Fatalf("only pending/processing enrichment may block the index: %s", predicate)
	}
	if strings.Contains(predicate, "dead_letter") {
		t.Fatal("dead_letter must not block indexing")
	}
	if !strings.Contains(predicate, "NOT EXISTS") {
		t.Fatal("predicate must be a NOT EXISTS gate")
	}
}
