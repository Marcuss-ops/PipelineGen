package scriptgeneration

import (
	"context"
	"sync"
	"testing"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

type recordingJobStageSink struct {
	mu   sync.Mutex
	recs []job.JobStageStatus
}

func (s *recordingJobStageSink) UpsertJobStageStatus(_ context.Context, rec job.JobStageStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = append(s.recs, rec)
	return nil
}

func (s *recordingJobStageSink) ListJobStageStatuses(_ context.Context, _ string) ([]job.JobStageStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]job.JobStageStatus(nil), s.recs...), nil
}

func (s *recordingJobStageSink) last() job.JobStageStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.recs) == 0 {
		return job.JobStageStatus{}
	}
	return s.recs[len(s.recs)-1]
}

func newProgressTestRunner(t *testing.T) (*Runner, *recordingJobStageSink) {
	t.Helper()
	sink := &recordingJobStageSink{}
	r := &Runner{}
	r.SetJobStageSink(sink)
	r.bindJobStage("run-1", "job-1")
	return r, sink
}

// TestWriteJobStageProgressSuppressesRepeatedFanOutSample pins the dedupe of a
// repeated (completed,total) sample. The localized render fan-out certifies
// many units at once, and every certification projected the SAME counter: a
// single 38-unit render wrote 16 identical `render 38/38` events in six
// seconds (job_1796412624023136280_cf48e287). One row per real advance, not one
// per certification.
func TestWriteJobStageProgressSuppressesRepeatedFanOutSample(t *testing.T) {
	stageSink := &recordingJobStageSink{}
	progress := &recordingProgressSink{}
	r := &Runner{jobProgressSink: progress}
	r.SetJobStageSink(stageSink)
	r.bindJobStage("run-1", "job-1")

	for i := 0; i < 16; i++ {
		r.writeJobStageProgress(context.Background(), "run-1", job.StageRender, 38, 38)
	}
	if got := len(stageSink.recs); got != 1 {
		t.Fatalf("stage rows after 16 identical samples = %d, want 1", got)
	}
	if got := len(progress.data); got != 1 {
		t.Fatalf("progress events after 16 identical samples = %d, want 1", got)
	}

	r.writeJobStageProgress(context.Background(), "run-1", job.StageRender, 39, 39)
	if got := len(stageSink.recs); got != 2 {
		t.Fatalf("stage rows after a real advance = %d, want 2", got)
	}

	// A retry re-opens the stage with a restarted counter: the pair changes,
	// so the observation is published instead of being mistaken for a repeat.
	r.writeJobStageProgress(context.Background(), "run-1", job.StageRender, 0, 39)
	if got := len(stageSink.recs); got != 3 {
		t.Fatalf("stage rows after a re-opened stage = %d, want 3", got)
	}

	// Stages are deduped independently: a voiceover sample is not suppressed
	// because the render stage happens to carry the same counters.
	r.writeJobStageProgress(context.Background(), "run-1", job.StageVoiceover, 0, 39)
	if got := len(stageSink.recs); got != 4 {
		t.Fatalf("stage rows across two stages = %d, want 4", got)
	}
}

// TestWriteJobStageCompletedReportsFullProgress pins the terminal projection:
// a completed stage must report 100, not the 0 that was frozen on every
// successful job in the live job_stage_status table.
func TestWriteJobStageCompletedReportsFullProgress(t *testing.T) {
	r, sink := newProgressTestRunner(t)
	r.writeJobStage(context.Background(), "job-1", job.StageVoiceover, job.StageCompleted, time.Now())

	got := sink.last()
	if got.Status != job.StageCompleted || got.Progress != 100 {
		t.Fatalf("completed stage = status %q progress %d, want completed/100", got.Status, got.Progress)
	}
}

// TestWriteJobStageProgressReportsFanOut pins the running projection used by
// the TTS pool: 1 of 4 voiceovers is 25%, with the counter in Detail.
func TestWriteJobStageProgressReportsFanOut(t *testing.T) {
	r, sink := newProgressTestRunner(t)
	r.writeJobStageProgress(context.Background(), "run-1", job.StageVoiceover, 1, 4)

	got := sink.last()
	if got.Stage != job.StageVoiceover || got.Status != job.StageRunning {
		t.Fatalf("progress row = stage %q status %q, want voiceover/running", got.Stage, got.Status)
	}
	if got.Progress != 25 {
		t.Fatalf("progress = %d, want 25", got.Progress)
	}
	if got.Detail != "1/4" {
		t.Fatalf("detail = %q, want 1/4", got.Detail)
	}
}
