package media

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/idempotency"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imagesregistry"
)

// TestIndexRequestEnvelopeParity_SQLiteVsPostgres pins that the two storage
// engines emit the same envelope for the same request. Both builders now call
// internal/kernel/indexevent.Build; this test fails if one engine ever
// reintroduces a local payload map or diverges a field.
func TestIndexRequestEnvelopeParity_SQLiteVsPostgres(t *testing.T) {
	fixed := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	wantKey, err := idempotency.OutboxKey(event.AssetIndexRequested, "youtube", "yt_abc_0_30_v1", "sha256:content")
	if err != nil {
		t.Fatal(err)
	}

	pg := assetIndexRequestedPayload(IndexRequest{
		AssetID:       "yt_abc_0_30_v1",
		Source:        "youtube",
		MediaType:     "video",
		SourceVersion: "sha256:content",
		RequestedAt:   fixed,
	}, "evt-fixed", wantKey)

	_, eventKey, payload, err := imagesregistry.BuildIndexRequestEvent(imagesregistry.IndexRequest{
		AssetID:       "yt_abc_0_30_v1",
		Source:        "youtube",
		MediaType:     "video",
		SourceVersion: "sha256:content",
		RequestedAt:   fixed,
	})
	if err != nil {
		t.Fatalf("sqlite BuildIndexRequestEvent: %v", err)
	}
	var sqlitePayload map[string]any
	if err := json.Unmarshal(payload, &sqlitePayload); err != nil {
		t.Fatalf("decode sqlite payload: %v", err)
	}
	if eventKey != wantKey {
		t.Fatalf("event_key = %q, want %q", eventKey, wantKey)
	}
	for _, field := range []string{
		"schema_version", "asset_id", "operation", "source_version",
		"index_revision", "target_index_version", "requested_vectors",
		"requested_at", "source", "media_type", "embedding_model", "embedding_version",
	} {
		if pg[field] == nil || sqlitePayload[field] == nil {
			t.Fatalf("field %q missing: pg=%v sqlite=%v", field, pg[field], sqlitePayload[field])
		}
		if !jsonEqual(pg[field], sqlitePayload[field]) {
			t.Errorf("field %q drift: pg=%v sqlite=%v", field, pg[field], sqlitePayload[field])
		}
	}
	if sqlitePayload["idempotency_key"] != wantKey {
		t.Errorf("sqlite idempotency_key = %v, want %v", sqlitePayload["idempotency_key"], wantKey)
	}
}

func jsonEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}
