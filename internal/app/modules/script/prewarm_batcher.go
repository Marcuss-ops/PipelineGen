package script

// prewarm_batcher.go turns the initial asset set and the streamed overlay
// artifacts into a small number of cache-only prewarm requests. One HTTP call
// per certified overlay would multiply control-plane traffic while the render
// is running; batching keeps the speculative path quiet and preserves the
// same worker/cache semantics.

import (
	"context"
	"errors"
	"fmt"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

const (
	// finalJobPrewarmBatchSize is the ordinary request size. The Master's
	// 500-asset limit is a safety cap, not a target.
	finalJobPrewarmBatchSize = 16
	// finalJobPrewarmFlushDelay bounds how long a partial batch waits for
	// company. It is small enough that the first overlay reaches the worker
	// long before FINALIZE and large enough to coalesce a render burst.
	finalJobPrewarmFlushDelay = 200 * time.Millisecond
	// finalJobPrewarmRequestTimeout covers one enqueue call only; the bytes
	// download afterwards on the worker.
	finalJobPrewarmRequestTimeout = 20 * time.Second
	// finalJobPrewarmRunTTL retires a run's batcher after its last offer.
	finalJobPrewarmRunTTL = 30 * time.Minute
	// finalJobPrewarmFailureLimit disables the speculative path for a run
	// after repeated rejection. PREPARE remains the source of truth.
	finalJobPrewarmFailureLimit = 3
	// finalJobPrewarmMaxInFlight is the shared burst ceiling. The old batcher
	// launched one goroutine per full batch, so a render burst could put a
	// dozen requests on the Master at once and earn HTTP 429 (ticket
	// asset-semantic-hardening/05). Two is enough to keep the cache warm
	// without competing with the assembly path.
	finalJobPrewarmMaxInFlight = 2
	// A 429 is not a permanent failure: honour Retry-After when present, but
	// never sleep longer than this inside the speculative path.
	finalJobPrewarmRetryAfterFallback = time.Second
	finalJobPrewarmRetryAfterMax      = 30 * time.Second
)

// finalJobPrewarmInflight is process-wide on purpose: several runs on one
// Producer must share the Master's rate budget, not each get their own two
// slots.
var finalJobPrewarmInflight = make(chan struct{}, finalJobPrewarmMaxInFlight)

// finalJobPrewarmRefresher re-reads the current identity of the sources in one
// rejected batch. It is keyed by the SHA-256 that was rejected, so the batcher
// can resend ONLY an identity that actually changed.
type finalJobPrewarmRefresher func(context.Context, []remotejob.AssetPrewarmItem) map[string]remotejob.AssetPrewarmItem

type finalJobPrewarmBatcher struct {
	client   *remotejob.Client
	runID    string
	workerID string
	maxBytes int64
	refresh  finalJobPrewarmRefresher

	mu      sync.Mutex
	pending []remotejob.AssetPrewarmItem
	seen    map[string]struct{}
	// offered is every identity handed to the Master in this run, kept even
	// after the batch is flushed so handoff_metrics can compare it with the
	// FINALIZE runtime assets. offeredDrive maps a Drive id to the offered SHA.
	offered      map[string]int64
	offeredDrive map[string]string
	bytes        int64
	seq          int
	timer        *time.Timer
	failures     int
	// policySuppressed pauses equivalent batches after the Master reports a
	// missing source policy. A successful capability check clears it.
	policySuppressed bool
	disabled         bool
	lastUsed         time.Time
}

func newFinalJobPrewarmBatcher(client *remotejob.Client, runID, workerID string, maxBytes int64, refresh finalJobPrewarmRefresher) *finalJobPrewarmBatcher {
	return &finalJobPrewarmBatcher{
		client: client, runID: runID, workerID: workerID, maxBytes: maxBytes, refresh: refresh,
		seen: make(map[string]struct{}), offered: make(map[string]int64), offeredDrive: make(map[string]string), lastUsed: time.Now(),
	}
}

func (b *finalJobPrewarmBatcher) touch() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.lastUsed = time.Now()
	b.mu.Unlock()
}

func (b *finalJobPrewarmBatcher) idleSince() time.Time {
	if b == nil {
		return time.Time{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastUsed
}

// offer queues one immutable source. Deduplication is per run and by SHA-256:
// a repeated overlay or a stock clip already in the initial set is not sent
// twice. A full batch flushes immediately; a partial batch waits at most
// finalJobPrewarmFlushDelay.
func (b *finalJobPrewarmBatcher) offer(parent context.Context, item remotejob.AssetPrewarmItem) {
	if b == nil || b.client == nil || b.workerID == "" {
		return
	}
	item.SHA256 = strings.ToLower(strings.TrimSpace(item.SHA256))
	if len(item.SHA256) != 64 || item.SizeBytes <= 0 {
		return
	}
	drive := strings.TrimSpace(item.DriveFileID)
	source := strings.TrimSpace(item.SourceURI)
	if drive == "" && source == "" {
		return
	}
	if drive != "" {
		// One locator per asset. The Drive id is the stronger identity; the
		// public URL is redundant and the client rejects the pair.
		source = ""
	}
	item.DriveFileID = drive
	item.SourceURI = source
	item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
	if item.Kind == "" {
		item.Kind = "video"
	}
	if b.maxBytes > 0 && item.SizeBytes > b.maxBytes && len(b.pending) > 0 {
		return
	}

	b.mu.Lock()
	if b.disabled || b.policySuppressed {
		b.mu.Unlock()
		return
	}
	if _, exists := b.seen[item.SHA256]; exists {
		b.mu.Unlock()
		return
	}
	if b.maxBytes > 0 && b.bytes+item.SizeBytes > b.maxBytes && len(b.pending) > 0 {
		b.mu.Unlock()
		b.flush(parent)
		b.mu.Lock()
		if b.disabled {
			b.mu.Unlock()
			return
		}
	}
	b.seen[item.SHA256] = struct{}{}
	b.recordOfferedLocked(item)
	b.pending = append(b.pending, item)
	b.bytes += item.SizeBytes
	b.lastUsed = time.Now()
	shouldFlush := len(b.pending) >= finalJobPrewarmBatchSize
	if !shouldFlush && b.timer == nil {
		b.timer = time.AfterFunc(finalJobPrewarmFlushDelay, func() { b.flush(parent) })
	}
	b.mu.Unlock()
	if shouldFlush {
		b.flush(parent)
	}
}

// flush sends the current batch on a detached, bounded context. It is safe to
// call from the timer, from a full batch, and from the initial warm path.
func (b *finalJobPrewarmBatcher) flush(parent context.Context) {
	if b == nil || b.client == nil {
		return
	}
	b.mu.Lock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	if b.disabled || len(b.pending) == 0 {
		b.mu.Unlock()
		return
	}
	items := b.pending
	b.pending = nil
	b.bytes = 0
	b.seq++
	requestID := prewarmBatchRequestID(b.runID, b.workerID, b.seq)
	b.lastUsed = time.Now()
	b.mu.Unlock()

	concurrent.SafeGo("internal/app/modules/script/prewarm_batcher.go:196", func() {
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), finalJobPrewarmRequestTimeout)
		defer cancel()
		started := time.Now()
		// Master CAS prewarm (RemoteMasterWorker ticket 03): push only the
		// blobs the Master reports missing, before the worker prewarm. Best
		// effort: a Master without the CAS endpoints degrades to this same
		// worker prewarm path.
		b.pushCAS(ctx, items)
		receipt, err := b.prewarmWithRetry(ctx, remotejob.AssetPrewarmRequest{
			RequestID: requestID, WorkerID: b.workerID, Assets: items,
		})
		acceptedRequestID := requestID
		refreshed := 0
		if errors.Is(err, remotejob.ErrAssetPrewarmContentConflict) {
			fresh := b.refreshAfterConflict(ctx, items)
			refreshed = len(fresh)
			if refreshed > 0 {
				// A 409 says the submitted identity is stale. Resend ONLY the
				// items whose SHA-256 or size actually changed; replaying an
				// unchanged identity would reproduce the same conflict.
				acceptedRequestID = prewarmRefreshRequestID(b.runID, b.workerID, b.seq)
				receipt, err = b.prewarmWithRetry(ctx, remotejob.AssetPrewarmRequest{
					RequestID: acceptedRequestID, WorkerID: b.workerID, Assets: fresh,
				})
			}
		}
		if err != nil {
			if errors.Is(err, remotejob.ErrAssetPrewarmPolicyMissing) {
				// Configuration fault for this origin: refreshing signed URLs
				// or replaying equivalent batches cannot help. Keep the run
				// alive on the PREPARE path and wait for a positive check.
				log.Printf("asset prewarm source policy missing (best effort) run_id=%s request=%s assets=%d err=%v",
					b.runID, requestID, len(items), err)
				b.mu.Lock()
				b.policySuppressed = true
				b.mu.Unlock()
				return
			}
			if prewarmTooManyRequests(err) {
				// A rate-limit burst is not evidence that prewarm is broken.
				// Leave the feature enabled and let the next batch try again;
				// disabling it would lose the cache warm for the whole run.
				log.Printf("asset prewarm rate-limited (best effort) run_id=%s request=%s assets=%d err=%v",
					b.runID, requestID, len(items), err)
				return
			}
			log.Printf("asset prewarm request failed (best effort) run_id=%s request=%s assets=%d refreshed=%d err=%v",
				b.runID, requestID, len(items), refreshed, err)
			b.mu.Lock()
			b.failures++
			if b.failures >= finalJobPrewarmFailureLimit {
				b.disabled = true
			}
			b.mu.Unlock()
			return
		}
		log.Printf("asset prewarm accepted by Master run_id=%s request=%s worker=%s assets=%d certifications=%d refreshed=%d wall_ms=%d",
			b.runID, acceptedRequestID, b.workerID, receipt.QueuedAssets, receipt.CertificationsQueued, refreshed, time.Since(started).Milliseconds())
		b.mu.Lock()
		b.failures = 0
		b.mu.Unlock()
	})
}

// prewarmWithRetry sends one batch inside the shared in-flight ceiling. A 429
// is retried once after its Retry-After hint (bounded); any other error is
// returned unchanged so the caller can apply its existing policy.
func (b *finalJobPrewarmBatcher) prewarmWithRetry(ctx context.Context, request remotejob.AssetPrewarmRequest) (remotejob.AssetPrewarmReceipt, error) {
	receipt, err := b.prewarmOnce(ctx, request)
	if !prewarmTooManyRequests(err) {
		return receipt, err
	}
	delay := prewarmRetryAfter(err)
	log.Printf("asset prewarm throttled by Master run_id=%s request=%s retry_after=%s",
		b.runID, request.RequestID, delay)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return receipt, ctx.Err()
	case <-timer.C:
	}
	return b.prewarmOnce(ctx, request)
}

func (b *finalJobPrewarmBatcher) prewarmOnce(ctx context.Context, request remotejob.AssetPrewarmRequest) (remotejob.AssetPrewarmReceipt, error) {
	select {
	case finalJobPrewarmInflight <- struct{}{}:
		defer func() { <-finalJobPrewarmInflight }()
	case <-ctx.Done():
		return remotejob.AssetPrewarmReceipt{}, ctx.Err()
	}
	return b.client.PrewarmAssets(ctx, request)
}

func prewarmTooManyRequests(err error) bool {
	var statusErr *remotejob.HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusTooManyRequests
}

func prewarmRetryAfter(err error) time.Duration {
	var statusErr *remotejob.HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.RetryAfter <= 0 {
		return finalJobPrewarmRetryAfterFallback
	}
	if statusErr.RetryAfter > finalJobPrewarmRetryAfterMax {
		return finalJobPrewarmRetryAfterMax
	}
	return statusErr.RetryAfter
}

// recordOfferedLocked records one accepted identity for handoff metrics. The
// caller holds b.mu.
func (b *finalJobPrewarmBatcher) recordOfferedLocked(item remotejob.AssetPrewarmItem) {
	if b.offered == nil {
		b.offered = make(map[string]int64)
	}
	b.offered[item.SHA256] = item.SizeBytes
	if drive := strings.TrimSpace(item.DriveFileID); drive != "" {
		if b.offeredDrive == nil {
			b.offeredDrive = make(map[string]string)
		}
		b.offeredDrive[drive] = item.SHA256
	}
}

// offeredSnapshot returns the identities already offered to the Master. The
// maps are copies: callers must not read the batcher's state after the lock is
// released.
func (b *finalJobPrewarmBatcher) offeredSnapshot() (int, int64, map[string]int64, map[string]string) {
	if b == nil {
		return 0, 0, nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	shas := make(map[string]int64, len(b.offered))
	var total int64
	for sha, size := range b.offered {
		shas[sha] = size
		total += size
	}
	drives := make(map[string]string, len(b.offeredDrive))
	for drive, sha := range b.offeredDrive {
		drives[drive] = sha
	}
	return len(shas), total, shas, drives
}

// refreshAfterConflict asks the wired refresher for the current identity of a
// rejected batch and keeps only the items whose SHA-256 or size changed. An
// item that still has the submitted identity is dropped: retrying it with the
// old values is exactly the behaviour the 409 forbids.
func (b *finalJobPrewarmBatcher) refreshAfterConflict(ctx context.Context, sent []remotejob.AssetPrewarmItem) []remotejob.AssetPrewarmItem {
	if b == nil || b.refresh == nil || len(sent) == 0 {
		return nil
	}
	refreshed := b.refresh(ctx, sent)
	if len(refreshed) == 0 {
		return nil
	}
	out := make([]remotejob.AssetPrewarmItem, 0, len(sent))
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, old := range sent {
		item, ok := refreshed[old.SHA256]
		if !ok {
			continue
		}
		item.SHA256 = strings.ToLower(strings.TrimSpace(item.SHA256))
		if len(item.SHA256) != 64 || item.SizeBytes <= 0 {
			continue
		}
		if item.SHA256 == old.SHA256 && item.SizeBytes == old.SizeBytes {
			continue
		}
		if _, exists := b.seen[item.SHA256]; exists {
			continue
		}
		b.seen[item.SHA256] = struct{}{}
		b.recordOfferedLocked(item)
		out = append(out, item)
	}
	return out
}

// pushCAS offers the batch's content-addressed blobs to the Master CAS before
// the worker prewarm runs. Only items with an HTTPS source can be pushed by
// this host (a Drive-only stock item is fetched by the Master itself); the
// Master answers which SHA-256 it lacks and only those are streamed. Best
// effort by contract: any failure is logged and the worker prewarm continues.
func (b *finalJobPrewarmBatcher) pushCAS(ctx context.Context, items []remotejob.AssetPrewarmItem) {
	if b == nil || b.client == nil || len(items) == 0 {
		return
	}
	refs := make([]remotejob.CASBlobRef, 0, len(items))
	bySHA := make(map[string]remotejob.AssetPrewarmItem, len(items))
	for _, item := range items {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.SourceURI)), "https://") {
			continue
		}
		refs = append(refs, remotejob.CASBlobRef{SHA256: item.SHA256, SizeBytes: item.SizeBytes})
		bySHA[item.SHA256] = item
	}
	if len(refs) == 0 {
		return
	}
	missing, err := b.client.MissingBlobs(ctx, refs)
	if err != nil {
		if !errors.Is(err, remotejob.ErrCASUnsupported) {
			log.Printf("master cas missing-check failed (best effort) run_id=%s assets=%d err=%v", b.runID, len(refs), err)
		}
		return
	}
	pushed := 0
	for _, sha := range missing {
		item, ok := bySHA[sha]
		if !ok {
			continue
		}
		if err := b.pushOneCAS(ctx, item); err != nil {
			if errors.Is(err, remotejob.ErrCASUnsupported) {
				return
			}
			log.Printf("master cas put failed (best effort) run_id=%s sha=%s err=%v", b.runID, sha, err)
			continue
		}
		pushed++
	}
	if pushed > 0 {
		log.Printf("master cas warm run_id=%s checked=%d missing=%d pushed=%d", b.runID, len(refs), len(missing), pushed)
	}
}

func (b *finalJobPrewarmBatcher) pushOneCAS(ctx context.Context, item remotejob.AssetPrewarmItem) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.SourceURI, nil)
	if err != nil {
		return err
	}
	resp, err := b.client.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("source fetch HTTP %d", resp.StatusCode)
	}
	return b.client.PutBlob(ctx, item.SHA256, item.SizeBytes, resp.Body)
}

// ClearPolicySuppression re-opens the speculative prewarm path after a
// positive capability check. It never re-enables a batcher disabled by
// repeated non-policy failures.
func (b *finalJobPrewarmBatcher) ClearPolicySuppression() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.policySuppressed = false
	b.mu.Unlock()
}
