package scriptgeneration

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestMarkSceneTTSWindowUnionsLanguageWindows(t *testing.T) {
	scene := &contract.Scene{ID: "scene-1"}

	firstStart := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	firstDone := firstStart.Add(1200 * time.Millisecond)
	markSceneTTSWindow(scene, firstStart, firstDone)

	// A second language finishes later but started earlier (parallel workers):
	// the scene keeps the earliest start and the latest completion.
	secondStart := firstStart.Add(-250 * time.Millisecond)
	secondDone := firstDone.Add(600 * time.Millisecond)
	markSceneTTSWindow(scene, secondStart, secondDone)

	if !scene.TTSStartedAt.Equal(secondStart) {
		t.Fatalf("TTSStartedAt = %v, want earliest start %v", scene.TTSStartedAt, secondStart)
	}
	if !scene.TTSCompletedAt.Equal(secondDone) {
		t.Fatalf("TTSCompletedAt = %v, want latest completion %v", scene.TTSCompletedAt, secondDone)
	}

	// A later window that ends sooner must not shorten the recorded completion,
	// and a zero bound must never overwrite a real one.
	markSceneTTSWindow(scene, firstDone, firstDone)
	if !scene.TTSStartedAt.Equal(secondStart) || !scene.TTSCompletedAt.Equal(secondDone) {
		t.Fatalf("window shrank to %v..%v", scene.TTSStartedAt, scene.TTSCompletedAt)
	}
	markSceneTTSWindow(scene, time.Time{}, time.Time{})
	if !scene.TTSStartedAt.Equal(secondStart) || !scene.TTSCompletedAt.Equal(secondDone) {
		t.Fatalf("zero window overwrote a recorded one: %v..%v", scene.TTSStartedAt, scene.TTSCompletedAt)
	}
}

func TestSceneTTSTimestampsAreOmittedWhenUnset(t *testing.T) {
	unset, err := json.Marshal(contract.Scene{ID: "scene-unset"})
	if err != nil {
		t.Fatalf("marshal unset scene: %v", err)
	}
	for _, key := range []string{"tts_started_at", "tts_completed_at", "text_ready_at", "translation_started_at"} {
		if strings.Contains(string(unset), key) {
			t.Fatalf("unset scene exposed %q: %s", key, unset)
		}
	}
	if strings.Contains(string(unset), "0001-01-01") {
		t.Fatalf("zero time serialized into the scene: %s", unset)
	}

	started := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	set, err := json.Marshal(contract.Scene{
		ID: "scene-set", TTSStartedAt: started, TTSCompletedAt: started.Add(time.Second),
	})
	if err != nil {
		t.Fatalf("marshal set scene: %v", err)
	}
	if !strings.Contains(string(set), `"tts_started_at":"2026-12-06T09:00:00Z"`) {
		t.Fatalf("recorded TTS start missing from scene JSON: %s", set)
	}
	if !strings.Contains(string(set), `"tts_completed_at":"2026-12-06T09:00:01Z"`) {
		t.Fatalf("recorded TTS completion missing from scene JSON: %s", set)
	}
}
