package observability

import (
	"sort"
	"strings"
	"time"
)

// FailureDenominatorSchemaVersion versions the failure-denominator report
// envelope (ticket #145). Additive fields bump the version; readers keep
// accepting older versions.
const FailureDenominatorSchemaVersion = 1

// FailureAttempt is one job attempt row projected by a storage reader.
// Timestamps are UTC; WallMs and cost fields are measured values (0 means not
// measured, never a fake sample).
type FailureAttempt struct {
	JobID              string
	AttemptID          string
	JobType            string
	Status             string
	ErrorCode          string
	StartedAt          time.Time
	FinishedAt         time.Time
	WallMs             int64
	SourceLanguage     string
	RequestedLanguages []string
	AudioRenderMs      int64
	TTSMs              int64
	TTSCalls           int64
	RenderWorkMs       int64
	RenderLogicalUnits int64
	// GPU measurement is present only when a resource sampler produced at
	// least two byte-counter samples with a positive window.
	GPUBytesMeasured bool
	GPUBytes         int64
	GPUWindowMS      int64
	GPUSampleCount   int
}

// FailureCauseCount is one cause bucket with both denominators.
type FailureCauseCount struct {
	Cause        string  `json:"cause"`
	Attempts     int     `json:"attempts"`
	AttemptPct   float64 `json:"attempt_pct"`
	UniqueJobs   int     `json:"unique_jobs"`
	UniqueJobPct float64 `json:"unique_job_pct"`
}

// FailureAttemptDenominator reports the PER-ATTEMPT denominator.
type FailureAttemptDenominator struct {
	TotalRows          int     `json:"total_rows"`
	TerminalAttempts   int     `json:"terminal_attempts"`
	ExcludedInProgress int     `json:"excluded_in_progress"`
	Succeeded          int     `json:"succeeded"`
	Failed             int     `json:"failed"`
	Cancelled          int     `json:"cancelled"`
	FailureRatePct     float64 `json:"failure_rate_pct"`
	Denominator        string  `json:"denominator"`
}

// FailureUniqueJobDenominator reports the UNIQUE-JOB denominator. Every job_id
// contributes exactly once; retries never inflate the denominator.
type FailureUniqueJobDenominator struct {
	UniqueJobs         int     `json:"unique_jobs"`
	TerminalJobs       int     `json:"terminal_jobs"`
	ExcludedInProgress int     `json:"excluded_in_progress"`
	SucceededJobs      int     `json:"succeeded_jobs"`
	FailedJobs         int     `json:"failed_jobs"`
	CancelledJobs      int     `json:"cancelled_jobs"`
	RetriedJobs        int     `json:"retried_jobs"`
	FailureRatePct     float64 `json:"failure_rate_pct"`
	Denominator        string  `json:"denominator"`
}

// FailureENOnlyCost reports the EN-only compute cost, summed over the terminal
// attempt of each unique EN-only job (so retries are not double billed).
type FailureENOnlyCost struct {
	UniqueJobs    int    `json:"unique_jobs"`
	WallMs        int64  `json:"wall_ms"`
	AudioRenderMs int64  `json:"audio_render_ms"`
	TTSMs         int64  `json:"tts_ms"`
	TTSCalls      int64  `json:"tts_calls"`
	RenderWorkMs  int64  `json:"render_work_ms"`
	Basis         string `json:"basis"`
}

// FailureGPUBandwidth keeps measured physical transfer bandwidth distinct from
// logical render loads: logical units are never converted into a bandwidth.
// When no sampler measured bytes, Measured=false and MBps is nil (no fake zero).
type FailureGPUBandwidth struct {
	Measured      bool     `json:"measured"`
	MBps          *float64 `json:"mbps,omitempty"`
	MeasuredBytes int64    `json:"measured_bytes"`
	WindowMs      int64    `json:"window_ms"`
	SampleCount   int      `json:"sample_count"`
	LogicalUnits  int64    `json:"logical_units"`
	Basis         string   `json:"basis"`
}

// FailureDenominatorReport is the canonical failure-denominator + cost report.
type FailureDenominatorReport struct {
	SchemaVersion int                         `json:"schema_version"`
	PerAttempt    FailureAttemptDenominator   `json:"per_attempt"`
	PerUniqueJob  FailureUniqueJobDenominator `json:"per_unique_job"`
	Causes        []FailureCauseCount         `json:"causes,omitempty"`
	ENOnlyCost    FailureENOnlyCost           `json:"en_only_cost"`
	GPUBandwidth  FailureGPUBandwidth         `json:"gpu_bandwidth"`
}

func isTerminalAttemptStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case StatusSucceeded, StatusFailed, StatusCancelled, StatusAbandoned:
		return true
	default:
		return false
	}
}

func isSuccessStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), StatusSucceeded)
}

func isFailedStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case StatusFailed, StatusAbandoned:
		return true
	default:
		return false
	}
}

func isCancelledStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), StatusCancelled)
}

func pct(part, denom int) float64 {
	if denom <= 0 {
		return 0
	}
	return float64(part) * 100 / float64(denom)
}

// BuildFailureDenominatorReport aggregates attempt rows into both denominators
// without double counting: each attempt row is counted exactly once in
// PerAttempt, each job_id exactly once in PerUniqueJob (retried jobs count as
// one job), and EN-only cost uses the terminal attempt per unique job.
func BuildFailureDenominatorReport(attempts []FailureAttempt) FailureDenominatorReport {
	report := FailureDenominatorReport{
		SchemaVersion: FailureDenominatorSchemaVersion,
		PerAttempt: FailureAttemptDenominator{
			TotalRows:   len(attempts),
			Denominator: "terminal attempt rows (SUCCEEDED/FAILED/CANCELLED/ABANDONED); RUNNING/QUEUED excluded",
		},
		PerUniqueJob: FailureUniqueJobDenominator{
			Denominator: "distinct job_id with at least one terminal attempt; retries count once",
		},
		ENOnlyCost: FailureENOnlyCost{
			Basis: "terminal attempt per unique job whose requested languages are exactly [en]",
		},
		GPUBandwidth: FailureGPUBandwidth{
			Basis: "measured resource-sample PCIe byte deltas / sample window; logical render units reported separately",
		},
	}

	type jobAgg struct {
		terminal        bool
		terminalStatus  string
		terminalAt      time.Time
		terminalAttempt FailureAttempt
		attemptCount    int
		anySuccess      bool
		lastCause       string
	}
	jobs := make(map[string]*jobAgg)
	attemptCauses := make(map[string]int)

	for _, a := range attempts {
		agg := jobs[a.JobID]
		if agg == nil {
			agg = &jobAgg{}
			jobs[a.JobID] = agg
		}
		agg.attemptCount++
		if a.RenderLogicalUnits > 0 {
			report.GPUBandwidth.LogicalUnits += a.RenderLogicalUnits
		}
		if a.GPUBytesMeasured && a.GPUWindowMS > 0 && a.GPUSampleCount >= 2 {
			report.GPUBandwidth.Measured = true
			report.GPUBandwidth.MeasuredBytes += a.GPUBytes
			report.GPUBandwidth.WindowMs += a.GPUWindowMS
			report.GPUBandwidth.SampleCount += a.GPUSampleCount
		}
		status := strings.ToUpper(strings.TrimSpace(a.Status))
		if !isTerminalAttemptStatus(status) {
			report.PerAttempt.ExcludedInProgress++
			continue
		}
		report.PerAttempt.TerminalAttempts++
		switch {
		case isSuccessStatus(status):
			report.PerAttempt.Succeeded++
			agg.anySuccess = true
		case isFailedStatus(status):
			report.PerAttempt.Failed++
			cause := strings.TrimSpace(a.ErrorCode)
			if cause == "" {
				cause = "UNCLASSIFIED"
			}
			attemptCauses[cause]++
		case isCancelledStatus(status):
			report.PerAttempt.Cancelled++
		}
		// The terminal representative of a job is its latest terminal attempt
		// (finished_at, falling back to started_at). Ties keep the first row.
		at := a.FinishedAt
		if at.IsZero() {
			at = a.StartedAt
		}
		if !agg.terminal || at.After(agg.terminalAt) {
			agg.terminal = true
			agg.terminalStatus = status
			agg.terminalAt = at
			agg.terminalAttempt = a
			if isFailedStatus(status) {
				cause := strings.TrimSpace(a.ErrorCode)
				if cause == "" {
					cause = "UNCLASSIFIED"
				}
				agg.lastCause = cause
			} else {
				agg.lastCause = ""
			}
		}
	}
	if report.PerAttempt.TerminalAttempts > 0 {
		report.PerAttempt.FailureRatePct = pct(report.PerAttempt.Failed, report.PerAttempt.TerminalAttempts)
	}

	jobCauses := make(map[string]int)
	for _, agg := range jobs {
		if agg.attemptCount > 1 {
			report.PerUniqueJob.RetriedJobs++
		}
		if !agg.terminal {
			report.PerUniqueJob.ExcludedInProgress++
			continue
		}
		report.PerUniqueJob.TerminalJobs++
		switch {
		case agg.anySuccess:
			report.PerUniqueJob.SucceededJobs++
		case isFailedStatus(agg.terminalStatus):
			report.PerUniqueJob.FailedJobs++
			if agg.lastCause != "" {
				jobCauses[agg.lastCause]++
			}
		case isCancelledStatus(agg.terminalStatus):
			report.PerUniqueJob.CancelledJobs++
		}
		// EN-only cost: requested languages exactly ["en"].
		if len(agg.terminalAttempt.RequestedLanguages) == 1 && strings.EqualFold(strings.TrimSpace(agg.terminalAttempt.RequestedLanguages[0]), "en") {
			report.ENOnlyCost.UniqueJobs++
			report.ENOnlyCost.WallMs += agg.terminalAttempt.WallMs
			report.ENOnlyCost.AudioRenderMs += agg.terminalAttempt.AudioRenderMs
			report.ENOnlyCost.TTSMs += agg.terminalAttempt.TTSMs
			report.ENOnlyCost.TTSCalls += agg.terminalAttempt.TTSCalls
			report.ENOnlyCost.RenderWorkMs += agg.terminalAttempt.RenderWorkMs
		}
	}
	report.PerUniqueJob.UniqueJobs = len(jobs)
	if report.PerUniqueJob.TerminalJobs > 0 {
		report.PerUniqueJob.FailureRatePct = pct(report.PerUniqueJob.FailedJobs, report.PerUniqueJob.TerminalJobs)
	}
	if report.GPUBandwidth.Measured && report.GPUBandwidth.WindowMs > 0 {
		mbps := float64(report.GPUBandwidth.MeasuredBytes) / 1e6 / (float64(report.GPUBandwidth.WindowMs) / 1000.0)
		report.GPUBandwidth.MBps = &mbps
	}

	causes := make(map[string]struct{})
	for c := range attemptCauses {
		causes[c] = struct{}{}
	}
	for c := range jobCauses {
		causes[c] = struct{}{}
	}
	names := make([]string, 0, len(causes))
	for c := range causes {
		names = append(names, c)
	}
	sort.Strings(names)
	for _, name := range names {
		ac := attemptCauses[name]
		jc := jobCauses[name]
		report.Causes = append(report.Causes, FailureCauseCount{
			Cause:        name,
			Attempts:     ac,
			AttemptPct:   pct(ac, report.PerAttempt.TerminalAttempts),
			UniqueJobs:   jc,
			UniqueJobPct: pct(jc, report.PerUniqueJob.TerminalJobs),
		})
	}
	return report
}
