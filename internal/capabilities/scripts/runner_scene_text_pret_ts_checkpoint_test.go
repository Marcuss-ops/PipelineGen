package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func preTTSSnapshotRun(attempts int, scenes []contract.Scene) *GenerationRun {
	return &GenerationRun{AttemptCount: attempts, Result: &contract.GenerateResult{Scenes: scenes}}
}

func generatedScene(id string) contract.Scene {
	return contract.Scene{ID: id, Text: map[Language]string{"en": "The hearing is set for 17 December."}}
}

// TestPreTTSSceneTextSnapshotReusesTextsOnRetry pins Ticket 04's checkpoint:
// attempt 2 of the same run must replay the texts attempt 1 generated instead of
// calling Gemma again (which would change every text_hash and invalidate the
// voiceover cache).
func TestPreTTSSceneTextSnapshotReusesTextsOnRetry(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	run := preTTSSnapshotRun(1, []contract.Scene{generatedScene("contesto-18"), generatedScene("epilogo-finale-3")})

	scenes, ok := runner.preTTSSceneTextSnapshot(run, defaultTestRequest(), true)
	if !ok {
		t.Fatal("a retry with generated texts must reuse the snapshot")
	}
	if len(scenes) != 2 || scenes[0].ID != "contesto-18" {
		t.Fatalf("scenes=%+v, want the 2 persisted scenes in order", scenes)
	}
}

// TestPreTTSSceneTextSnapshotRejectsUnsafeReuse pins the negative cases: no
// streaming barrier, a first attempt, an explicit force_refresh, and an
// incomplete snapshot must all fall back to real generation.
func TestPreTTSSceneTextSnapshotRejectsUnsafeReuse(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	cases := map[string]struct {
		run       *GenerationRun
		req       GenerateRequest
		streaming bool
	}{
		"batch_path":  {run: preTTSSnapshotRun(1, []contract.Scene{generatedScene("s1")}), req: defaultTestRequest(), streaming: false},
		"first_try":   {run: preTTSSnapshotRun(0, []contract.Scene{generatedScene("s1")}), req: defaultTestRequest(), streaming: true},
		"force":       {run: preTTSSnapshotRun(1, []contract.Scene{generatedScene("s1")}), req: forceRefreshRequest(), streaming: true},
		"empty_scene": {run: preTTSSnapshotRun(1, []contract.Scene{{ID: "s1", Text: map[Language]string{"en": "  "}}}), req: defaultTestRequest(), streaming: true},
		"no_result":   {run: &GenerationRun{AttemptCount: 1}, req: defaultTestRequest(), streaming: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := runner.preTTSSceneTextSnapshot(tc.run, tc.req, tc.streaming); ok {
				t.Fatalf("%s: snapshot must not be reused", name)
			}
		})
	}
}

func forceRefreshRequest() GenerateRequest {
	req := defaultTestRequest()
	req.ScriptParams.ForceRefresh = true
	return req
}
