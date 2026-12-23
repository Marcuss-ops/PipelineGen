package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	ScriptGenerationTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_generation_total",
		Help: "Total number of script generation attempts",
	}, []string{"model", "language", "outcome"})

	// ScriptSubmitBlockedDuplicateTotal counts preflight/generate submissions
	// refused by the duplicate-retry budget (TP-06). A non-zero rate means an
	// operator is retrying unchanged payload bytes instead of fixing them.
	ScriptSubmitBlockedDuplicateTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_submit_blocked_duplicate_total",
		Help: "Submissions refused because the canonical payload already spent its failed-retry budget",
	})

	ScriptCacheHits = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_cache_hits_total",
		Help: "Memory gate cache hits, partitioned by level.",
	}, []string{"level", "channel_id"})

	ScriptMemoryEntries = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "script_memory_entries",
		Help: "Current row count of gemmamemory tables, by table",
	}, []string{"table"})

	ScriptNearDuplicates = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_near_duplicates_total",
		Help: "Generations flagged as near-duplicate of a prior run.",
	}, []string{"channel_id"})

	ScriptPhaseTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_phase_total",
		Help: "Total number of script phase executions",
	}, []string{"phase", "topic"})

	// ScriptFallbackUsedTotal counts every deterministic fallback applied to
	// the generated narration body. A non-zero rate signals a translation or
	// segment-validation regression that the plain word-count gate cannot see.
	ScriptFallbackUsedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_fallback_used_total",
		Help: "Total number of generated-body fallbacks applied, by bounded reason.",
	}, []string{"reason"})

	ScriptTimingProjectionSkipTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "script_timing_projection_skip_total",
		Help: "Optional phrase or entity timing anchors omitted because they were absent from captured voiceover word timing.",
	}, []string{"scene_id", "surface"})

	// ScriptPhraseImpactStageSeconds observes the Rust extractive-summary
	// worker's OWN stage timings, reported per analysis. The whole point is the
	// `embedding` stage: it is the only part of the path that is not local CPU
	// work, and without this metric a deployment can only guess whether the E5
	// passage embedder (local ONNX or HTTP) is what the run is paying for.
	// `stage` is a bounded label set: split | embedding | similarity | ranking |
	// summary | bullet | total. A worker that reports no breakdown emits no
	// sample, so absence is visible as a missing series rather than a false 0.
	ScriptPhraseImpactStageSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "script_phrase_impact_stage_seconds",
		Help:    "Rust phrase-impact worker stage duration in seconds, by stage.",
		Buckets: []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	}, []string{"stage"})

	// ── Checkpoint write-amplification instrumentation ──────────────────
	//
	// The script voiceover phase checkpoints the WHOLE GenerateResult once per
	// completed (scene, language) unit — 5 scenes × 9 languages is 45
	// serializations of the same growing document. Before that granularity can
	// be reduced (scene-complete / language-complete / phase boundary), the
	// amplification has to be MEASURABLE: attempts vs. writes, the bytes each
	// write ships to SQLite, the wall time it costs, and the hidden barrier of
	// waiting for the per-unit apply lock that no stage timer covered.
	//
	// script_checkpoint_attempt_total counts every checkpoint() call, including
	// the ones whose save fails — attempt/write divergence is the signal that
	// checkpoints are being dropped rather than deduplicated.
	ScriptCheckpointAttemptTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_checkpoint_attempt_total",
		Help: "Total number of script checkpoint attempts (one per per-unit SavePartialResult call).",
	})

	// script_checkpoint_write_total counts the attempts whose partial result
	// was persisted successfully.
	ScriptCheckpointWriteTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_checkpoint_write_total",
		Help: "Total number of script checkpoints persisted successfully.",
	})

	// script_checkpoint_bytes_total counts the serialized checkpoint payload
	// bytes written, so write amplification is visible as bytes-per-run and not
	// only as a call count.
	ScriptCheckpointBytesTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_checkpoint_bytes_total",
		Help: "Total serialized bytes written by script checkpoints.",
	})

	// ScriptCheckpointSeconds observes the duration of ONE checkpoint save
	// (repository write + semantic-bundle sidecar), excluding the apply lock.
	// Buckets are sub-second because the measured range on production runs was
	// tens to low hundreds of milliseconds.
	ScriptCheckpointSeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "script_checkpoint_seconds",
		Help:    "Wall time of one script checkpoint save (repository write + sidecar).",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	})

	// ScriptCheckpointWaitSeconds observes how long a worker waited for the
	// per-unit apply lock before it could checkpoint. The stage timer never saw
	// this wait, so contention between the scene×language workers was invisible;
	// it is the barrier this metric exists to expose.
	ScriptCheckpointWaitSeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "script_checkpoint_wait_seconds",
		Help:    "Wall time a voiceover worker waited for the per-unit apply lock before checkpointing.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
	})

	// ScriptCheckpointDebouncedTotal counts completed units that did not start
	// another repository write because the current debounce window was still
	// active (or another snapshot was in flight).
	ScriptCheckpointDebouncedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_checkpoint_debounced_total",
		Help: "Total number of per-unit checkpoint opportunities coalesced by the debounce gate.",
	})

	// ScriptCheckpointFlushTotal counts the explicit quiescent snapshots at the
	// end of translation/voiceover fan-out. These close the intentional crash
	// window without reintroducing a write for every completed unit.
	ScriptCheckpointFlushTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "script_checkpoint_flush_total",
		Help: "Total number of final quiescent checkpoint flushes after script fan-out.",
	})
)
