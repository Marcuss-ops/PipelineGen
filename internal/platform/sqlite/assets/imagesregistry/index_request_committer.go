package imagesregistry

import (
	"context"
	"fmt"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/indexevent"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
	"github.com/Marcuss-ops/PipelineGen/pkg/sqlport"
)

const indexRequestOperationUpsert = "UPSERT"

// IndexRequestOutbox is the narrow outbox write surface used by the canonical
// asset committer. Production uses *outboxevents.Repository; tests may provide
// a structural fake.
type IndexRequestOutbox interface {
	Enqueue(ctx context.Context, tx sqlport.Tx, eventType, aggregateID, aggregateType, payloadJSON, eventKey string) (*outboxevents.EnqueueResult, error)
}

// priorityIndexRequestOutbox is the OPTIONAL priority-aware extension of
// IndexRequestOutbox. Production *outboxevents.Repository implements it
// (EnqueueWithPriority, migration 186); test fakes that only implement
// Enqueue keep working — CommitIndexRequestTx falls back to Enqueue when
// the optional method is absent. A script-required index request therefore
// jumps the outbox queue only when the backing repository supports
// priorities, never by silently dropping the event.
type priorityIndexRequestOutbox interface {
	EnqueueWithPriority(ctx context.Context, tx sqlport.Tx, eventType, aggregateID, aggregateType, payloadJSON, eventKey string, priority int) (*outboxevents.EnqueueResult, error)
}

// IndexRequest describes one canonical indexing request emitted after the
// corresponding media_assets write has succeeded in the same transaction.
type IndexRequest struct {
	AssetID       string
	Source        string
	MediaType     string
	SourceVersion string
	RequestedAt   time.Time
	// Source and embedding metadata are always part of the canonical
	// envelope; producers cannot select a second event shape.
	// EventKeySuffix differentiates deterministic reindex requests that
	// share the same asset source_version but represent a changed
	// projection input, such as a repaired Drive location. It is appended
	// only to the idempotency key; source_version remains the canonical
	// asset fingerprint used by the supersede gate.
	EventKeySuffix string
	// Priority is the outbox scheduling priority (migration 186). 0 means
	// "use the default normal priority" (PriorityNormal). Producers whose
	// assets unblock script generation (stock pipeline finalizer) set
	// outboxevents.PriorityHigh so ClaimNext picks them before a
	// bulk-folder-sync backlog. Requires the backing repository to
	// implement EnqueueWithPriority; otherwise the request is enqueued at
	// the default priority (never dropped).
	Priority int
}

// IndexRequestCommitResult reports the durable outbox write performed by
// CommitIndexRequestTx.
type IndexRequestCommitResult struct {
	EventID        string
	EventKey       string
	Inserted       bool
	ExistingStatus string
}

// BuildIndexRequestEvent derives the canonical index-request event identity:
// a fresh event_id (UUID), the provider-scoped idempotency event_key, and the
// pgvector-envelope payload. It delegates to internal/kernel/indexevent, the
// ONE owner of the envelope shape: this file used to carry its own payload
// map, which had drifted (embedding_version carried the model id instead of
// the revision, target_index_version was a local literal).
func BuildIndexRequestEvent(req IndexRequest) (eventID, eventKey string, payload []byte, err error) {
	built, err := indexevent.Build(indexevent.Request{
		AssetID:        req.AssetID,
		Source:         req.Source,
		MediaType:      req.MediaType,
		SourceVersion:  req.SourceVersion,
		RequestedAt:    req.RequestedAt,
		EventKeySuffix: req.EventKeySuffix,
		Priority:       req.Priority,
	})
	if err != nil {
		return "", "", nil, fmt.Errorf("asset committer: %w", err)
	}
	return built.EventID, built.EventKey, built.Payload, nil
}

// CommitIndexRequestTx is the sole production emitter for the canonical
// index-request event. Callers must first persist or update media_assets in tx;
// this function then builds the canonical envelope and inserts the outbox row
// using that same caller-owned transaction.
func CommitIndexRequestTx(
	ctx context.Context,
	tx sqlport.Tx,
	box IndexRequestOutbox,
	req IndexRequest,
) (IndexRequestCommitResult, error) {
	if tx == nil {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request tx is required")
	}
	if box == nil {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request outbox is required")
	}
	if req.AssetID == "" {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request asset_id is required")
	}
	if req.SourceVersion == "" {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request source_version is required")
	}
	if req.RequestedAt.IsZero() {
		req.RequestedAt = time.Now()
	}

	eventID, eventKey, payload, err := BuildIndexRequestEvent(req)
	if err != nil {
		return IndexRequestCommitResult{}, err
	}
	// Prefer the priority-aware enqueue when the producer requested a
	// non-default priority AND the backing repository supports it.
	// Fallback to plain Enqueue keeps structural fakes (and repositories
	// without priority support) fully compatible.
	enqueue := func() (*outboxevents.EnqueueResult, error) {
		return box.Enqueue(
			ctx,
			tx,
			outboxevents.EventAssetIndexRequested,
			req.AssetID,
			"media_asset",
			string(payload),
			eventKey,
		)
	}
	if req.Priority > 0 {
		if prioBox, ok := box.(priorityIndexRequestOutbox); ok {
			enqueue = func() (*outboxevents.EnqueueResult, error) {
				return prioBox.EnqueueWithPriority(
					ctx,
					tx,
					outboxevents.EventAssetIndexRequested,
					req.AssetID,
					"media_asset",
					string(payload),
					eventKey,
					req.Priority,
				)
			}
		}
	}
	enqueueResult, err := enqueue()
	if err != nil {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: enqueue outbox event: %w", err)
	}
	if enqueueResult == nil {
		return IndexRequestCommitResult{}, fmt.Errorf("asset committer: enqueue outbox event returned nil result")
	}

	return IndexRequestCommitResult{
		EventID:        eventID,
		EventKey:       eventKey,
		Inserted:       enqueueResult.Inserted,
		ExistingStatus: enqueueResult.ExistingStatus,
	}, nil
}
