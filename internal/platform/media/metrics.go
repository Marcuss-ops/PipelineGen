package media

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// PA §2: host-wide media admission counters. They live next to the budget so
// the gauge cannot drift from the semaphore it reports.
var (
	mediaBudgetInflight = promauto.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "media_budget_inflight",
		Help: "Media encode/cut processes currently holding a shared budget slot",
	}, func() float64 { return float64(Shared().Inflight()) })

	mediaBudgetCapacity = promauto.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "media_budget_capacity",
		Help: "Configured shared media encode/cut slot capacity",
	}, func() float64 { return float64(Shared().Capacity()) })

	mediaBudgetWaitSeconds = promauto.NewCounter(prometheus.CounterOpts{
		Name: "media_budget_wait_seconds_total",
		Help: "Total time spent waiting for a shared media budget slot",
	})
	mediaBudgetClamped = promauto.NewCounter(prometheus.CounterOpts{
		Name: "media_budget_clamped_total",
		Help: "Payload/service fan-outs narrowed by the shared media budget",
	})
)

func observeBudgetWait(started time.Time) {
	if !started.IsZero() {
		mediaBudgetWaitSeconds.Add(time.Since(started).Seconds())
	}
}

// ObserveBudgetClamp records one payload/service width that was narrowed to
// the shared capacity; callers use it when they clamp for telemetry.
func ObserveBudgetClamp() { mediaBudgetClamped.Inc() }
