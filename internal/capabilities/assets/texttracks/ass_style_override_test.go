package texttracks

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// A resolved style must change the ASS bytes: same preset id, different
// fill/outline/size. This is the sidecar half of the burn/sidecar unification.
func TestCompileASSContentWithStyleAppliesTheResolvedStyle(t *testing.T) {
	content, err := CompileASSContentWithStyle(testCues(), "shorts-v1", &scriptpkg.VideoVisualStyleSpec{
		Font:       "Poppins",
		FontSizePX: 42,
		Color:      "#FF0000",
		Stroke:     &scriptpkg.VideoStrokeSpec{Color: "#00FF00", Width: 2},
	})
	if err != nil {
		t.Fatalf("CompileASSContentWithStyle: %v", err)
	}
	// #FF0000 → &H000000FF, #00FF00 → &H0000FF00 (ASS is AABBGGRR).
	if !strings.Contains(content, "Style: shorts-v1,Poppins,42,&H000000FF,") {
		t.Fatalf("expected the resolved font/size/fill in the style row:\n%s", content)
	}
	if !strings.Contains(content, "&H0000FF00,") {
		t.Fatalf("expected the resolved outline color in the style row:\n%s", content)
	}
}

func TestCompileASSContentWithStyleDefaultsToThePreset(t *testing.T) {
	withStyle, err := CompileASSContentWithStyle(testCues(), "shorts-v1", nil)
	if err != nil {
		t.Fatalf("CompileASSContentWithStyle: %v", err)
	}
	legacy, err := CompileASSContent(testCues(), "shorts-v1")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	if withStyle != legacy {
		t.Fatal("nil style must compile exactly like the preset-only adapter")
	}
}
