// Package indexevent owns the canonical envelope for the
// asset.index.requested outbox event.
//
// One fact, one owner: both storage engines (SQLite control-plane and
// PostgreSQL media) used to carry their own copy of the payload map and the
// EventKeySuffix logic, and the two copies had already drifted
// (embedding_version and target_index_version differed for the same
// contract). This package is the ONLY builder; the engine adapters keep
// their store-specific enqueue wrapper and call Build().
package indexevent

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/idempotency"
)

// CollectionVersion is the canonical index-schema version stamped in the
// reindex envelope. It mirrors clipindexer.collectionVersion ("v3",
// VECTOR-003) via the parity suite.
const CollectionVersion = "v3"

// OperationUpsert is the canonical operation literal in the envelope.
const OperationUpsert = "UPSERT"

// PayloadMap returns the canonical payload map for an already-derived
// identity (eventID, eventKey). It exists so white-box contract tests can pin
// the envelope shape without a database, and so engine adapters that already
// hold an identity (legacy call sites) still share ONE shape definition.
func PayloadMap(req Request, eventID, eventKey string) map[string]any {
	return map[string]any{
		"schema_version":       event.AssetIndexRequestedV1Schema,
		"event_id":             eventID,
		"asset_id":             req.AssetID,
		"operation":            OperationUpsert,
		"source_version":       req.SourceVersion,
		"index_revision":       req.SourceVersion,
		"target_index_version": CollectionVersion,
		"requested_vectors":    event.AssetIndexRequestedVectorChannels(),
		"requested_at":         req.RequestedAt.UTC().Format(time.RFC3339Nano),
		"idempotency_key":      eventKey,
		"source":               req.Source,
		"media_type":           req.MediaType,
		"embedding_model":      embedding.ModelIDMultilingualE5,
		"embedding_version":    embedding.ModelRevisionMultilingualE5,
	}
}

// Request is the canonical input to Build. It carries only the facts the
// envelope needs; identity (event_id, event_key) is derived here.
type Request struct {
	AssetID        string
	Source         string
	MediaType      string
	SourceVersion  string
	RequestedAt    time.Time
	EventKeySuffix string
	Priority       int
}

// Result is the derived canonical event: a fresh event_id (UUID), the
// provider-scoped idempotency event_key (suffix applied) and the
// pgvector-envelope payload.
type Result struct {
	EventID  string
	EventKey string
	Payload  []byte
}

// Build derives the canonical event identity, idempotency key and payload.
// The payload contract is pinned by request_test.go so a drift like the one
// this package removed cannot be reintroduced silently.
func Build(req Request) (Result, error) {
	if req.AssetID == "" {
		return Result{}, fmt.Errorf("indexevent: asset_id is required")
	}
	if req.SourceVersion == "" {
		return Result{}, fmt.Errorf("indexevent: source_version is required")
	}
	if req.RequestedAt.IsZero() {
		req.RequestedAt = time.Now()
	}

	eventID := uuid.NewString()
	key, err := idempotency.OutboxKey(event.AssetIndexRequested, req.Source, req.AssetID, req.SourceVersion)
	if err != nil {
		return Result{}, fmt.Errorf("indexevent: build event_key: %w", err)
	}
	if suffix := req.EventKeySuffix; suffix != "" {
		key += suffix
	}

	payloadMap := PayloadMap(req, eventID, key)
	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return Result{}, fmt.Errorf("indexevent: build payload: %w", err)
	}
	return Result{EventID: eventID, EventKey: key, Payload: payload}, nil
}
