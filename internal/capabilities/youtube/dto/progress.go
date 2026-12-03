// Package dto — progress.go: the ctx-carried extraction progress channel.
//
// The extraction pipeline is long (section staging downloads, then a bounded
// fan-out that cuts and publishes every clip). Only the broker-facing job
// handler owns the *job.JobExecutionTools Progress callback, and the
// use-case package cannot import it (import cycle), so the two ends used to
// know nothing about each other: production runs showed the job pinned at 5%
// ("Job started, preparing extraction") for the whole 17-minute extraction
// while clips were finished one after another.
//
// This is the seam: the handler installs a reporter on the job ctx, the
// staging and fan-out stages report their own completion counters, and the
// handler maps the stage onto a percentage. A nil reporter (unit tests, the
// stock paths) is a no-op, so nothing depends on it being wired.
package dto

import "context"

// Progress stage identifiers. They are stable strings because they travel
// from the use-case package to the handler's mapping table.
const (
	// ProgressStageStaging counts staged source sections (the download phase).
	ProgressStageStaging = "staging"
	// ProgressStageCut counts finished per-segment clip pipelines.
	ProgressStageCut = "cutting"
)

// ProgressReporter receives incremental extraction progress. completed/total
// are within ONE stage: staging counts blocks, cutting counts segments.
type ProgressReporter func(stage string, completed, total int)

type progressReporterKey struct{}

// WithProgressReporter binds a reporter to ctx. nil is ignored so callers can
// install it unconditionally.
func WithProgressReporter(ctx context.Context, reporter ProgressReporter) context.Context {
	if ctx == nil || reporter == nil {
		return ctx
	}
	return context.WithValue(ctx, progressReporterKey{}, reporter)
}

// ReportProgress forwards one stage counter to the bound reporter. It is safe
// to call from the fan-out goroutines and is a no-op without a reporter.
func ReportProgress(ctx context.Context, stage string, completed, total int) {
	if ctx == nil {
		return
	}
	reporter, ok := ctx.Value(progressReporterKey{}).(ProgressReporter)
	if !ok || reporter == nil {
		return
	}
	reporter(stage, completed, total)
}
