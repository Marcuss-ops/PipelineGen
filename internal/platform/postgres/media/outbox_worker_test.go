// Package media — outbox_worker_test.go: DSN-gated live tests for the
// PostgreSQL outbox consumption lifecycle and the canonical index worker
// (the pgvector replacement of the SQLite → pgvector projection chain).
//
// Implements the POSTGRES-MEDIA-CUTOVER worker criteria:
//
//   - worker end-to-end: pending event → embed → vector upsert →
//     index_state=INDEXED → event completed
//   - idempotency: redelivered event converges to the same terminal state
//   - lease fencing: stale lease cannot complete/fail an event
//   - retry/dead-letter: failures requeue with backoff, exhaust to
//     dead_letter
//   - fail-closed: unknown asset is retried then dead-lettered, never
//     silently dropped
package media_test

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// stubEmbedder returns fixed vectors; failing assets are named in the map.
type stubEmbedder struct {
	vecs  map[string][]float32
	fails map[string]error
	// batchCalls counts EmbedAssetTexts invocations so a test can pin that
	// the worker's batch fast-path is the one actually taken.
	batchCalls atomic.Int64
}

func (s *stubEmbedder) EmbedAssetText(_ context.Context, assetID string) ([]float32, error) {
	if err, ok := s.fails[assetID]; ok {
		return nil, err
	}
	if v, ok := s.vecs[assetID]; ok {
		return v, nil
	}
	return []float32{0.25, 0.25, 0.25, 0.25}, nil
}

// EmbedAssetTexts makes the stub satisfy the optional BatchAssetEmbedder
// surface so the worker's N→1 batch leg is exercised by the drain tests. A
// failing asset fails the whole batch, which is the fail-safe contract: the
// worker then retries every event through the per-asset path.
func (s *stubEmbedder) EmbedAssetTexts(_ context.Context, assetIDs []string) (map[string][]float32, error) {
	s.batchCalls.Add(1)
	out := make(map[string][]float32, len(assetIDs))
	for _, id := range assetIDs {
		if err, ok := s.fails[id]; ok {
			return nil, err
		}
		if v, ok := s.vecs[id]; ok {
			out[id] = v
			continue
		}
		out[id] = []float32{0.25, 0.25, 0.25, 0.25}
	}
	return out, nil
}

func newWorkerFixture(t *testing.T) (*pgmedia.PostgresIndexWorker, *sql.DB, *stubEmbedder) {
	t.Helper()
	db := newMediaTestDB(t)
	ctx := context.Background()
	w := pgmedia.NewVectorSurfaceWriter(db)
	if err := w.RegisterEmbeddingFamily(ctx, "text", "test-e5-worker-v1", 4); err != nil {
		t.Fatalf("RegisterEmbeddingFamily: %v", err)
	}
	repo := pgmedia.NewOutboxRepository(db)
	emb := &stubEmbedder{fails: map[string]error{}}
	worker := pgmedia.NewPostgresIndexWorker(repo, w, emb, "test-e5-worker-v1")
	return worker, db, emb
}

// seedIndexableAsset commits one indexable asset through the canonical
// committer constructed on the SHARED db (a nested newMediaTestDB would
// truncate the family registry via its cleanup). Step 7 of the canonical
// commit emits asset.index.requested into the PG outbox.
func seedIndexableAsset(t *testing.T, db *sql.DB, assetID string) {
	t.Helper()
	box := pgmedia.NewOutboxRepository(db)
	ledger, err := pgmedia.NewRegistry(db)
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	c := pgmedia.NewPostgresMediaCommitter(db, box, ledger, nil)
	req := fullCommitRequest()
	req.Asset.AssetID = assetID
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatalf("CommitMediaAsset: %v", err)
	}
	// The committer also records an asset.certification.decision audit event.
	// Worker tests exercise the asset.index.requested consumption path, so
	// drop the audit row to keep ClaimNext deterministic.
	if _, err := db.Exec(`DELETE FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'asset.certification.decision'`, assetID); err != nil {
		t.Fatalf("delete certification audit event: %v", err)
	}
}

func claimPendingEvent(t *testing.T, db *sql.DB) *pgmedia.OutboxClaim {
	t.Helper()
	repo := pgmedia.NewOutboxRepository(db)
	claim, err := repo.ClaimNext(context.Background(), "worker-test", time.Minute)
	if err != nil {
		t.Fatalf("ClaimNext: %v", err)
	}
	return claim
}

// TestWorker_EndToEnd_EventToEmbeddingToIndexedToCompleted pins the full
// replacement chain in ONE database: commit → pending event → worker →
// embedding + INDEXED + completed. No external vector store, no SQLite hop.
func TestWorker_EndToEnd_EventToEmbeddingToIndexedToCompleted(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_e2e_v1")

	claim := claimPendingEvent(t, db)
	if claim == nil {
		t.Fatal("expected a pending asset.index.requested event after canonical commit")
	}
	if claim.Event.EventType != "asset.index.requested" {
		t.Fatalf("event type = %q, want asset.index.requested", claim.Event.EventType)
	}

	if err := worker.Handle(ctx, claim); err != nil {
		t.Fatalf("worker.Handle: %v", err)
	}

	// Vector written in the SSOT under the pinned model family.
	var dims int
	var modelID string
	if err := db.QueryRow(`SELECT vector_dims(embedding), model_id FROM media_embeddings WHERE asset_id = $1 AND embedding_type = 'text'`,
		"yt_worker_e2e_v1").Scan(&dims, &modelID); err != nil {
		t.Fatalf("embedding row missing: %v", err)
	}
	if dims != 4 || modelID != "test-e5-worker-v1" {
		t.Fatalf("embedding (dims=%d, model=%s), want (4, test-e5-worker-v1)", dims, modelID)
	}

	// Index state flipped in the same engine.
	var state string
	if err := db.QueryRow(`SELECT index_state FROM media_assets WHERE id = $1`, "yt_worker_e2e_v1").Scan(&state); err != nil {
		t.Fatalf("read index_state: %v", err)
	}
	if state != "INDEXED" {
		t.Fatalf("index_state = %q, want INDEXED", state)
	}

	// The indexed-snapshot stamp is written in the SAME fenced transition:
	// without it the operator read model reports index_health=STALE forever
	// (content_hash != indexed_content_hash).
	var indexedHash, wantHash string
	if err := db.QueryRow(`
		SELECT COALESCE(metadata_json::jsonb->>'indexed_content_hash', ''),
		       COALESCE(NULLIF(binary_sha256, ''), NULLIF(content_sha256, ''), '')
		FROM media_assets WHERE id = $1`, "yt_worker_e2e_v1").Scan(&indexedHash, &wantHash); err != nil {
		t.Fatalf("read indexed_content_hash: %v", err)
	}
	if wantHash == "" || indexedHash != wantHash {
		t.Fatalf("indexed_content_hash = %q, want content hash %q", indexedHash, wantHash)
	}

	// Event completed.
	var status string
	if err := db.QueryRow(`SELECT status FROM outbox_events WHERE id = $1`, claim.Event.ID).Scan(&status); err != nil {
		t.Fatalf("read event status: %v", err)
	}
	if status != "completed" {
		t.Fatalf("event status = %q, want completed", status)
	}
}

// TestWorker_RedeliveryIsIdempotent pins convergence: handling a
// redelivered (freshly claimed) copy of the same event ends in the same
// terminal state with exactly one embedding row.
func TestWorker_RedeliveryIsIdempotent(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_idem_v1")

	claim1 := claimPendingEvent(t, db)
	if err := worker.Handle(ctx, claim1); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if _, err := db.Exec(`UPDATE outbox_events SET status='pending', lease_id='', attempt_count=0 WHERE id=$1`, claim1.Event.ID); err != nil {
		t.Fatalf("requeue event: %v", err)
	}
	claim2 := claimPendingEvent(t, db)
	if err := worker.Handle(ctx, claim2); err != nil {
		t.Fatalf("redelivered handle: %v", err)
	}

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM media_embeddings WHERE asset_id = $1`, "yt_worker_idem_v1").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("embedding rows = %d, want 1 (idempotent)", n)
	}
	var status string
	_ = db.QueryRow(`SELECT status FROM outbox_events WHERE id = $1`, claim2.Event.ID).Scan(&status)
	if status != "completed" {
		t.Fatalf("redelivered event status = %q, want completed", status)
	}
}

// TestWorker_LeaseFencing pins the fencing contract: a stale lease
// cannot complete an event that was re-claimed by another worker.
func TestWorker_LeaseFencing(t *testing.T) {
	_, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_fence_v1")
	claim := claimPendingEvent(t, db)
	repo := pgmedia.NewOutboxRepository(db)

	// A second worker steals the lease (simulating expiry + reclaim).
	if err := repo.MarkCompleted(ctx, claim.Event.ID, "stale-lease-id"); err == nil {
		t.Fatal("expected ErrLeaseLost for stale lease completion")
	}
	// The legitimate lease still completes.
	if err := repo.MarkCompleted(ctx, claim.Event.ID, claim.LeaseID); err != nil {
		t.Fatalf("legitimate MarkCompleted: %v", err)
	}
}

// TestWorker_FailureRetriesThenDeadLetters pins the retry contract:
// embed failures requeue the event; after max_attempts it dead-letters
// with the error recorded (never silently dropped).
func TestWorker_FailureRetriesThenDeadLetters(t *testing.T) {
	worker, db, emb := newWorkerFixture(t)
	ctx := context.Background()
	emb.fails["yt_worker_dead_v1"] = errors.New("embedder sidecar unavailable")

	seedIndexableAsset(t, db, "yt_worker_dead_v1")

	repo := pgmedia.NewOutboxRepository(db)
	// Exhaust the event's attempts (max_attempts default 10). Between
	// attempts, rewind next_attempt_at to simulate elapsed backoff —
	// ClaimNext honors the scheduled retry time.
	for i := 0; i < 12; i++ {
		claim, err := repo.ClaimNext(ctx, "worker-test", time.Minute)
		if err != nil {
			t.Fatalf("ClaimNext #%d: %v", i+1, err)
		}
		if claim == nil {
			// Expected when the event dead-lettered on a prior attempt:
			// ClaimNext only surfaces pending rows. Verify terminal state.
			var status, lastErr string
			var attempts int
			if err := db.QueryRow(`SELECT status, attempt_count, last_error FROM outbox_events WHERE event_type='asset.index.requested' AND aggregate_id='yt_worker_dead_v1'`).Scan(&status, &attempts, &lastErr); err != nil {
				t.Fatalf("event vanished at attempt %d and row unreadable: %v", i+1, err)
			}
			if status != "dead_letter" {
				t.Fatalf("event unclaimable at attempt %d but status=%s (attempts=%d), want dead_letter", i+1, status, attempts)
			}
			if lastErr == "" {
				t.Fatal("dead_letter row must record last_error (never silently dropped)")
			}
			break
		}
		if err := worker.Handle(ctx, claim); err == nil {
			t.Fatalf("expected embed failure on attempt %d", i+1)
		}
		// Rewind BOTH sides of the migration-004 pair: readers prefer the
		// typed mirror, so a TEXT-only write would leave the stale backoff
		// stamp in charge and the event would never become claimable again.
		if _, err := db.Exec(`UPDATE outbox_events SET next_attempt_at = '1970-01-01T00:00:00Z', next_attempt_at_ts = '1970-01-01T00:00:00Z' WHERE id = $1`, claim.Event.ID); err != nil {
			t.Fatalf("rewind backoff: %v", err)
		}
	}
	// Event exhausted → dead_letter; asset remains un-indexed (no fake
	// availability), zero embedding rows.
	var status string
	if err := db.QueryRow(`SELECT status FROM outbox_events WHERE event_type='asset.index.requested' AND aggregate_id='yt_worker_dead_v1'`).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "dead_letter" {
		t.Fatalf("status = %q, want dead_letter", status)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM media_embeddings WHERE asset_id='yt_worker_dead_v1'`).Scan(&n)
	if n != 0 {
		t.Fatalf("embedding rows = %d after dead-letter, want 0", n)
	}
	var state string
	_ = db.QueryRow(`SELECT index_state FROM media_assets WHERE id='yt_worker_dead_v1'`).Scan(&state)
	if state == "INDEXED" {
		t.Fatal("dead-lettered asset must not be INDEXED")
	}
}

// terminalFailingHandler reports a non-retryable failure, the shape a handler
// uses for a malformed or schema-drifted envelope.
type terminalFailingHandler struct{}

func (terminalFailingHandler) Handle(context.Context, *pgmedia.OutboxClaim) error {
	return event.NewTerminalError(errors.New("malformed envelope (cannot be fixed by retry)"))
}

// TestWorker_TerminalErrorDeadLettersImmediately pins the shared classifier on
// the PostgreSQL engine: a terminal handler error must dead-letter on the FIRST
// attempt instead of burning the whole backoff budget. Before the shared
// kernel classifier the PG worker retried terminal envelopes max_attempts
// times before dead-lettering.
func TestWorker_TerminalErrorDeadLettersImmediately(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()
	repo := pgmedia.NewOutboxRepository(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if _, err := repo.Enqueue(ctx, tx, "test.terminal.event", "asset-term", "media_asset", `{}`, "term:1"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("enqueue: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := worker.RegisterHandler("test.terminal.event", terminalFailingHandler{}); err != nil {
		t.Fatalf("register handler: %v", err)
	}

	claim := claimPendingEvent(t, db)
	if claim == nil {
		t.Fatal("expected a pending event")
	}
	if claim.Event.EventType != "test.terminal.event" {
		t.Fatalf("event type = %q, want test.terminal.event", claim.Event.EventType)
	}

	if err := worker.Handle(ctx, claim); err == nil {
		t.Fatal("a terminal handler error must still surface to the drain loop")
	}

	var status, lastErr string
	var attempts int
	if err := db.QueryRow(`SELECT status, attempt_count, last_error FROM outbox_events WHERE id = $1`, claim.Event.ID).Scan(&status, &attempts, &lastErr); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if status != "dead_letter" {
		t.Errorf("status = %q, want dead_letter on the first attempt", status)
	}
	if attempts > 1 {
		t.Errorf("terminal error must not consume the retry budget; attempt_count = %d", attempts)
	}
	if lastErr == "" {
		t.Error("dead_letter row must record last_error (never silently dropped)")
	}
}

// TestWorker_RetirementRaceSupersedesWithoutResurrecting pins the FENCED
// terminal transition (outbox_index_fence.go): an asset.index.requested event
// that is claimed and handled AFTER the deletion saga retired the asset must
// terminate as `superseded`, must NOT flip index_state back to INDEXED, and
// must NOT write a vector for the deleted asset.
//
// Before the fence, the worker ran an unconditional
// `UPDATE ... SET index_state='INDEXED' WHERE id=$1`, so a stale index request
// resurrected the row and re-published a deleted asset in semantic search.
func TestWorker_RetirementRaceSupersedesWithoutResurrecting(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()
	metrics := &recordingOutboxStatusMetrics{}
	worker.WithOutboxStatusMetrics(metrics)

	seedIndexableAsset(t, db, "yt_worker_retired_v1")

	// Claim BEFORE the retirement so the race is exact: the event is already
	// in flight when the delete saga lands.
	claim := claimPendingEvent(t, db)
	if claim == nil {
		t.Fatal("expected a pending asset.index.requested event")
	}
	if _, err := db.Exec(`
		UPDATE media_assets
		SET index_state = 'DELETED', lifecycle_state = 'DELETED'
		WHERE id = 'yt_worker_retired_v1'
	`); err != nil {
		t.Fatalf("retire asset: %v", err)
	}

	// Handling a superseded event is the SUCCESS of handling it: the work can
	// never become applicable again, so the drain loop must not retry it.
	if err := worker.Handle(ctx, claim); err != nil {
		t.Fatalf("worker.Handle on a retired asset must terminate, got: %v", err)
	}

	var status, lastErr string
	if err := db.QueryRow(`SELECT status, last_error FROM outbox_events WHERE id = $1`, claim.Event.ID).Scan(&status, &lastErr); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if status != "superseded" {
		t.Fatalf("event status = %q, want superseded", status)
	}
	if lastErr == "" {
		t.Fatal("a superseded event must record the reason in last_error (never silently dropped)")
	}

	// No vector may be written for a retired asset.
	var vectors int
	if err := db.QueryRow(`SELECT COUNT(*) FROM media_embeddings WHERE asset_id = 'yt_worker_retired_v1'`).Scan(&vectors); err != nil {
		t.Fatalf("count embeddings: %v", err)
	}
	if vectors != 0 {
		t.Fatalf("embedding rows = %d for a retired asset, want 0", vectors)
	}

	// The tombstone survives: the fence never resurrects INDEXED.
	var state, lifecycle string
	if err := db.QueryRow(`SELECT index_state, lifecycle_state FROM media_assets WHERE id = 'yt_worker_retired_v1'`).Scan(&state, &lifecycle); err != nil {
		t.Fatalf("read asset: %v", err)
	}
	if state != "DELETED" {
		t.Fatalf("index_state = %q after handling, want DELETED (no resurrection)", state)
	}
	if lifecycle != "DELETED" {
		t.Fatalf("lifecycle_state = %q after handling, want DELETED", lifecycle)
	}

	// The supersede is projected on its own counter, never as processed work.
	if got := metrics.superseded["asset.index.requested"]; got != 1 {
		t.Fatalf("superseded counter = %d, want 1", got)
	}
	if got := metrics.processed["asset.index.requested"]; got != 0 {
		t.Fatalf("processed counter = %d for a superseded event, want 0", got)
	}

	// Terminal: the event is no longer claimable.
	repo := pgmedia.NewOutboxRepository(db)
	next, err := repo.ClaimNext(ctx, "worker-test", time.Minute)
	if err != nil {
		t.Fatalf("ClaimNext: %v", err)
	}
	if next != nil {
		t.Fatalf("a superseded event must not be reclaimable; got event %d (%s)", next.Event.ID, next.Event.Status)
	}
}

// TestWorker_DeletePendingAssetSupersedes pins the in-flight half of the same
// fence: an asset whose index-delete hop already stamped DELETE_PENDING is
// being retired, so an index request must not interleave a re-index into it.
func TestWorker_DeletePendingAssetSupersedes(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_deletepending_v1")
	claim := claimPendingEvent(t, db)
	if claim == nil {
		t.Fatal("expected a pending asset.index.requested event")
	}
	if _, err := db.Exec(`UPDATE media_assets SET index_state = 'DELETE_PENDING' WHERE id = 'yt_worker_deletepending_v1'`); err != nil {
		t.Fatalf("stamp DELETE_PENDING: %v", err)
	}

	if err := worker.Handle(ctx, claim); err != nil {
		t.Fatalf("worker.Handle on a retiring asset must terminate, got: %v", err)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM outbox_events WHERE id = $1`, claim.Event.ID).Scan(&status); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if status != "superseded" {
		t.Fatalf("event status = %q, want superseded", status)
	}
	var vectors int
	_ = db.QueryRow(`SELECT COUNT(*) FROM media_embeddings WHERE asset_id = 'yt_worker_deletepending_v1'`).Scan(&vectors)
	if vectors != 0 {
		t.Fatalf("embedding rows = %d while retiring, want 0", vectors)
	}
	var state string
	_ = db.QueryRow(`SELECT index_state FROM media_assets WHERE id = 'yt_worker_deletepending_v1'`).Scan(&state)
	if state != "DELETE_PENDING" {
		t.Fatalf("index_state = %q, want DELETE_PENDING (fence must not flip a retiring asset)", state)
	}
}

// TestWorker_RestoredAssetStillIndexes pins the fence's negative space: the
// restore producer stamps index_state=DISCOVERED before re-emitting the index
// request, so a restored asset is NOT in the retired set and must index
// normally. Without this the fence would silently break restore.
func TestWorker_RestoredAssetStillIndexes(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_restored_v1")
	claim := claimPendingEvent(t, db)
	if claim == nil {
		t.Fatal("expected a pending asset.index.requested event")
	}
	// Exactly what delete_saga.go::EnqueueAndRestore writes before emitting.
	if _, err := db.Exec(`UPDATE media_assets SET index_state = 'DISCOVERED' WHERE id = 'yt_worker_restored_v1'`); err != nil {
		t.Fatalf("stamp DISCOVERED: %v", err)
	}

	if err := worker.Handle(ctx, claim); err != nil {
		t.Fatalf("worker.Handle on a restored asset: %v", err)
	}

	// The terminal transition writes BOTH representations of the same fact
	// (dual-write expand parity with UpdateMediaAssetIndexState): the legacy
	// TEXT timestamp and its TIMESTAMPTZ mirror.
	var state string
	var updatedAt string
	var tsSet bool
	if err := db.QueryRow(`
		SELECT index_state, COALESCE(index_state_updated_at, ''),
		       (index_state_updated_at_ts IS NOT NULL)
		FROM media_assets WHERE id = 'yt_worker_restored_v1'`).Scan(&state, &updatedAt, &tsSet); err != nil {
		t.Fatalf("read index_state: %v", err)
	}
	if state != "INDEXED" {
		t.Fatalf("restored asset index_state = %q, want INDEXED", state)
	}
	if updatedAt == "" {
		t.Error("index_state_updated_at must be stamped by the terminal transition")
	}
	if !tsSet {
		t.Error("index_state_updated_at_ts must mirror index_state_updated_at (dual-write expand)")
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM outbox_events WHERE id = $1`, claim.Event.ID).Scan(&status); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if status != "completed" {
		t.Fatalf("event status = %q, want completed", status)
	}
}

// TestWorker_FailClosedOnUnknownAsset pins that a referenced-but-missing
// asset fails the worker (retried, then dead-lettered) rather than
// writing an orphan vector.
func TestWorker_FailClosedOnUnknownAsset(t *testing.T) {
	worker, db, _ := newWorkerFixture(t)
	ctx := context.Background()

	seedIndexableAsset(t, db, "yt_worker_missing_v1")
	// Simulate SSOT drift: the asset row vanished after the event.
	if _, err := db.Exec(`DELETE FROM media_assets WHERE id = 'yt_worker_missing_v1'`); err != nil {
		t.Fatalf("delete: %v", err)
	}

	claim := claimPendingEvent(t, db)
	if err := worker.Handle(ctx, claim); err == nil {
		t.Fatal("expected fail-closed error for unknown asset")
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM media_embeddings WHERE asset_id='yt_worker_missing_v1'`).Scan(&n)
	if n != 0 {
		t.Fatalf("orphan embedding rows = %d, want 0", n)
	}
}
