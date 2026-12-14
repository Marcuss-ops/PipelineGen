package performance

import (
	"fmt"
	"strings"
	"text/tabwriter"
)

// RenderText returns a human-readable comparison table of the aggregate
// report: one row per phase with min/median/avg/p95/max, the percentage of
// wall time, and the number of jobs that actually measured the phase. It is a
// pure projection of the same PhaseStats the JSON carries — it never invents
// numbers, and unmeasured phases render as "-" rather than a fabricated 0.
func RenderText(r AggregatePerformanceReport) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "phase\tmin\tmedian\tavg\tp95\tmax\t% wall\tjobs")

	rows := make([]PhaseStats, 0, len(r.Phases)+1)
	rows = append(rows, r.Wall)
	rows = append(rows, r.Phases...)
	for _, s := range rows {
		label := string(s.Phase)
		isWallRow := label == ""
		if isWallRow {
			label = "wall"
		}
		if s.Kind == PhaseKindSum {
			// The name carries the unit: a sum of concurrent calls is not a
			// duration of one chain of work.
			label += " (sum)"
		}
		if s.MeasuredJobs == 0 {
			_, _ = fmt.Fprintf(w, "%s\t-\t-\t-\t-\t-\t-\t0\n", label)
			continue
		}
		pct := "-"
		if s.PctComparable || isWallRow {
			v := s.PctWall
			if isWallRow {
				v = 100
			}
			pct = formatPct(v)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\n",
			label,
			formatMS(float64(s.MinMS)),
			formatMS(float64(s.MedianMS)),
			formatMS(s.AvgMS),
			formatMS(float64(s.P95MS)),
			formatMS(float64(s.MaxMS)),
			pct,
			s.MeasuredJobs,
		)
	}
	_ = w.Flush()

	if r.ScriptStage.MeasuredJobs > 0 {
		// The denominator for the script_gemma sum. Without it the sum reads as
		// "the script is 98% of the job" even when the GPU render wait is the
		// real cost.
		_, _ = fmt.Fprintf(&b, "\nscript stage: %s wall (median) — script_gemma aggregates calls that ran concurrently\n",
			formatMS(float64(r.ScriptStage.MedianMS)))
	}

	if r.Waste.RenderRequests > 0 || r.Waste.CanonicalReencodeMS > 0 || r.Waste.BytesTransferred > 0 || r.Waste.DeliveryRetries > 0 {
		// Counts, not durations: a duplicate render is work that produced the
		// same picture twice, and it must be visible next to the phase table
		// instead of being inferred from a total.
		fmt.Fprintf(&b, "\nwaste: renders %d (unique %d, duplicate %d, cache hits %d), canonical re-encode %s, transferred %s, delivery retries %d\n",
			r.Waste.RenderRequests, r.Waste.RenderUnique, r.Waste.DuplicateRenders(),
			r.Waste.RenderCacheHits, formatMS(float64(r.Waste.CanonicalReencodeMS)),
			formatBytes(r.Waste.BytesTransferred), r.Waste.DeliveryRetries)
	}
	if r.ModelWarm.MeasuredJobs > 0 || r.CriticalPath.MeasuredJobs > 0 {
		// Two derived numbers beside the phase table: how much was paid to load
		// the model, and which chain actually gated the run. A missing
		// measurement renders as "-", never as 0.
		fmt.Fprintf(&b, "\ncritical path: %s | model warm: %s\n",
			formatStats(r.CriticalPath, "jobs"),
			formatStats(r.ModelWarm, "loads"))
	}
	if len(r.Unmeasured) > 0 {
		names := make([]string, 0, len(r.Unmeasured))
		for _, p := range r.Unmeasured {
			names = append(names, string(p))
		}
		fmt.Fprintf(&b, "\nunmeasured: %s\n", strings.Join(names, ", "))
	}
	if len(r.Skipped) > 0 {
		fmt.Fprintf(&b, "\nskipped: %d job(s) without canonical timings\n", len(r.Skipped))
		for _, s := range r.Skipped {
			fmt.Fprintf(&b, "  - %s: %s\n", s.JobID, s.Reason)
		}
	}
	return b.String()
}

// formatMS renders a millisecond value as either whole milliseconds (sub-second)
// or seconds with two decimals (≥1s), so a 31ms plan compile and an 18.36s
// inference stay readable side by side.
func formatMS(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%.0fms", ms)
	}
	return fmt.Sprintf("%.2fs", ms/1000)
}

// formatStats renders a derived PhaseStats as "median (p95, N)". An empty
// stats block renders as "-": the absence is the information.
func formatStats(s PhaseStats, unit string) string {
	if s.MeasuredJobs == 0 {
		return "-"
	}
	return fmt.Sprintf("%s median (p95 %s, %d %s)",
		formatMS(float64(s.MedianMS)), formatMS(float64(s.P95MS)), s.MeasuredJobs, unit)
}

func formatPct(p float64) string {
	return fmt.Sprintf("%.1f%%", p)
}

// formatBytes renders a byte count with the largest unit that keeps it
// readable. Zero renders as "0B" so an unmeasured transfer is not mistaken for
// a measured one.
func formatBytes(bytes int64) string {
	if bytes <= 0 {
		return "0B"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	value := float64(bytes)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%dB", bytes)
	}
	return fmt.Sprintf("%.1f%s", value, units[unit])
}
