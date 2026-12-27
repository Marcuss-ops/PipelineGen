package script

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"
)

// runParallel executes independent collector functions under a bounded
// errgroup. Each branch gets its own derived timeout so one slow reader cannot
// stall the rest of the preflight (SG-05).
func runParallel(ctx context.Context, timeout time.Duration, limit int, fns []func(context.Context) error) error {
	if len(fns) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = 4
	}
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(limit)
	for _, fn := range fns {
		collector := fn
		group.Go(func() error {
			if timeout <= 0 {
				return collector(groupCtx)
			}
			branchCtx, cancel := context.WithTimeout(groupCtx, timeout)
			defer cancel()
			return collector(branchCtx)
		})
	}
	return group.Wait()
}
