package maintenance

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"

	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

type fakePressure int

func (f fakePressure) ActiveForegroundJobs(context.Context) (int, error) { return int(f), nil }

type fakeLister []kerneljob.Job

func (f fakeLister) List(context.Context, kerneljob.Filter) ([]kerneljob.Job, error) {
	return append([]kerneljob.Job(nil), f...), nil
}

func newGateService(pressure int, freeBytes int64, now func() time.Time) *Service {
	return &Service{
		log:           zap.NewNop(),
		foreground:    fakePressure(pressure),
		diskFree:      func() (int64, error) { return freeBytes, nil },
		now:           now,
		maxDeferral:   30 * time.Minute,
		deferralDelay: 5 * time.Minute,
	}
}

func TestMaintenanceHandleJobDefersWhileForegroundActive(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc := newGateService(1, 100<<30, func() time.Time { return now })
	svc.runCleanup = func(context.Context, bool, bool) (map[string]any, error) {
		t.Fatal("cleanup ran while a foreground production was active")
		return nil, nil
	}
	_, err := svc.HandleJob(context.Background(), &appjobs.Job{
		ID: "job-1", Payload: []byte(`{"label":"maintenance"}`),
	}, &appjobs.JobTools{})
	deferral, ok := kerneljob.AsDeferral(err)
	if !ok {
		t.Fatalf("error = %v, want a job deferral", err)
	}
	if deferral.Delay != 5*time.Minute {
		t.Fatalf("deferral delay = %s, want 5m", deferral.Delay)
	}
}

func TestMaintenanceHandleJobRunsUnderEmergencyLowDiskDespiteForeground(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc := newGateService(1, 1<<30, func() time.Time { return now })
	ran := false
	svc.runCleanup = func(context.Context, bool, bool) (map[string]any, error) {
		ran = true
		return map[string]any{"ok": true}, nil
	}
	results, err := svc.HandleJob(context.Background(), &appjobs.Job{
		ID: "job-2", Payload: []byte(`{"label":"maintenance"}`),
	}, &appjobs.JobTools{})
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !ran || results["ok"] != true {
		t.Fatalf("cleanup did not run under emergency disk: ran=%v results=%v", ran, results)
	}
}

func TestMaintenanceHandleJobAntiStarvationAfterMaxDeferral(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc := newGateService(1, 100<<30, func() time.Time { return now })
	if !svc.shouldDefer(context.Background(), "maintenance") {
		t.Fatal("first check must defer while foreground is active")
	}
	now = now.Add(29 * time.Minute)
	if !svc.shouldDefer(context.Background(), "maintenance") {
		t.Fatal("deferral must hold before MaxDeferral")
	}
	now = now.Add(2 * time.Minute)
	if svc.shouldDefer(context.Background(), "maintenance") {
		t.Fatal("cleanup must be admitted after MaxDeferral (anti-starvation)")
	}
}

func TestMaintenanceHandleJobRunsWithoutForegroundPressure(t *testing.T) {
	svc := newGateService(0, 100<<30, time.Now)
	ran := false
	svc.runCleanup = func(context.Context, bool, bool) (map[string]any, error) {
		ran = true
		return nil, nil
	}
	if _, err := svc.HandleJob(context.Background(), &appjobs.Job{
		ID: "job-3", Payload: []byte(`{"label":"maintenance"}`),
	}, &appjobs.JobTools{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !ran {
		t.Fatal("cleanup did not run without foreground pressure")
	}
}

func TestForegroundPressureExcludesEssentialSweepers(t *testing.T) {
	for _, essential := range []string{"stale-job-sweeper", "system.cleanup", "script-run-reconciliation", "deletion-reconciler", "orphan-sweeper"} {
		if IsForegroundJobType(essential) {
			t.Fatalf("%q was classified as foreground pressure; essential sweeps must never be deferred", essential)
		}
	}
	for _, foreground := range []string{"script.generate", "clip.render", "voiceover.generate_item"} {
		if !IsForegroundJobType(foreground) {
			t.Fatalf("%q was not classified as foreground pressure", foreground)
		}
	}
}

func TestJobListerPressureCountsOnlyForegroundTypes(t *testing.T) {
	reader := NewJobListerPressure(fakeLister{
		{ID: "fg-1", Type: "script.generate"},
		{ID: "fg-2", Type: "clip.render"},
		{ID: "bg-1", Type: "system.cleanup"},
		{ID: "bg-2", Type: "stale-job-sweeper"},
	})
	active, err := reader.ActiveForegroundJobs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if active != 2 {
		t.Fatalf("active foreground = %d, want 2", active)
	}
}

func TestForegroundPressureErrorFailsOpen(t *testing.T) {
	svc := &Service{
		log:        zap.NewNop(),
		foreground: failingPressure{},
		diskFree:   func() (int64, error) { return 100 << 30, nil },
		now:        time.Now,
	}
	if svc.shouldDefer(context.Background(), "maintenance") {
		t.Fatal("a failed pressure read must not block maintenance forever")
	}
}

type failingPressure struct{}

func (failingPressure) ActiveForegroundJobs(context.Context) (int, error) {
	return 0, errors.New("jobs plane unavailable")
}
