package renderqueue

import (
	"context"
	"strings"
	"sync"
)

// maxInFlightPerProject bounds how many render submissions one project may
// monopolize. Freed slots are naturally redistributed to other projects
// because every project has its own semaphore (RJ-19).
const maxInFlightPerProject = 2

var projectRenderSlots = struct {
	mu     sync.Mutex
	slides map[string]chan struct{}
}{slides: make(map[string]chan struct{})}

func acquireProjectRenderSlot(ctx context.Context, projectID string) (func(), error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return func() {}, nil
	}
	projectRenderSlots.mu.Lock()
	slot := projectRenderSlots.slides[projectID]
	if slot == nil {
		slot = make(chan struct{}, maxInFlightPerProject)
		projectRenderSlots.slides[projectID] = slot
	}
	projectRenderSlots.mu.Unlock()
	select {
	case slot <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-slot }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
