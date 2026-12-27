package audio

// silence_edges.go implements the CF-03 source-side edge silence report. It
// measures the ORIGINAL clip channel before BGM/ducking, and only ever proposes
// a symmetric margin around the detected speech. Internal pauses are kept.

import (
	"fmt"
	"strconv"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SilenceInterval is one detected below-threshold interval in source time.
type SilenceInterval struct {
	StartMS int64 `json:"start_ms"`
	EndMS   int64 `json:"end_ms"`
}

// SilenceEdgeReport is the per-clip measurement and the proposed source trim.
type SilenceEdgeReport struct {
	ClipID         string            `json:"clip_id"`
	Mode           string            `json:"mode"`
	ThresholdDB    float64           `json:"threshold_db"`
	MinMS          int64             `json:"min_ms"`
	Intervals      []SilenceInterval `json:"intervals,omitempty"`
	LeadingMS      int64             `json:"leading_ms"`
	TrailingMS     int64             `json:"trailing_ms"`
	SuggestStartMS int64             `json:"suggest_start_ms"`
	SuggestEndMS   int64             `json:"suggest_end_ms"`
	Reason         string            `json:"reason,omitempty"`
}

// AnalyzeSilenceEdges parses ffmpeg silencedetect output for one source clip.
// A nil/"" spec or mode=off returns a disabled report with no trim proposal.
func AnalyzeSilenceEdges(clipID, silencedetectOutput string, sourceDurationMS int64, spec *scriptpkg.ClipSilenceEdgesSpec) (SilenceEdgeReport, error) {
	report := SilenceEdgeReport{ClipID: clipID, Mode: "off", ThresholdDB: -45, MinMS: 350}
	if spec == nil || spec.Mode == "" || spec.Mode == "off" {
		return report, nil
	}
	report.Mode = spec.Mode
	report.ThresholdDB = spec.EffectiveThresholdDB()
	report.MinMS = spec.EffectiveMinMS()
	report.SuggestStartMS = 0
	report.SuggestEndMS = sourceDurationMS
	var pending int64 = -1
	for _, line := range strings.Split(silencedetectOutput, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "silence_start:") {
			start, err := silenceFieldMS(line, "silence_start:")
			if err != nil {
				return report, err
			}
			pending = start
			continue
		}
		if strings.Contains(line, "silence_end:") {
			stop, err := silenceFieldMS(line, "silence_end:")
			if err != nil {
				return report, err
			}
			if pending >= 0 && stop-pending >= report.MinMS {
				report.Intervals = append(report.Intervals, SilenceInterval{StartMS: pending, EndMS: stop})
			}
			pending = -1
		}
	}
	if len(report.Intervals) > 0 {
		first := report.Intervals[0]
		if first.StartMS <= 1 {
			report.LeadingMS = first.EndMS - first.StartMS
			if report.Mode == "edges" && report.LeadingMS > spec.EffectiveMarginMS() {
				report.SuggestStartMS = report.LeadingMS - spec.EffectiveMarginMS()
			}
		}
		last := report.Intervals[len(report.Intervals)-1]
		if sourceDurationMS > 0 && last.EndMS >= sourceDurationMS-1 {
			report.TrailingMS = last.EndMS - last.StartMS
			if report.Mode == "edges" && report.TrailingMS > spec.EffectiveMarginMS() {
				candidate := sourceDurationMS - (report.TrailingMS - spec.EffectiveMarginMS())
				if candidate > report.SuggestStartMS {
					report.SuggestEndMS = candidate
				}
			}
		}
	}
	if report.Mode == "report" {
		report.Reason = "report-only: source window unchanged"
	}
	if report.Mode == "edges" && len(report.Intervals) == 0 {
		report.Reason = "no edge silence detected: source window unchanged"
	}
	return report, nil
}

func silenceFieldMS(line, key string) (int64, error) {
	idx := strings.Index(line, key)
	if idx < 0 {
		return 0, fmt.Errorf("silencedetect line missing %s: %q", key, line)
	}
	rest := strings.TrimSpace(line[idx+len(key):])
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, fmt.Errorf("silencedetect line has no value after %s: %q", key, line)
	}
	sec, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("silencedetect %s=%q: %w", key, fields[0], err)
	}
	return int64(sec * 1000), nil
}
