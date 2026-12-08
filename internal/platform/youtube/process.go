package youtube

import (
	"context"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
)

// ProcessRunnerAdapter is the canonical os/exec wrapper for the youtube
// domain. It bridges the application-layer ProcessRunnerPort shape
// (stdout, stderr, error) onto internal/platform/process.Run.
type ProcessRunnerAdapter struct{}

// NewProcessRunnerAdapter returns an adapter with no per-call state.
func NewProcessRunnerAdapter() *ProcessRunnerAdapter {
	return &ProcessRunnerAdapter{}
}

// maxYTDLPOutputBytes bounds ONE subprocess capture. The old 4 MB cap was
// measured against a single video: `yt-dlp --dump-json` for a 45-minute video
// is 4.5 MB, so the JSON was truncated mid-object and
// /api/clips/info answered "metadata: parse yt-dlp dump-json: unexpected end of
// JSON input" (JmUgSGAi1I8, 2026-12-08). Metadata JSON grows with the number
// of formats and chapters, so the ceiling must clear a full-length video with
// margin while still refusing a runaway process: 32 MB is ~7x the largest
// observed payload.
const maxYTDLPOutputBytes = 32 * 1024 * 1024

// Run executes a subprocess and returns its stdout/stderr verbatim.
// CombinedOutput=FALSE is the canonical behaviour: yt-dlp prints JSON
// to stdout and diagnostics to stderr and the two MUST NOT mix.
func (a *ProcessRunnerAdapter) Run(ctx context.Context, name string, args []string) (string, string, error) {
	opts := process.Options{
		Timeout:        process.DefaultTimeout,
		CombinedOutput: false,
		MaxOutputBytes: maxYTDLPOutputBytes,
	}
	res, err := process.Run(ctx, name, args, opts)
	if res == nil {
		return "", "", err
	}
	return res.Stdout, res.Stderr, err
}
