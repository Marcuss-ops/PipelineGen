package observability

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// benchmarkBreakdownReport145 builds the deterministic 90-scene shape used by
// the ticket #145 cost model. It is a LOCAL telemetry benchmark: no GPU, no
// network and no live wave. The live 90-scene cold/warm run is a separate
// operational acceptance item and is not claimed by these numbers.
func benchmarkBreakdownReport145(scenes int) RunReport {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	stages := make([]StageReport, 0, scenes+5)
	stage := func(name string, startS, endS int64, independent bool) StageReport {
		return StageReport{
			ObservationID: name,
			Name:          name,
			Status:        StageStatusCompleted,
			Independent:   independent,
			StartedAt:     base.Add(time.Duration(startS) * time.Second),
			FinishedAt:    base.Add(time.Duration(endS) * time.Second),
			DurationMs:    (endS - startS) * 1000,
			Attempts:      1,
		}
	}
	stages = append(stages, stage(string(StageRunVoiceover), 0, 25, false))
	for i := 0; i < scenes; i++ {
		start := int64(5 + i*20)
		stages = append(stages, stage(fmt.Sprintf("localized_render/scene-%02d", i), start, start+20, true))
	}
	stages = append(stages,
		stage(string(StageRunAudioCompile), 25, 145, true),
		stage(string(StageRunFinalJob), 5+int64(scenes)*20, 5+int64(scenes)*20+180, false),
	)
	wall := 5 + int64(scenes)*20 + 180
	return RunReport{
		SchemaVersion: RunReportSchemaVersion,
		RunID:         "bench-145",
		JobID:         "job-145",
		AttemptID:     "attempt-145",
		Status:        StatusSucceeded,
		StartedAt:     base,
		FinishedAt:    base.Add(time.Duration(wall) * time.Second),
		WallTimeMs:    wall * 1000,
		Stages:        stages,
	}
}

func BenchmarkRunReportBreakdown90Scenes(b *testing.B) {
	report := benchmarkBreakdownReport145(90)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = report.Breakdown()
	}
}

// Warm JSON encoding: the same versioned report is re-encoded after the first
// iteration, modeling the reporting cache path rather than a cold ingestion.
func BenchmarkRunReportMarshal90Scenes(b *testing.B) {
	report := benchmarkBreakdownReport145(90)
	_ = report.Breakdown()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(report); err != nil {
			b.Fatal(err)
		}
	}
}
