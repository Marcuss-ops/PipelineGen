package renderqueue

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// RenderArtifact carries identity and shared locators only. Any producer-local
// filesystem path must stay outside the artifact type: this guards against a
// LocalPath field being reintroduced (ticket postmortem-sessione-20261215/07
// Fase B.2 removed it in memory as well as from the wire).
func TestRenderArtifactLocalPathIsRuntimeOnly(t *testing.T) {
	if _, ok := reflect.TypeOf(RenderArtifact{}).FieldByName("LocalPath"); ok {
		t.Fatal("RenderArtifact must not carry a LocalPath field")
	}
	artifact := RenderArtifact{
		StorageKey: "sha256/ab/cd",
		SHA256:     strings.Repeat("a", 64),
	}

	wire, err := json.Marshal(artifact)
	if err != nil {
		t.Fatalf("marshal render artifact: %v", err)
	}
	if strings.Contains(string(wire), "local_path") || strings.Contains(string(wire), "LocalPath") {
		t.Fatalf("producer-local path escaped onto the artifact wire: %s", wire)
	}
}
