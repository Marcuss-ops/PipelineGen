package performance

// PhaseMeasurement is one resolved phase of a single job report. Measured is
// false when the canonical source for the phase was absent or zero, in which
// case DurationMS is 0 — the report surfaces the gap instead of estimating it.
type PhaseMeasurement struct {
	Phase      PerformancePhase   `json:"phase"`
	Source     string             `json:"source"`
	DurationMS int64              `json:"duration_ms"`
	Measured   bool               `json:"measured"`
	Kind       PhaseKind          `json:"kind,omitempty"`
	Counters   map[string]float64 `json:"counters,omitempty"`
}

// UnmeasuredPhase names a phase whose canonical source was absent for a job.
// It is surfaced explicitly (with its source) so the missing instrumentation is
// visible at a glance instead of being inferred from zero durations.
type UnmeasuredPhase struct {
	Phase  PerformancePhase `json:"phase"`
	Source string           `json:"source"`
}

// WaitMeasurement projects one typed wait interval from the canonical report.
type WaitMeasurement struct {
	Kind       string `json:"kind"`
	Component  string `json:"component,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// WaitSummary aggregates the canonical wait signals. It stays out of the
// phase list on purpose: waiting is not CPU/pipeline work and must not inflate
// a phase total.
type WaitSummary struct {
	QueueMS          int64             `json:"queue_ms"`
	BlockedMS        int64             `json:"blocked_ms"`
	CompletionMS     int64             `json:"completion_ms"`
	OutboxDeliveryMS int64             `json:"outbox_delivery_ms"`
	Items            []WaitMeasurement `json:"items,omitempty"`
}

// AudioSummary is the audio-specific summary projected from the canonical
// AudioPipelineMetrics.
type AudioSummary struct {
	DurationMS int64   `json:"duration_ms"`
	RTF        float64 `json:"rtf,omitempty"`
	TTSCalls   int     `json:"tts_calls"`
	TTSScenes  int     `json:"tts_scenes"`
}

// ScriptSummary splits the SCRIPT execution step into provider inference and
// script overhead. TotalMS is the SCRIPT execution step duration;
// InferenceMS is the sum of the Ollama "generate" operations (the actual
// inference the provider owns); OverheadMS is TotalMS minus InferenceMS
// (checkpoint, scene-commit emission, input-attach overhead), clamped at zero.
type ScriptSummary struct {
	TotalMS     int64 `json:"total_ms"`
	InferenceMS int64 `json:"inference_ms"`
	OverheadMS  int64 `json:"overhead_ms"`
}

// ModelSummary is the LLM residency projection: the wall a run paid to load
// its model(s) before generating a single token. A run that never recorded a
// warm operation keeps WarmOps=0, so "no model load" and "not measured" stay
// distinguishable from the counts themselves.
type ModelSummary struct {
	WarmMS  int64 `json:"warm_ms"`
	WarmOps int   `json:"warm_operations"`
}

// CriticalPathSummary is the gating chain of the run: the longest dependency
// path through the per-scene trace (scene_timeline_critical_path.go), computed
// without summing concurrent work. Measured is false when the run persisted no
// scene timeline (older runs): a zero would read as "no critical path"
// instead of "not measured".
type CriticalPathSummary struct {
	TotalMS  int64 `json:"total_ms"`
	Measured bool  `json:"measured"`
	Stages   int   `json:"stages,omitempty"`
}

// PerformanceReport is the read-only per-job performance view.
type PerformanceReport struct {
	JobID      string             `json:"job_id"`
	WallTimeMS int64              `json:"wall_ms"`
	Script     ScriptSummary      `json:"script"`
	Phases     []PhaseMeasurement `json:"phases"`
	Unmeasured []UnmeasuredPhase  `json:"unmeasured,omitempty"`
	Waits      WaitSummary        `json:"waits"`
	Audio      AudioSummary       `json:"audio"`
	// Waste is the avoidable-work projection: duplicate renders, cache hits,
	// canonical re-encode wall, transferred bytes and delivery retries. It is
	// counted from operation rows, never summed into a phase.
	Waste WasteSummary `json:"waste"`
	// Model is the LLM residency cost (warm operations).
	Model ModelSummary `json:"model"`
	// CriticalPath is the gating dependency chain of the run.
	CriticalPath CriticalPathSummary `json:"critical_path"`
}

// PhaseStats aggregates one phase across several jobs. MeasuredJobs is the
// number of jobs whose canonical source actually populated the phase; a phase
// with zero measured jobs keeps zero-value stats rather than fabricating a
// number.
type PhaseStats struct {
	Phase        PerformancePhase `json:"phase,omitempty"`
	MeasuredJobs int              `json:"measured_jobs"`
	MinMS        int64            `json:"min_ms"`
	MedianMS     int64            `json:"median_ms"`
	AvgMS        float64          `json:"avg_ms"`
	P95MS        int64            `json:"p95_ms"`
	MaxMS        int64            `json:"max_ms"`
	PctWall      float64          `json:"pct_wall,omitempty"`
	Kind         PhaseKind        `json:"kind,omitempty"`
	// PctComparable is false for a sum phase: its duration is the aggregate of
	// concurrent calls, so a percentage of wall time would be meaningless (it
	// can exceed 100). Consumers must render "-" instead of PctWall.
	PctComparable bool `json:"pct_comparable,omitempty"`
}

// SkippedJob records a job whose canonical source could not be loaded. The
// aggregate never invents a timing for it: the reason is surfaced next to the
// job id, so one missing performance row cannot hide the other jobs' data
// (2026-12-09: `admin job-timings` failed the whole listing because one job
// had no performance row).
type SkippedJob struct {
	JobID  string `json:"job_id"`
	Reason string `json:"reason"`
}

// AggregatePerformanceReport compares several jobs. Wall aggregates the
// wall_time_ms column; PctWall on each phase is that phase's average divided
// by the wall average (times 100), so phases can be ranked against total wall
// time without double-counting waits.
type AggregatePerformanceReport struct {
	JobIDs     []string           `json:"job_ids"`
	Wall       PhaseStats         `json:"wall"`
	Phases     []PhaseStats       `json:"phases"`
	Unmeasured []PerformancePhase `json:"unmeasured,omitempty"`
	Skipped    []SkippedJob       `json:"skipped_jobs,omitempty"`
	// ScriptStage is the wall of the SCRIPT execution step across the compared
	// jobs. It is the honest companion of PhaseScriptGemma: the sum says how
	// much provider inference ran, this says how long the stage that contained
	// it actually took.
	ScriptStage PhaseStats `json:"script_stage"`
	// Waste sums the per-job avoidable-work projection across the compared
	// jobs. Counts add; nothing is averaged, because "1.4 duplicate renders"
	// would be a number that cannot exist.
	Waste WasteSummary `json:"waste"`
	// ModelWarm aggregates the warm-operation wall of the jobs that measured
	// it. A job with no warm operation is NOT a zero: it simply does not
	// contribute, so MeasuredJobs says how many did.
	ModelWarm PhaseStats `json:"model_warm"`
	// CriticalPath aggregates the critical-chain total of the jobs whose scene
	// timeline was persisted.
	CriticalPath PhaseStats `json:"critical_path"`
}
