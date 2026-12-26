package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"sync/atomic"
	"time"
)

// ScriptRenderUnits is the PA §8 measurement for render waste: freshly
// executed units vs cache hits vs failures, against requested placements.
// These are Gauges because the runner reports a CUMULATIVE snapshot on every
// progress write; a Counter would multiply the same units by the write count.
var ScriptRenderUnits = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "script_render_units",
	Help: "Latest per-run render unit snapshot by outcome",
}, []string{"outcome"})

func PublishRenderSnapshot(completed, reused, failed, total int) {
	ScriptRenderUnits.WithLabelValues("executed").Set(float64(completed))
	ScriptRenderUnits.WithLabelValues("reused").Set(float64(reused))
	ScriptRenderUnits.WithLabelValues("failed").Set(float64(failed))
	ScriptRenderUnits.WithLabelValues("placements").Set(float64(total))
}

// ScriptRenderLanes separates the requested fan-out, the width actually
// resolved by RenderWidth and the maximum number of renders observed in
// flight. A request of 6 with 3 effective lanes must be visible as such; the
// socket count alone is not capacity (SL-04).
var ScriptRenderLanes = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "script_render_lanes",
	Help: "Requested, resolved and observed localized render lane width",
}, []string{"stage"})

var (
	scriptRenderInflight    atomic.Int64
	scriptRenderInflightMax atomic.Int64
)

func PublishRenderLane(stage string, value int) {
	ScriptRenderLanes.WithLabelValues(stage).Set(float64(value))
}

// EnterRenderUnit marks one renderer.Render call in flight and returns the
// matching exit. The "observed" gauge is a high-water mark: it never drops
// with the last completed render, so a scrape sees the real peak concurrency.
func EnterRenderUnit() func() {
	current := scriptRenderInflight.Add(1)
	for {
		max := scriptRenderInflightMax.Load()
		if current <= max || scriptRenderInflightMax.CompareAndSwap(max, current) {
			break
		}
	}
	PublishRenderLane("observed", int(scriptRenderInflightMax.Load()))
	return func() {
		scriptRenderInflight.Add(-1)
	}
}

// FinalJobAssemblyPhase separates plan construction, trim/re-encode and
// remote handoff. A single "final job" duration cannot tell which of them
// dominates, which is why SL-19 could not be decided from the audit alone.
var FinalJobAssemblyPhase = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "final_job_assembly_phase_seconds",
	Help:    "Wall time of one final-job assembly sub-phase",
	Buckets: prometheus.DefBuckets,
}, []string{"phase"})

func ObserveFinalJobPhase(phase string, d time.Duration) {
	FinalJobAssemblyPhase.WithLabelValues(phase).Observe(d.Seconds())
}

// FinalJobDeliveryPhase separates the transactional completion from the
// asynchronous Drive copy, so "time to result" and "time to verified link"
// can be reported independently (SL-20).
var FinalJobDeliveryPhase = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "final_job_delivery_phase_seconds",
	Help:    "Wall time of deferred final-job delivery phases",
	Buckets: prometheus.DefBuckets,
}, []string{"phase"})

func ObserveFinalJobDelivery(phase string, d time.Duration) {
	FinalJobDeliveryPhase.WithLabelValues(phase).Observe(d.Seconds())
}

// ScriptAudioPath reports the wall time of the audio/TTS critical path with
// the renderer mode attached. A single "mix_ms" cannot distinguish a single
// pass (AAC includes the mix) from a segmented pass.
var ScriptAudioPath = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "script_audio_path_seconds",
	Help: "Latest audio path timings by renderer mode and phase",
}, []string{"mode", "phase"})

func PublishAudioPath(mode string, phase string, ms int64) {
	if ms <= 0 {
		return
	}
	ScriptAudioPath.WithLabelValues(mode, phase).Set(float64(ms) / 1000.0)
}
