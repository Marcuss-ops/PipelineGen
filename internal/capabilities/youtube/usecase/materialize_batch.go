// Package usecase — materialize_batch.go: per-source collector for the
// post-commit text-materialization fan-out.
//
// WHY THIS EXISTS: the extraction fan-out commits one clip per segment. A
// per-clip materialize job turned a 27-segment source into 27 queued rows,
// each paying claim/lease/transition overhead for work that belongs to one
// source. The collector is created by Extract (one per request, never on the
// shared service), filled by the segment goroutines, and flushed once after
// every segment reaches terminal status. The concrete fan-out splits the
// collected items into two balanced chunks, matching the default two-lane
// text-materialize pool.
//
// godlike/07: the clips are already durable when Add runs. A broker failure
// at flush is logged by the concrete and recoverable through the operator
// backfill CLI; it must never turn a successful clip commit into a failed
// extraction.
package usecase

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

type materializeAcquire struct {
	clipID         string
	sourceLanguage string
}

type materializeBatch struct {
	port     MaterializeFanOutPort
	sourceID string

	mu       sync.Mutex
	items    []detail.MaterializeItem
	acquires []materializeAcquire
}

func newMaterializeBatch(port MaterializeFanOutPort, sourceID string) *materializeBatch {
	if port == nil {
		return nil
	}
	return &materializeBatch{port: port, sourceID: sourceID}
}

// Add records one committed clip. A clip without committed text takes the
// acquisition path later, at flush, exactly like EnqueueCommittedClip would
// have done immediately; the other clips form the batch.
func (b *materializeBatch) Add(clipID, sourceLanguage, plainText string) {
	if b == nil || b.port == nil || clipID == "" {
		return
	}
	if strings.TrimSpace(plainText) == "" {
		b.mu.Lock()
		b.acquires = append(b.acquires, materializeAcquire{
			clipID:         clipID,
			sourceLanguage: strings.TrimSpace(sourceLanguage),
		})
		b.mu.Unlock()
		return
	}
	language := strings.TrimSpace(sourceLanguage)
	if language == "" {
		// Mirrors the persistence layer: an unknown language is stored as
		// "und", so the hash must be computed on the same value or the
		// materializer's source-track check would reject the batch item.
		language = "und"
	}
	hash := string(detail.TextHash(plainText, language, detail.TextTrackTranscript))
	b.mu.Lock()
	b.items = append(b.items, detail.MaterializeItem{
		AssetID:        clipID,
		SourceLanguage: language,
		SourceTextHash: hash,
	})
	b.mu.Unlock()
}

// Flush enqueues the acquired (no-text) clips and one batch for the committed
// transcripts. It is idempotent at the broker level through the batch active
// key; a re-flush of the same source/items collapses onto the same jobs.
func (b *materializeBatch) Flush(ctx context.Context) {
	if b == nil || b.port == nil {
		return
	}
	b.mu.Lock()
	items := append([]detail.MaterializeItem(nil), b.items...)
	acquires := append([]materializeAcquire(nil), b.acquires...)
	b.mu.Unlock()
	if len(items) == 0 && len(acquires) == 0 {
		return
	}

	// The clips are durable and the extraction may have been canceled at its
	// deadline: scheduling must survive that cancellation, or a committed
	// source loses its translations with no error. The detached context is
	// still bounded: a broker/DB stall must not hold the extraction goroutine.
	if ctx == nil {
		ctx = context.Background()
	} else {
		ctx = context.WithoutCancel(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, acquire := range acquires {
		b.port.EnqueueCommittedClip(ctx, acquire.clipID, acquire.sourceLanguage, "")
	}
	if len(items) > 0 {
		b.port.EnqueueCommittedClipBatch(ctx, b.sourceID, items)
	}
}
