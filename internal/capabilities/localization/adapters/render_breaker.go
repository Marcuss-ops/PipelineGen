package adapters

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
)

// ErrRepeatedRenderStall is returned when the same sealed plan has already
// failed twice in this process. The 2026-12-26 audit measured 13 failed
// localized renders (86.5 min) with the same clip/lang retried across jobs;
// a third identical attempt adds no information and burns another 3-5 min.
var ErrRepeatedRenderStall = errors.New("LOCALIZED_RENDER_REPEATED_STALL")

const maxRenderFailuresPerPlan = 2

// IsEndpointIncident separates a daemon/socket fault from a deterministic
// render-plan error. The former must quarantine an endpoint (SL-03) but must
// not poison the breaker for the same sealed input on a healthy socket.
func IsEndpointIncident(err error) bool {
	if err == nil {
		return false
	}
	return renderqueue.IncidentCode(err.Error()) != ""
}

type renderFailureBreaker struct {
	mu      sync.Mutex
	fails   map[string]int
	last    map[string]string
	entries int
}

func newRenderFailureBreaker() *renderFailureBreaker {
	return &renderFailureBreaker{fails: make(map[string]int), last: make(map[string]string)}
}

// Allow refuses a plan that already exhausted its identical-failure budget.
func (b *renderFailureBreaker) Allow(planID string) error {
	if b == nil || planID == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fails[planID] < maxRenderFailuresPerPlan {
		return nil
	}
	return fmt.Errorf("%w: %s failed %d times at %s; fix the plan or the asset before retrying",
		ErrRepeatedRenderStall, planID, b.fails[planID], b.last[planID])
}

// Record counts one failed phase for a plan. Entries are bounded so a long
// process cannot grow the breaker map without limit.
func (b *renderFailureBreaker) Record(planID, phase string) {
	if b == nil || planID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.fails[planID]; !ok {
		if b.entries >= 4096 {
			b.fails = make(map[string]int)
			b.last = make(map[string]string)
			b.entries = 0
		}
		b.entries++
	}
	if b.fails[planID] >= maxRenderFailuresPerPlan {
		return
	}
	if b.last[planID] != phase {
		b.fails[planID] = 0
	}
	b.fails[planID]++
	b.last[planID] = phase
}

// Reset clears a plan's failures after a successful render so a later,
// unrelated attempt is not punished for a transient past failure.
func (b *renderFailureBreaker) Reset(planID string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.fails[planID]; ok {
		delete(b.fails, planID)
		delete(b.last, planID)
		b.entries--
	}
}

// Only typed, reproducible input errors consume the sealed plan budget.
// A backend fault, cancelled admission or lack of telemetry says nothing
// about whether the same plan can succeed on a healthy worker.
func (b *renderFailureBreaker) recordPlanError(id string, err error) {
	if err == nil {
		return
	}
	for _, cause := range []error{cliprender.ErrInvalidClipPlan, cliprender.ErrClipPlanDrift, cliprender.ErrUnsupportedContract} {
		if errors.Is(err, cause) {
			b.Record(id, cause.Error())
			return
		}
	}
}
