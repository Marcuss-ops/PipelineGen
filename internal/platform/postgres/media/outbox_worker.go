// Package media — outbox_worker.go: the PostgreSQL outbox consumption
// lifecycle and the canonical asset.index.requested worker.
//
// Demolition contract (media cutover, September 2026): this worker is the
// ONLY consumer of media index-request events in the PostgreSQL media SSOT
// mode. It replaces the SQLite outbox → pgvector projection chain: the
// embedding is written to media_embeddings (pgvector) inside the SAME
// database that owns media_assets, the asset index_state is flipped to
// INDEXED in the same transaction as the vector upsert, and the outbox
// event is completed only after both commits. There is no external vector store hop.
//
// Lease fencing mirrors internal/platform/sqlite/outboxevents exactly
// (same status set, same lease columns, same exponential-backoff
// MarkFailed semantics) — one outbox fact family, two engine adapters.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
)

// ErrLeaseLost is returned when a lifecycle mutator's lease fence fails:
// IndexEventPayload is the asset.index.requested envelope
// (ReindexEnvelopeV1Schema parity with the SQLite dispatcher).
type IndexEventPayload struct {
	SchemaVersion  string `json:"schema_version"`
	AssetID        string `json:"asset_id"`
	Source         string `json:"source,omitempty"`
	ContentHash    string `json:"content_hash,omitempty"`
	MediaType      string `json:"media_type,omitempty"`
	EmbeddingModel string `json:"embedding_model,omitempty"`
	// EmbeddingVersion is the model revision the producer committed to. The
	// fence persists it as embedding_model_version so the embedding backfill
	// can select the family it actually produced.
	EmbeddingVersion string `json:"embedding_version,omitempty"`
}

// AssetEmbedder produces the text-channel embedding for one asset.
// Production concrete: embeddings.HTTPTextEmbedder (E5 sidecar contract —
// the SAME embedder family that produced the indexed document vectors,
// so query and document spaces cannot drift).
type AssetEmbedder interface {
	EmbedAssetText(ctx context.Context, assetID string) ([]float32, error)
}

// BatchAssetEmbedder is the OPTIONAL batch surface of the embedding port.
// When the wired AssetEmbedder implements it, the worker resolves a whole
// claim batch (search_text read + provider leg) in one pass instead of one
// SELECT per event; the per-asset path stays the contract for embedders
// that cannot batch, and remains the fallback whenever the batch leg fails.
//
// Implementations MUST omit (never fabricate) an asset they could not
// resolve: the worker then re-runs that event through the per-asset path so
// the failure is attributed, retried and dead-lettered per event.
type BatchAssetEmbedder interface {
	EmbedAssetTexts(ctx context.Context, assetIDs []string) (map[string][]float32, error)
}

// PostgresIndexWorker is the canonical consumer of asset.index.requested
// events in the PostgreSQL media SSOT mode.
type PostgresIndexWorker struct {
	repo     *Repository
	vectors  *VectorSurfaceWriter
	embedder AssetEmbedder
	// ModelID pins the production embedding family. The worker fails
	// closed when the family is unregistered — the embedding is never
	// written under an unknown model identity.
	ModelID string
	// EmbeddingType is the canonical channel ("text").
	EmbeddingType string

	handlersMu  sync.RWMutex
	handlers    map[string]OutboxHandler
	metrics     OutboxStatusMetrics
	retention   mediaops.RetentionMetrics
	metricTypes map[string]struct{}

	// outboxConcurrency is the number of aggregate-ordered lanes used to
	// drain one claimed batch. Events for the same aggregate always share a
	// lane, so per-asset ordering is preserved while different clips upload
	// and enrich in parallel.
	outboxConcurrency int
}

// NewPostgresIndexWorker constructs the worker. Every dependency is
// required — a nil slot is a composition error and panics loudly at boot
// (godlike/07: fail closed, never fake availability).
func NewPostgresIndexWorker(repo *Repository, vectors *VectorSurfaceWriter, embedder AssetEmbedder, modelID string) *PostgresIndexWorker {
	switch {
	case repo == nil:
		panic("media.NewPostgresIndexWorker: outbox repository is required")
	case vectors == nil:
		panic("media.NewPostgresIndexWorker: vector surface writer is required")
	case embedder == nil:
		panic("media.NewPostgresIndexWorker: embedder is required")
	case modelID == "":
		panic("media.NewPostgresIndexWorker: model id is required")
	}
	return &PostgresIndexWorker{
		repo:              repo,
		vectors:           vectors,
		embedder:          embedder,
		ModelID:           modelID,
		EmbeddingType:     "text",
		handlers:          make(map[string]OutboxHandler),
		metricTypes:       make(map[string]struct{}),
		outboxConcurrency: DefaultOutboxConcurrency,
	}
}

// DefaultOutboxConcurrency is the number of aggregate-ordered lanes a single
// claimed batch is drained with. It is deliberately small: each lane may call
// Ollama and Drive, so unbounded fan-out would only move the queue to those
// services. Four lanes turn the 28-clip serial tail (~4 min) into four
// independent streams without reordering events that share an aggregate.
const DefaultOutboxConcurrency = 4

// WithOutboxConcurrency sets the number of aggregate-ordered drain lanes.
// Values below 1 keep the current setting; 1 preserves the historical serial
// behavior.
func (w *PostgresIndexWorker) WithOutboxConcurrency(concurrency int) *PostgresIndexWorker {
	if w == nil || concurrency < 1 {
		return w
	}
	w.outboxConcurrency = concurrency
	return w
}

// WithOutboxStatusMetrics enables status projection for the supplied event
// types. A nil metrics port disables the projection without affecting the
// delivery worker. Event types are bounded by composition-time registration.
// WithRetentionMetrics enables the optional DB-05 retention projection. A nil
// port is a no-op, so callers predating the metric keep working.
func (w *PostgresIndexWorker) WithRetentionMetrics(metrics mediaops.RetentionMetrics) *PostgresIndexWorker {
	w.retention = metrics
	return w
}

func (w *PostgresIndexWorker) WithOutboxStatusMetrics(metrics OutboxStatusMetrics, eventTypes ...string) *PostgresIndexWorker {
	if w == nil {
		return w
	}
	w.metrics = metrics
	for _, eventType := range eventTypes {
		if eventType != "" {
			w.metricTypes[eventType] = struct{}{}
		}
	}
	return w
}

// RefreshOutboxStatusMetrics reads the PostgreSQL outbox status counts for
// the event types registered through WithOutboxStatusMetrics. It is exported
// so the live PostgreSQL acceptance test can exercise the same projection the
// production Run loop uses.
func (w *PostgresIndexWorker) RefreshOutboxStatusMetrics(ctx context.Context) error {
	if w == nil || w.metrics == nil || len(w.metricTypes) == 0 {
		return nil
	}
	for eventType := range w.metricTypes {
		var pending, deadLetter, backlog int64
		var oldestEventAgeSeconds float64
		// ONE round-trip per event type: the drain loop must never pay a
		// COUNT(*) FILTER probe per claim. backlog = pending + processing
		// (all uncompleted work); oldest_age = age of the oldest pending
		// row, 0 when the queue is empty.
		if err := w.repo.db.QueryRowContext(ctx, `
			SELECT
				COUNT(*) FILTER (WHERE status = 'pending'),
				COUNT(*) FILTER (WHERE status = 'dead_letter'),
				COUNT(*) FILTER (WHERE status IN ('pending', 'processing')),
				COALESCE(EXTRACT(EPOCH FROM (now() - MIN(created_at_ts) FILTER (WHERE status = 'pending'))), 0)
			FROM outbox_events
			WHERE event_type = $1
		`, eventType).Scan(&pending, &deadLetter, &backlog, &oldestEventAgeSeconds); err != nil {
			return fmt.Errorf("media outbox status metrics %q: %w", eventType, err)
		}
		w.metrics.ObserveOutboxStatus(eventType, "pending", pending)
		w.metrics.ObserveOutboxStatus(eventType, "dead_letter", deadLetter)
		w.metrics.ObserveOutboxBacklog(eventType, backlog, oldestEventAgeSeconds)
	}
	return nil
}

// RegisterHandler adds a durable consumer for a PostgreSQL media outbox
// event type. Registration happens during composition, before Run starts, but
// the mutex also makes the contract safe for tests and future hot wiring.
func (w *PostgresIndexWorker) RegisterHandler(eventType string, handler OutboxHandler) error {
	if w == nil {
		return errors.New("media outbox worker: worker is required")
	}
	if eventType == "" {
		return errors.New("media outbox worker: event type is required")
	}
	if handler == nil {
		return fmt.Errorf("media outbox worker: handler for %q is required", eventType)
	}
	w.handlersMu.Lock()
	defer w.handlersMu.Unlock()
	if _, exists := w.handlers[eventType]; exists {
		return fmt.Errorf("media outbox worker: handler already registered for %q", eventType)
	}
	w.handlers[eventType] = handler
	return nil
}

func (w *PostgresIndexWorker) handlerFor(eventType string) OutboxHandler {
	w.handlersMu.RLock()
	defer w.handlersMu.RUnlock()
	return w.handlers[eventType]
}

// Handle processes one claimed asset.index.requested event:
//
//	embed(search_text) → FENCED index_state=INDEXED + upsert
//	media_embeddings → INDEXED (same tx) → outbox completed.
//
// The terminal transition is fenced (see outbox_index_fence.go): an asset
// whose index_state is retired (DELETE_PENDING / DELETED) terminates the event
// as SUPERSEDED instead of resurrecting the row as INDEXED, and an asset the
// SSOT no longer knows fails closed without writing an orphan vector.
//
// Idempotent by construction: the embedding upsert is keyed on
// (asset_id, embedding_type, model_id) and the fenced flip is a no-op when the
// state already matches — a redelivered event converges to the same terminal
// state.
func (w *PostgresIndexWorker) Handle(ctx context.Context, claim *OutboxClaim) error {
	if claim == nil {
		return nil
	}
	evt := claim.Event
	if evt.EventType != EventAssetIndexRequested {
		handler := w.handlerFor(evt.EventType)
		if handler == nil {
			return w.failOrFail(ctx, claim, fmt.Errorf("media outbox worker: no handler registered for event type %q", evt.EventType))
		}
		if err := handler.Handle(ctx, claim); err != nil {
			return w.failOrFail(ctx, claim, err)
		}
		if err := w.repo.MarkCompleted(ctx, evt.ID, claim.LeaseID); err != nil {
			return fmt.Errorf("media outbox worker: complete event %d: %w", evt.ID, err)
		}
		w.observeProcessed(evt.EventType)
		return nil
	}

	// Index events go through the canonical INDEXED transition. A nil vec
	// means "resolve it here"; the batch fast-path in processClaims passes a
	// prefetched vector instead, so the per-asset SELECT/Embed is skipped.
	return w.handleIndexEvent(ctx, claim, nil)
}

// handleIndexEvent applies the canonical INDEXED transition for one
// asset.index.requested claim. A non-empty vec (prefetched by the batch
// leg) skips the per-asset embed; nil falls back to the single-asset path.
//
// The transition is FENCED (outbox_index_fence.go). The fence is the first
// statement of the transaction, so it is also the authority that decides
// whether the vector may be written at all:
//
//   - applied  → write the vector, commit, complete the event.
//   - missing  → roll back and fail closed (retryable), preserving the
//     long-standing "never write an orphan vector" contract.
//   - retired  → roll back and terminate the event as SUPERSEDED. This is the
//     fix for the resurrection race: an index request that is claimed AFTER
//     the deletion saga retired the asset must never flip it back to INDEXED
//     or re-publish it in semantic search.
//
// Idempotent by construction: the embedding upsert is keyed on
// (asset_id, embedding_type, model_id) and the fenced flip is a no-op when the
// state already matches — a redelivered event converges to the same terminal
// state.
func (w *PostgresIndexWorker) handleIndexEvent(ctx context.Context, claim *OutboxClaim, vec []float32) error {
	evt := claim.Event
	var payload IndexEventPayload
	if err := json.Unmarshal([]byte(evt.PayloadJSON), &payload); err != nil {
		// A malformed envelope is terminal — retrying cannot fix bytes.
		if markErr := w.repo.MarkCompleted(ctx, evt.ID, claim.LeaseID); markErr != nil {
			return fmt.Errorf("media index worker: malformed payload + complete: %w", markErr)
		}
		return fmt.Errorf("media index worker: malformed payload for event %d: %w", evt.ID, err)
	}
	assetID := payload.AssetID
	if assetID == "" {
		assetID = evt.AggregateID
	}
	if assetID == "" {
		if err := w.repo.MarkCompleted(ctx, evt.ID, claim.LeaseID); err != nil {
			return fmt.Errorf("media index worker: empty asset + complete: %w", err)
		}
		return fmt.Errorf("media index worker: event %d carries no asset identity", evt.ID)
	}

	if len(vec) == 0 {
		resolved, err := w.embedder.EmbedAssetText(ctx, assetID)
		if err != nil {
			return w.failOrFail(ctx, claim, fmt.Errorf("media index worker: embed asset %q: %w", assetID, err))
		}
		vec = resolved
	}
	if len(vec) == 0 {
		// A successful provider call that returns no vector is malformed input
		// or a provider contract violation, not a transient database/network
		// failure. Dead-letter immediately instead of retrying pointlessly.
		return w.failOrFail(ctx, claim, event.NewTerminalError(
			fmt.Errorf("media index worker: zero-length embedding for asset %q", assetID)))
	}

	// One transaction: FENCED index_state flip + vector upsert. The fence runs
	// FIRST so a retirement that wins the race rolls the whole tx back and the
	// vector is never written for a rejected asset.
	tx, err := w.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("media index worker: begin tx: %w", err)
	}
	outcome, err := applyIndexedFenceTx(ctx, tx, assetID, nowRFC3339(), indexStamp{
		ContentHash:      payload.ContentHash,
		EmbeddingModel:   firstNonEmpty(payload.EmbeddingModel, w.ModelID),
		EmbeddingVersion: payload.EmbeddingVersion,
	})
	if err != nil {
		_ = tx.Rollback()
		return w.failOrFail(ctx, claim, fmt.Errorf("media index worker: index fence asset %q: %w", assetID, err))
	}
	switch outcome.Kind {
	case indexFenceAssetMissing:
		// Fail closed exactly as before this fence existed: a referenced but
		// absent asset must never produce an orphan vector, and the retry /
		// dead-letter lifecycle stays the operator signal.
		_ = tx.Rollback()
		return w.failOrFail(ctx, claim, fmt.Errorf("media index worker: asset %q is absent from the media SSOT", assetID))
	case indexFenceAssetRetired:
		// Terminal: the asset is retiring or retired, so this request can
		// never become applicable again. Retire it without retry.
		_ = tx.Rollback()
		return w.supersede(ctx, claim, outcome.Reason)
	}
	if err := w.vectors.UpsertEmbeddingTx(ctx, tx, assetID, w.EmbeddingType, w.ModelID, vec); err != nil {
		_ = tx.Rollback()
		return w.failOrFail(ctx, claim, fmt.Errorf("media index worker: embedding upsert asset %q: %w", assetID, err))
	}
	if err := tx.Commit(); err != nil {
		return w.failOrFail(ctx, claim, fmt.Errorf("media index worker: commit asset %q: %w", assetID, err))
	}

	if err := w.repo.MarkCompleted(ctx, evt.ID, claim.LeaseID); err != nil {
		return fmt.Errorf("media index worker: complete event %d: %w", evt.ID, err)
	}
	w.observeProcessed(evt.EventType)
	return nil
}

// supersede terminates a claimed event as SUPERSEDED (terminal, lease-fenced)
// and projects the dedicated counter. The event's work can never become
// applicable again, so returning nil is the SUCCESS of handling it: the row is
// durably retired, the reason is recorded on the event, and the drain loop
// must not retry it.
func (w *PostgresIndexWorker) supersede(ctx context.Context, claim *OutboxClaim, reason string) error {
	if err := w.repo.MarkSuperseded(ctx, claim.Event.ID, claim.LeaseID, reason); err != nil {
		return errors.Join(err, fmt.Errorf("media index worker: supersede event %d (%s)", claim.Event.ID, reason))
	}
	if w.metrics != nil {
		w.metrics.ObserveOutboxSuperseded(claim.Event.EventType)
	}
	return nil
}

// observeProcessed projects one terminally-drained event onto the
// processing-rate counter. It is a method (not an inline call) so the counter
// is incremented from exactly the two success paths and never for a supersede.
func (w *PostgresIndexWorker) observeProcessed(eventType string) {
	if w.metrics != nil {
		w.metrics.ObserveOutboxProcessed(eventType)
	}
}

// indexAssetID resolves the asset identity an asset.index.requested event
// addresses: payload.asset_id wins over the aggregate id (exactly as
// handleIndexEvent resolves it). Returns "" for any other event type or an
// unparseable envelope, which keeps the batch leg conservative.
func indexAssetID(evt OutboxEvent) string {
	if evt.EventType != EventAssetIndexRequested {
		return ""
	}
	var payload IndexEventPayload
	if err := json.Unmarshal([]byte(evt.PayloadJSON), &payload); err != nil {
		return ""
	}
	if payload.AssetID != "" {
		return payload.AssetID
	}
	return evt.AggregateID
}

// prefetchBatchVectors resolves the text-channel vector for every distinct
// asset in the claimed batch with ONE search_text read when the wired
// embedder exposes the optional BatchAssetEmbedder surface. It returns nil
// whenever batching is unavailable, the batch has fewer than two distinct
// assets (no round-trip to amortise), or the batch leg fails — in all three
// cases each event falls back to the per-asset path, so a batch-leg error
// can never change delivery, retry or dead-letter semantics.
func (w *PostgresIndexWorker) prefetchBatchVectors(ctx context.Context, claims []*OutboxClaim) map[string][]float32 {
	batch, ok := w.embedder.(BatchAssetEmbedder)
	if !ok {
		return nil
	}
	ids := make([]string, 0, len(claims))
	seen := make(map[string]struct{}, len(claims))
	for _, claim := range claims {
		if claim == nil {
			continue
		}
		id := indexAssetID(claim.Event)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) < 2 {
		return nil
	}
	vectors, err := batch.EmbedAssetTexts(ctx, ids)
	if err != nil {
		return nil
	}
	return vectors
}

// maxOutboxLanes bounds the drain concurrency. Every lane opens a Drive HTTP
// upload and a DB transaction; beyond 16 the provider throttling costs more
// than the extra parallelism buys (AC-01, 2026-12-24).
const maxOutboxLanes = 16

// clampOutboxLanes resolves the number of drain lanes for a claimed batch.
func clampOutboxLanes(configured, claims int) int {
	lanes := configured
	if lanes < 1 {
		lanes = 1
	}
	if lanes > maxOutboxLanes {
		lanes = maxOutboxLanes
	}
	if claims > 0 && lanes > claims {
		lanes = claims
	}
	return lanes
}

// processClaims drains one claimed batch. Index events whose vector was
// resolved by the batch leg skip the per-asset embed; every other event (and
// every asset the batch leg could not resolve) goes through Handle. The loop
// never aborts on a per-event failure — the event owns its retry/dead-letter
// lifecycle.
//
// The batch is split into aggregate-ordered lanes: all events carrying the
// same aggregate ID run sequentially in their lane, while different clips run
// in parallel. This is what lets 28 independent Drive uploads and Ollama
// enrichments overlap without ever delivering two events of the same asset out
// of order.
func (w *PostgresIndexWorker) processClaims(ctx context.Context, claims []*OutboxClaim, log Logger) {
	vectors := w.prefetchBatchVectors(ctx, claims)

	lanes := clampOutboxLanes(w.outboxConcurrency, len(claims))

	errs := make([]error, len(claims))
	if lanes <= 1 {
		for i, claim := range claims {
			if claim == nil {
				continue
			}
			errs[i] = w.processClaim(ctx, claim, vectors)
		}
	} else {
		buckets := partitionOutboxClaims(claims, lanes)
		var wg sync.WaitGroup
		for _, bucket := range buckets {
			if len(bucket) == 0 {
				continue
			}
			wg.Add(1)
			go func(bucket []int) {
				defer wg.Done()
				for _, i := range bucket {
					errs[i] = w.processClaim(ctx, claims[i], vectors)
				}
			}(bucket)
		}
		wg.Wait()
	}

	// Log in claim order after the lanes finish: deterministic logs and no
	// concurrent calls into a test Logger that may not be thread-safe.
	for i, claim := range claims {
		if errs[i] != nil {
			w.logf(log, "media index worker: event "+fmt.Sprint(claim.Event.ID)+" failed", errs[i])
		}
	}
}

// processClaim runs one claimed event through the canonical dispatch path.
func (w *PostgresIndexWorker) processClaim(ctx context.Context, claim *OutboxClaim, vectors map[string][]float32) error {
	if claim == nil {
		return nil
	}
	if vec, ok := vectors[indexAssetID(claim.Event)]; ok {
		return w.handleIndexEvent(ctx, claim, vec)
	}
	return w.Handle(ctx, claim)
}

// partitionOutboxClaims assigns each claim position to one of `lanes`
// buckets. The bucket is derived from the aggregate ID, so every event of the
// same asset lands in the same bucket; positions inside a bucket keep their
// original order. Nil claims are skipped.
func partitionOutboxClaims(claims []*OutboxClaim, lanes int) [][]int {
	if lanes < 1 {
		lanes = 1
	}
	buckets := make([][]int, lanes)
	for i, claim := range claims {
		if claim == nil {
			continue
		}
		lane := outboxLaneFor(outboxLaneKey(claim.Event), lanes)
		buckets[lane] = append(buckets[lane], i)
	}
	return buckets
}

// outboxLaneKey picks the identity that must stay ordered. Aggregate ID is the
// canonical key; older/event-specific rows may leave it empty, so fall back to
// the event key and finally the row id instead of funnelling every such event
// into lane 0.
func outboxLaneKey(evt OutboxEvent) string {
	if key := strings.TrimSpace(evt.AggregateID); key != "" {
		return key
	}
	if key := strings.TrimSpace(evt.EventKey); key != "" {
		return key
	}
	return fmt.Sprint(evt.ID)
}

func outboxLaneFor(aggregateID string, lanes int) int {
	if lanes <= 1 {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(aggregateID))
	return int(h.Sum32() % uint32(lanes))
}

// failOrFail records the failure and surfaces the error so the worker loop can
// log it. The classification is the shared kernel one:
//
//   - terminal error (kernel/event.IsTerminal) → MarkDeadLetter immediately;
//     retrying cannot fix a malformed envelope, and burning the backoff budget
//     would only delay the operator signal.
//   - retryable error → backoff until max_attempts, then dead_letter.
//
// Never silently dropped in either case.
func (w *PostgresIndexWorker) failOrFail(ctx context.Context, claim *OutboxClaim, cause error) error {
	if event.IsTerminal(cause) {
		if err := w.repo.MarkDeadLetter(ctx, claim.Event.ID, claim.LeaseID, cause.Error()); err != nil {
			return errors.Join(cause, fmt.Errorf("media index worker: mark dead-letter: %w", err))
		}
		return cause
	}
	backoff := time.Duration(1<<min(claim.Event.AttemptCount, 6)) * time.Second
	if err := w.repo.MarkFailed(ctx, claim.Event.ID, claim.LeaseID, cause.Error(), time.Now().Add(backoff)); err != nil {
		return errors.Join(cause, fmt.Errorf("media index worker: mark failed: %w", err))
	}
	return cause
}

// DefaultPollInterval is the production ClaimNext cadence when the
// wiring does not override it.
const DefaultPollInterval = 2 * time.Second

// DefaultLeaseTTL is the production claim lease. A worker that crashes
// mid-handle loses the lease after this window and the event is
// reclaimable (attempt_count already incremented — no infinite loop).
const DefaultLeaseTTL = 5 * time.Minute

// DefaultReclaimInterval is how often the drain loop returns orphaned
// `processing` rows with an expired lease back to `pending`. It must be well
// under DefaultLeaseTTL so a crash is recovered promptly, and it is
// independent of the claim poll cadence so an idle outbox still heals.
const DefaultReclaimInterval = 30 * time.Second

// Run drains asset.index.requested events until ctx is cancelled: claim a
// batch → process → repeat, sleeping pollInterval whenever the outbox is
// empty. A batch shares one lease token and, when the wired embedder exposes
// the optional BatchAssetEmbedder surface, one search_text read (N→1)
// instead of one SELECT per event.
// It is the production entry point (launched via SafeGo from the
// composition root's start closure) and is also exercisable directly in
// tests with a short interval.
//
// Guarantee: Handle is invoked for every claimable event exactly once per
// claim; errors are recorded on the event (retry/dead-letter) and logged
// here — the loop NEVER exits on a per-event failure, only on ctx.Done.
func (w *PostgresIndexWorker) Run(ctx context.Context, pollInterval, leaseTTL time.Duration, log Logger) {
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	if leaseTTL <= 0 {
		leaseTTL = DefaultLeaseTTL
	}
	// Metrics ride their own cadence, decoupled from claims: the loop below
	// drains flat out while the outbox has work and idles on this ticker
	// only once it is empty.
	metricsTicker := time.NewTicker(pollInterval)
	defer metricsTicker.Stop()
	reclaimTicker := time.NewTicker(DefaultReclaimInterval)
	defer reclaimTicker.Stop()
	retentionTicker := time.NewTicker(mediaops.RetentionSweepInterval)
	defer retentionTicker.Stop()

	workerID := "pg-media-index-worker:" + w.ModelID
	if err := w.RefreshOutboxStatusMetrics(ctx); err != nil {
		w.logf(log, "media outbox: status metrics refresh failed", err)
	}
	// DB-05: bound the completed-outbox and heartbeat history at startup and
	// then on the retention cadence. Dead-letter rows stay for review.
	w.pruneRetention(ctx, log)
	for {
		// Opportunistic metrics refresh while work is flowing (non-blocking).
		select {
		case <-metricsTicker.C:
			if err := w.RefreshOutboxStatusMetrics(ctx); err != nil {
				w.logf(log, "media outbox: status metrics refresh failed", err)
			}
		default:
		}
		// Reclaim orphaned leases: a consumer that died mid-event (or a
		// server restart mid-batch) leaves rows `processing` that no claim
		// predicate will ever revisit. Cheap, idempotent, self-healing.
		select {
		case <-reclaimTicker.C:
			if n, err := w.repo.RequeueExpiredLeases(ctx, outboxReclaimBatchSize); err != nil {
				w.logf(log, "media outbox: reclaim expired leases failed", err)
			} else if n > 0 {
				w.infof(log, "media outbox: reclaimed expired leases", n)
			}
		default:
		}
		select {
		case <-retentionTicker.C:
			w.pruneRetention(ctx, log)
		default:
		}
		claims, err := w.repo.ClaimBatch(ctx, workerID, leaseTTL, outboxDrainBatchSize)
		if err != nil {
			w.logf(log, "media index worker: claim failed", err)
			if !w.waitForNextTick(ctx, metricsTicker, log) {
				return
			}
			continue
		}
		if len(claims) == 0 {
			// Outbox drained: wait for the next tick instead of busy-polling.
			if !w.waitForNextTick(ctx, metricsTicker, log) {
				return
			}
			continue
		}
		w.processClaims(ctx, claims, log)
	}
}

// pruneRetention runs both retention windows once (DB-05). The sweep itself
// lives in mediaops: it is an operational surface over the media schema, not
// media domain logic, and keeping it there keeps this package within its line
// budget. Dead-letter rows stay for review.
func (w *PostgresIndexWorker) pruneRetention(ctx context.Context, log Logger) {
	if w.repo == nil {
		return
	}
	mediaops.Sweep(ctx, w.repo.DB(), mediaops.Ports{
		Metrics: w.retention,
		Logf:    func(msg string, err error) { w.logf(log, msg, err) },
		Infof:   func(msg string, n int) { w.infof(log, msg, n) },
	})
}

// waitForNextTick blocks until the next poll interval (refreshing the outbox
// status gauges on the same tick) and reports whether the loop should
// continue: false means ctx was cancelled.
func (w *PostgresIndexWorker) waitForNextTick(ctx context.Context, metricsTicker *time.Ticker, log Logger) bool {
	select {
	case <-ctx.Done():
		return false
	case <-metricsTicker.C:
		if err := w.RefreshOutboxStatusMetrics(ctx); err != nil {
			w.logf(log, "media outbox: status metrics refresh failed", err)
		}
		return true
	}
}

// Logger is the narrow logging port so the worker stays infrastructure-
// agnostic (the wiring passes a zap-backed adapter; tests may pass nil —
// logging is best-effort, never load-bearing).
type Logger interface {
	Info(msg string, fields ...any)
	Error(msg string, fields ...any)
}

func (w *PostgresIndexWorker) logf(log Logger, msg string, err error) {
	if log == nil {
		return
	}
	log.Error(msg, map[string]any{"error": err.Error()})
}

func (w *PostgresIndexWorker) infof(log Logger, msg string, reclaimed int) {
	if log == nil {
		return
	}
	log.Info(msg, map[string]any{"reclaimed": reclaimed})
}
