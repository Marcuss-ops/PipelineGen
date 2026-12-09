package script

import (
	"testing"
	"time"
)

// The small-model ceiling is what turns a wedged gemma e4b run into a <90s
// failure. Larger/cloud models keep the historical three-minute window, and an
// explicit operator override wins over both.
func TestSceneGenerationDeadline(t *testing.T) {
	t.Setenv("VELOX_SCENE_GENERATION_TIMEOUT", "")

	cases := []struct {
		model string
		want  time.Duration
	}{
		{"gemma4:e4b", defaultSmallModelGenerationTimeout},
		{`gemma3:e2b-instruct`, defaultSmallModelGenerationTimeout},
		{"qwen3:30b", defaultSceneGenerationTimeout},
		{"", defaultSceneGenerationTimeout},
	}
	for _, tc := range cases {
		if got := sceneGenerationDeadline(tc.model); got != tc.want {
			t.Fatalf("sceneGenerationDeadline(%q) = %s, want %s", tc.model, got, tc.want)
		}
	}

	t.Setenv("VELOX_SCENE_GENERATION_TIMEOUT", "45s")
	if got := sceneGenerationDeadline("gemma4:e4b"); got != 45*time.Second {
		t.Fatalf("override = %s, want 45s", got)
	}
	// A malformed or unsafe override falls back instead of removing the bound.
	t.Setenv("VELOX_SCENE_GENERATION_TIMEOUT", "1s")
	if got := sceneGenerationDeadline("gemma4:e4b"); got != defaultSmallModelGenerationTimeout {
		t.Fatalf("unsafe override = %s, want the small-model default", got)
	}
}
