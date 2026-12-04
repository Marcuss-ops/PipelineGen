package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/ai/autotag"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"go.uber.org/zap"
)

type maintenanceJobServiceStub struct{ calls int }

func (s *maintenanceJobServiceStub) Enqueue(context.Context, *job.EnqueueRequest) (*job.Job, error) {
	s.calls++
	return &job.Job{ID: "scheduled"}, nil
}
func (s *maintenanceJobServiceStub) Get(context.Context, string) (*job.Job, error) {
	return nil, nil
}
func (s *maintenanceJobServiceStub) List(context.Context, job.Filter) ([]job.Job, error) {
	return nil, nil
}

// TestMaintenanceSweeperStepsGatesVLMOnConfig pins the idle-sweeper fix: with
// VLM disabled at the composition root the auto-tag sweeper is not registered,
// so it cannot contend with jobs for Ollama/CPU every 15 minutes.
func TestMaintenanceSweeperStepsGatesVLMOnConfig(t *testing.T) {
	deps := MaintenanceDeps{
		Config:   &config.Config{},
		Services: MaintenanceServices{Autotag: &autotag.Service{}},
		Log:      zap.NewNop(),
	}
	steps := maintenanceSweeperSteps(deps)
	if hasStep(steps, "vlm-autotag-sweeper") {
		t.Fatal("VLM sweeper must not be registered while VLM is disabled")
	}

	deps.Config.VLM.Enabled = true
	steps = maintenanceSweeperSteps(deps)
	if !hasStep(steps, "vlm-autotag-sweeper") {
		t.Fatal("VLM sweeper must be registered when VLM is enabled")
	}
}

func hasStep(steps []StartupStep, name string) bool {
	for _, step := range steps {
		if step.Name == name {
			return true
		}
	}
	return false
}

// TestMaintenanceWindowCorrelationIsStableWithinTheWindow pins the restart-safe
// dedup identity: every start inside one interval produces the same correlation
// id, and the next interval produces a different one.
func TestMaintenanceWindowCorrelationIsStableWithinTheWindow(t *testing.T) {
	base := time.Date(2026, 12, 4, 6, 0, 0, 0, time.UTC)
	first := maintenanceWindowCorrelation("backup", 6*time.Hour, base)
	sameWindow := maintenanceWindowCorrelation("backup", 6*time.Hour, base.Add(5*time.Hour+59*time.Minute))
	nextWindow := maintenanceWindowCorrelation("backup", 6*time.Hour, base.Add(6*time.Hour))
	otherLabel := maintenanceWindowCorrelation("maintenance", 6*time.Hour, base)

	if first != sameWindow {
		t.Fatalf("same window correlation = %q, want %q", sameWindow, first)
	}
	if first == nextWindow {
		t.Fatalf("next window reused correlation %q", first)
	}
	if first == otherLabel {
		t.Fatalf("different labels shared correlation %q", first)
	}
}

func TestBuildMaintenanceStepsKeepsSchedulersDeferred(t *testing.T) {
	enqueuer := &maintenanceJobServiceStub{}
	steps := BuildMaintenanceSteps(MaintenanceDeps{
		Config:   &config.Config{},
		Services: MaintenanceServices{Jobs: enqueuer},
		Log:      zap.NewNop(),
	})
	if len(steps) != 2 {
		t.Fatalf("maintenance steps = %d, want 2 scheduled maintenance steps", len(steps))
	}
	if steps[0].Name != "maintenance-scheduler-maintenance" || steps[1].Name != "maintenance-scheduler-backup" {
		t.Fatalf("scheduler order = %q, %q", steps[0].Name, steps[1].Name)
	}
	if enqueuer.calls != 0 {
		t.Fatalf("enqueued %d jobs while building startup plan; work must wait for Start", enqueuer.calls)
	}
}
