package local

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ProgressSink is the canonical sink for persisted job progress updates.
type ProgressSink interface {
	SetProgress(ctx context.Context, jobID string, progress int, message string) error
}

type progressUpdate struct {
	pct     int
	message string
	data    json.RawMessage
}

// defaultProgressDedupeWindow is how long an update identical to the last one
// written for the same job is treated as a repeat. Heartbeats and fan-out
// certifiers publish the same percentage and message from several goroutines in
// the same second — r17b emitted `still working (0s)` five times at 19:22:27 —
// and every repeat cost a jobs.progress update plus a job_events row carrying
// no new information. The contract is one event per second per distinct update.
const defaultProgressDedupeWindow = time.Second

// flushedProgress is the last update actually written for a job, together with
// the number of identical repeats suppressed since. The count travels with the
// NEXT distinct update as `coalesced_updates`, so the timeline keeps the
// information ("this row stands for five heartbeats") without keeping the rows.
type flushedProgress struct {
	pct        int
	message    string
	at         time.Time
	suppressed int
}

// ProgressCoalesceConfig controls the in-memory coalescing window.
type ProgressCoalesceConfig struct {
	Window time.Duration
	// DedupeWindow is how long an identical (percentage, message) update is
	// suppressed after the previous write. Zero uses
	// defaultProgressDedupeWindow; a negative value disables the dedupe (every
	// Take reaches the sink).
	DedupeWindow time.Duration
}

// ProgressCoalescer batches progress writes per job ID and flushes the
// latest update on a fixed cadence. Window=0 disables batching and writes
// through immediately.
type ProgressCoalescer struct {
	sink   ProgressSink
	window time.Duration
	log    *zap.Logger

	mu      sync.Mutex
	pending map[string]progressUpdate
	last    map[string]flushedProgress
	dedupe  time.Duration
	stopCh  chan struct{}
}

func NewProgressCoalescer(sink ProgressSink, cfg ProgressCoalesceConfig, log *zap.Logger) *ProgressCoalescer {
	if cfg.Window < 0 {
		cfg.Window = 0
	}
	if cfg.DedupeWindow == 0 {
		cfg.DedupeWindow = defaultProgressDedupeWindow
	}
	return &ProgressCoalescer{
		sink:    sink,
		window:  cfg.Window,
		log:     log,
		pending: make(map[string]progressUpdate),
		last:    make(map[string]flushedProgress),
		dedupe:  cfg.DedupeWindow,
		stopCh:  make(chan struct{}),
	}
}

func (c *ProgressCoalescer) Window() time.Duration {
	if c == nil {
		return 0
	}
	return c.window
}

func (c *ProgressCoalescer) Start(ctx context.Context) {
	if c == nil || c.window == 0 {
		<-ctx.Done()
		return
	}

	ticker := time.NewTicker(c.window)
	defer ticker.Stop()

	flushAll := func() {
		batch := c.popAll()
		for jobID, update := range batch {
			if err := c.setProgress(context.Background(), jobID, update); err != nil && c.log != nil {
				c.log.Warn("progress coalescer flush failed", zap.String("job_id", jobID), zap.Error(err))
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			flushAll()
			return
		case <-c.stopCh:
			flushAll()
			return
		case <-ticker.C:
			flushAll()
		}
	}
}

func (c *ProgressCoalescer) Stop() {
	if c == nil {
		return
	}
	select {
	case <-c.stopCh:
		return
	default:
		close(c.stopCh)
	}
}

func (c *ProgressCoalescer) Take(ctx context.Context, jobID string, progress int, message string) error {
	return c.TakeData(ctx, jobID, progress, message, nil)
}

// TakeData coalesces progress while retaining the structured activity payload.
func (c *ProgressCoalescer) TakeData(ctx context.Context, jobID string, progress int, message string, data json.RawMessage) error {
	if c == nil {
		return fmt.Errorf("progress coalescer is nil")
	}
	update := progressUpdate{pct: progress, message: message, data: append(json.RawMessage(nil), data...)}
	if c.window == 0 {
		return c.setProgress(ctx, jobID, update)
	}

	c.mu.Lock()
	c.pending[jobID] = update
	c.mu.Unlock()
	return nil
}

func (c *ProgressCoalescer) setProgress(ctx context.Context, jobID string, update progressUpdate) error {
	coalesced, repeat := c.beginWrite(jobID, update)
	if repeat {
		return nil
	}
	if coalesced > 0 {
		update.data = progressUpdateWithCoalesced(update.data, coalesced)
	}
	if err := c.writeProgress(ctx, jobID, update); err != nil {
		return err
	}
	c.commitWrite(jobID, update)
	return nil
}

// beginWrite reports whether this update is a repeat of the last one written
// and, when it is not, how many identical repeats were suppressed since that
// write. It mutates only the suppressed counter.
func (c *ProgressCoalescer) beginWrite(jobID string, update progressUpdate) (coalesced int, repeat bool) {
	if c.dedupe < 0 {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, ok := c.last[jobID]
	if !ok {
		return 0, false
	}
	if prev.pct == update.pct && prev.message == update.message && time.Since(prev.at) < c.dedupe {
		prev.suppressed++
		c.last[jobID] = prev
		return 0, true
	}
	return prev.suppressed, false
}

func (c *ProgressCoalescer) commitWrite(jobID string, update progressUpdate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last[jobID] = flushedProgress{pct: update.pct, message: update.message, at: time.Now()}
}

// progressUpdateWithCoalesced annotates the payload of a distinct update with
// the number of identical repeats it replaces. Updates without a structured
// payload keep their message only: the counter needs somewhere to live, and an
// empty payload is not worth fabricating one for.
func progressUpdateWithCoalesced(data json.RawMessage, coalesced int) json.RawMessage {
	if len(data) == 0 {
		return data
	}
	var payload map[string]any
	if json.Unmarshal(data, &payload) != nil || payload == nil {
		return data
	}
	payload["coalesced_updates"] = coalesced
	encoded, err := json.Marshal(payload)
	if err != nil {
		return data
	}
	return encoded
}

func (c *ProgressCoalescer) writeProgress(ctx context.Context, jobID string, update progressUpdate) error {
	if len(update.data) > 0 {
		var payload map[string]any
		if json.Unmarshal(update.data, &payload) == nil {
			if sink, ok := c.sink.(interface {
				SetProgressData(context.Context, string, int, string, map[string]any) error
			}); ok {
				return sink.SetProgressData(ctx, jobID, update.pct, update.message, payload)
			}
		}
	}
	return c.sink.SetProgress(ctx, jobID, update.pct, update.message)
}

func (c *ProgressCoalescer) FlushJob(jobID string) (*progressUpdate, error) {
	if c == nil {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	update, ok := c.pending[jobID]
	if !ok {
		return nil, nil
	}
	delete(c.pending, jobID)
	out := update
	return &out, nil
}

func (c *ProgressCoalescer) popAll() map[string]progressUpdate {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make(map[string]progressUpdate, len(c.pending))
	for k, v := range c.pending {
		out[k] = v
	}
	c.pending = make(map[string]progressUpdate)
	return out
}
