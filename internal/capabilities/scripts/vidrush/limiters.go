package vidrush

import (
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/concurrency"
)

// vidRushMaxParallelImageSearches bounds provider traffic across concurrently
// enriched scenes and portrait-query variants. Kept as a per-process shared
// budget (created once) but exposed as an injectable Limiter instead of a
// package-level raw channel.
const vidRushMaxParallelImageSearches = 15

var (
	vidRushLimitersOnce sync.Once
	sharedSearchLimiter *concurrency.Limiter
	sharedQueryLimiter  *concurrency.Limiter
)

func sharedVidRushLimiters() (*concurrency.Limiter, *concurrency.Limiter) {
	vidRushLimitersOnce.Do(func() {
		sharedSearchLimiter = concurrency.NewLimiter(vidRushMaxParallelImageSearches)
		sharedQueryLimiter = concurrency.NewLimiter(vidRushMaxParallelImageSearches)
	})
	return sharedSearchLimiter, sharedQueryLimiter
}

// searchLimiter returns the injected limiter when present, otherwise the
// process-wide shared one, so literal struct construction in tests keeps the
// original budget semantics.
func (s *VidRushRegistryMediaResolver) searchLimiter() *concurrency.Limiter {
	if s != nil && s.searchSlots != nil {
		return s.searchSlots
	}
	shared, _ := sharedVidRushLimiters()
	return shared
}

func (f *VidRushProviderFanout) queryLimiter() *concurrency.Limiter {
	if f != nil && f.querySlots != nil {
		return f.querySlots
	}
	_, shared := sharedVidRushLimiters()
	return shared
}
