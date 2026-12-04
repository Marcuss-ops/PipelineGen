package scriptgeneration

import (
	"context"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func snapshotReplayScenes() []Scene {
	return []Scene{
		{ID: "contesto-01", Index: 0, Text: map[Language]string{"en": "The first archive extract opens the case."}},
		{ID: "epilogo-finale-06", Index: 1, Text: map[Language]string{"en": "The epilogue closes the case."}},
	}
}

func newSnapshotReplayCoordinator(runner *Runner, req GenerateRequest) *sceneReadyCoordinator {
	// This suite owns the replay/join contract only: no TTS provider is wired,
	// so the coordinator must never demand a Project or synthesize audio.
	runner.voiceoverGen = nil
	return newSceneReadyCoordinator(context.Background(), runner, "run-retry-scene0", req, scriptpkg.ArtifactRoutingContext{}, ExecutionContext{})
}

// TestReplayPreTTSSceneTextSnapshotPopulatesCoordinator pins ticket 30: a retry
// that reuses the pre-TTS checkpoint must replay its scenes into this attempt's
// coordinator, because the streaming generator (the only other submitter) is
// not entered on that path.
func TestReplayPreTTSSceneTextSnapshotPopulatesCoordinator(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	req := defaultTestRequest()
	scenes := snapshotReplayScenes()
	coordinator := newSnapshotReplayCoordinator(runner, req)

	if err := runner.replayPreTTSSceneTextSnapshot(context.Background(), "run-retry-scene0", req, ExecutionContext{}, scenes, coordinator); err != nil {
		t.Fatalf("replayPreTTSSceneTextSnapshot: %v", err)
	}
	ordered, _, _, err := coordinator.wait(context.Background(), scenes)
	if err != nil {
		t.Fatalf("scene_ready_wait after replay failed: %v", err)
	}
	if len(ordered) != len(scenes) {
		t.Fatalf("ordered scenes = %d, want %d", len(ordered), len(scenes))
	}
	for i := range scenes {
		if ordered[i].ID != scenes[i].ID {
			t.Fatalf("scene %d = %q, want %q", i, ordered[i].ID, scenes[i].ID)
		}
	}
}

// TestSceneReadyWaitWithoutReplayReportsMissingScene0 pins the DEFECT the
// replay removes: an empty coordinator reports "missing scene 0" in zero
// seconds and consumes every retry without synthesizing anything.
func TestSceneReadyWaitWithoutReplayReportsMissingScene0(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	req := defaultTestRequest()
	scenes := snapshotReplayScenes()

	_, _, _, err := newSnapshotReplayCoordinator(runner, req).wait(context.Background(), scenes)
	if err == nil || !strings.Contains(err.Error(), "missing scene 0") {
		t.Fatalf("empty coordinator error = %v, want the missing-scene-0 failure this fix prevents", err)
	}
}
