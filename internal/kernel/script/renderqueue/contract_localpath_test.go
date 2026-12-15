package renderqueue

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderArtifactLocalPathIsRuntimeOnly(t *testing.T) {
	artifact := RenderArtifact{
		LocalPath:  "/producer/cache/render.mp4",
		StorageKey: "sha256/ab/cd",
		SHA256:     strings.Repeat("a", 64),
	}

	wire, err := json.Marshal(artifact)
	if err != nil {
		t.Fatalf("marshal render artifact: %v", err)
	}
	if strings.Contains(string(wire), "producer/cache") || strings.Contains(string(wire), "local_path") {
		t.Fatalf("producer-local path escaped onto the artifact wire: %s", wire)
	}
	if artifact.LocalPath != "/producer/cache/render.mp4" {
		t.Fatalf("runtime recovery path was lost in memory: %q", artifact.LocalPath)
	}
}
