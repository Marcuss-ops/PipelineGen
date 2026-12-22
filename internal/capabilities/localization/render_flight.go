package localization

import (
	"context"
	"time"
)

// renderFlight serializes the cache lookup, render, and cache store for one
// byte variant. The reference count removes idle entries from the registry.
type renderFlight struct {
	permit chan struct{}
	refs   int
}

func (r *LocalizedClipRenderer) acquireRenderFlight(ctx context.Context, key string) (func(), error) {
	r.flightMu.Lock()
	if r.flights == nil {
		r.flights = make(map[string]*renderFlight)
	}
	flight := r.flights[key]
	contended := flight != nil && flight.refs > 0
	if flight == nil {
		flight = &renderFlight{permit: make(chan struct{}, 1)}
		flight.permit <- struct{}{}
		r.flights[key] = flight
	}
	flight.refs++
	r.flightMu.Unlock()

	started := time.Now()
	select {
	case <-flight.permit:
		if contended {
			LocalizedRenderInflightWaitSeconds.Observe(time.Since(started).Seconds())
			LocalizedRenderInflightWaitTotal.WithLabelValues("acquired").Inc()
		}
		return func() {
			flight.permit <- struct{}{}
			r.releaseRenderFlight(key, flight)
		}, nil
	case <-ctx.Done():
		if contended {
			LocalizedRenderInflightWaitSeconds.Observe(time.Since(started).Seconds())
			LocalizedRenderInflightWaitTotal.WithLabelValues("cancelled").Inc()
		}
		r.releaseRenderFlight(key, flight)
		return nil, ctx.Err()
	}
}

func (r *LocalizedClipRenderer) releaseRenderFlight(key string, flight *renderFlight) {
	r.flightMu.Lock()
	flight.refs--
	if flight.refs == 0 {
		delete(r.flights, key)
	}
	r.flightMu.Unlock()
}
