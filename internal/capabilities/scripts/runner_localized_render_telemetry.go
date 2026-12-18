package scriptgeneration

import (
	"context"
	"sync"
	"time"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// localizedRenderStage aliases the canonical observability stage name owned by
// internal/kernel/observability (ticket #145). The localized render fan-out is
// an independent sibling of voiceover: it is measured from the first render
// dispatch to the join, never folded into the voiceover/TTS stage wall.
const localizedRenderStage = string(kernobs.StageLocalizedRender)

// localizedRenderClock tracks the earliest localized render dispatch in one
// voiceover phase. It is safe for concurrent use by the per-scene enqueue
// goroutines.
type localizedRenderClock struct {
	mu    sync.Mutex
	first time.Time
	last  time.Time
}

func (c *localizedRenderClock) finish(at time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if at.After(c.last) {
		c.last = at
	}
	c.mu.Unlock()
}

func (c *localizedRenderClock) FinishedAt() time.Time {
	if c == nil {
		return time.Time{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

// start records the dispatch instant, keeping the earliest one.
func (c *localizedRenderClock) start(at time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.first.IsZero() || at.Before(c.first) {
		c.first = at
	}
}

// StartedAt returns the earliest recorded dispatch instant, or zero.
func (c *localizedRenderClock) StartedAt() time.Time {
	if c == nil {
		return time.Time{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.first
}

// recordLocalizedRenderStage appends the owner-measured localized_render stage
// when at least one render was dispatched. The stage is marked Independent so
// Breakdown treats it as a sibling of voiceover (overlap is measured, never
// summed as sequential wall).
func recordLocalizedRenderStage(ctx context.Context, clock *localizedRenderClock, finished time.Time, err error) {
	if clock == nil {
		return
	}
	started := clock.StartedAt()
	if started.IsZero() {
		return
	}
	if finished.IsZero() || finished.Before(started) {
		finished = started
	}
	clock.finish(finished)
	kernobs.RecordStage(ctx, kernobs.StageInfo{
		Stage:       kernobs.StageLocalizedRender,
		Independent: true,
	}, started, finished, err)
}
