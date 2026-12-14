// Package performance implements the read-only performance projection for the
// script generation pipeline. It maps the canonical observability contract
// (internal/kernel/observability.RunReport), the canonical audio timing
// contract (scriptgeneration.AudioPipelineMetrics), and the runner's execution
// steps into one comparable per-job performance report.
//
// The package is deliberately read-only: it never writes timings, never
// fabricates missing values, and never adds a competing timing system. A phase
// whose canonical source is absent is reported as unmeasured (Measured=false)
// instead of being estimated.
package performance

// PerformancePhase is the canonical identifier of one comparable pipeline
// phase. It is the single registry shared by reports, CLI, tests, and any
// future API surface — phase names must not be invented at call sites.
type PerformancePhase string

const (
	PhaseScriptGemma PerformancePhase = "script_gemma"
	// PhaseScriptStage is the SCRIPT execution step wall. It is the denominator
	// for PhaseScriptGemma (a sum of concurrent Ollama calls), so it is a
	// derived comparison value and not a producer phase: it is never emitted by
	// the resolver and therefore is not part of Phases().
	PhaseScriptStage   PerformancePhase = "script_stage"
	PhaseEdgeTTS       PerformancePhase = "edge_tts"
	PhaseAudioPrepare  PerformancePhase = "audio_prepare"
	PhaseAudioPlan     PerformancePhase = "audio_plan_compile"
	PhaseRustMix       PerformancePhase = "rust_mix"
	PhaseRustEncode    PerformancePhase = "rust_encode"
	PhaseProbe         PerformancePhase = "probe"
	PhaseHash          PerformancePhase = "hash"
	PhaseUpload        PerformancePhase = "upload"
	PhaseRenderEnqueue PerformancePhase = "render_enqueue"
)

// PhaseKind says how DurationMS must be read. A wall phase is one chain of
// work that can be compared with the run's wall time. A sum phase aggregates
// calls that ran CONCURRENTLY: 45 clips at concurrency 3 can sum to more than
// the stage that contained them, so it must never be rendered as a percentage
// of wall time (that is how `script_gemma` came to look like 98% of a job whose
// real cost was the GPU render wait).
type PhaseKind string

const (
	PhaseKindWall PhaseKind = "wall"
	PhaseKindSum  PhaseKind = "sum"
)

// KindOf returns the canonical nature of a phase. It is the single owner of
// that decision: the resolver stamps it, the aggregator refuses to compute a
// wall percentage for a sum, and the text renderer labels it.
func KindOf(p PerformancePhase) PhaseKind {
	switch p {
	case PhaseScriptGemma, PhaseEdgeTTS:
		return PhaseKindSum
	default:
		return PhaseKindWall
	}
}

// Phases returns the canonical phase list in report order. Consumers that
// need a stable cross-job ordering must read this list instead of inventing
// one locally.
func Phases() []PerformancePhase {
	return []PerformancePhase{
		PhaseScriptGemma,
		PhaseEdgeTTS,
		PhaseAudioPrepare,
		PhaseAudioPlan,
		PhaseRustMix,
		PhaseRustEncode,
		PhaseProbe,
		PhaseHash,
		PhaseUpload,
		PhaseRenderEnqueue,
	}
}
