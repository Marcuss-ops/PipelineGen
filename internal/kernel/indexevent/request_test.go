package indexevent

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
)

func TestBuildPayloadContract(t *testing.T) {
	fixed := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	out, err := Build(Request{
		AssetID:       "asset-1",
		Source:        "youtube",
		MediaType:     "video",
		SourceVersion: "v7",
		RequestedAt:   fixed,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if out.EventID == "" || out.EventKey == "" {
		t.Fatalf("empty identity: %+v", out)
	}

	var m map[string]any
	if err := json.Unmarshal(out.Payload, &m); err != nil {
		t.Fatalf("payload not JSON: %v", err)
	}
	for _, k := range []string{
		"schema_version", "event_id", "asset_id", "operation",
		"source_version", "index_revision", "target_index_version",
		"requested_vectors", "requested_at", "idempotency_key",
		"source", "media_type", "embedding_model", "embedding_version",
	} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing field %q in payload", k)
		}
	}
	if m["embedding_model"] != embedding.ModelIDMultilingualE5 {
		t.Fatalf("embedding_model = %v", m["embedding_model"])
	}
	// The drift this package removed: SQLite stamped the model id (not the
	// revision) into embedding_version. Pin the revision.
	if m["embedding_version"] != embedding.ModelRevisionMultilingualE5 {
		t.Fatalf("embedding_version = %v, want %v", m["embedding_version"], embedding.ModelRevisionMultilingualE5)
	}
	if m["embedding_version"] == m["embedding_model"] {
		t.Fatalf("embedding_version must be the revision, not the model id")
	}
	if m["target_index_version"] != CollectionVersion {
		t.Fatalf("target_index_version = %v, want %v", m["target_index_version"], CollectionVersion)
	}
	if m["operation"] != OperationUpsert {
		t.Fatalf("operation = %v", m["operation"])
	}
	if m["idempotency_key"] != out.EventKey {
		t.Fatalf("payload idempotency_key %v != event_key %v", m["idempotency_key"], out.EventKey)
	}
}

func TestBuildEventKeySuffixAppliedToPayload(t *testing.T) {
	fixed := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	req := Request{AssetID: "a", Source: "youtube", SourceVersion: "v1", RequestedAt: fixed}
	base, err := Build(req)
	if err != nil {
		t.Fatal(err)
	}
	req.EventKeySuffix = ":reindex"
	suffixed, err := Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if suffixed.EventKey == base.EventKey {
		t.Fatalf("suffix did not change event key: %s", suffixed.EventKey)
	}
	if suffixed.EventKey != base.EventKey+":reindex" {
		t.Fatalf("suffix key = %s want %s", suffixed.EventKey, base.EventKey+":reindex")
	}
	var m map[string]any
	if err := json.Unmarshal(suffixed.Payload, &m); err != nil {
		t.Fatal(err)
	}
	if m["idempotency_key"] != suffixed.EventKey {
		t.Fatalf("payload idempotency_key = %v want %v", m["idempotency_key"], suffixed.EventKey)
	}
}

func TestBuildValidation(t *testing.T) {
	if _, err := Build(Request{SourceVersion: "v1"}); err == nil {
		t.Fatal("empty asset_id must fail")
	}
	if _, err := Build(Request{AssetID: "a"}); err == nil {
		t.Fatal("empty source_version must fail")
	}
}
