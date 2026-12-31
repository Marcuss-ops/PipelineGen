package overlayplan

import (
	"encoding/json"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/animreg"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestOverlayPlanCanvasCarriesBothOverlayLeakEdges pins the wire half of the
// overlay light-leak exit: the run-level flag must reach overlay-compiler, not
// be consumed by a Go projection that never serialises it.
func TestOverlayPlanCanvasCarriesBothOverlayLeakEdges(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{
		RandomLightLeakOnOverlayStart: true,
		RandomLightLeakOnOverlayEnd:   true,
	})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if !canvas.LightLeakOnOverlayStart || !canvas.LightLeakOnOverlayEnd {
		t.Fatalf("light-leak edges = start:%v end:%v, want both true",
			canvas.LightLeakOnOverlayStart, canvas.LightLeakOnOverlayEnd)
	}
}

func TestOverlayPlanCanvasCanonicalizesDocumentaryFamilyForPlanner(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{PhraseMotionFamily: "documentary_highlighting_v1"})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if canvas.PhraseMotionFamily != "documentary" {
		t.Fatalf("planner phrase family = %q, want documentary", canvas.PhraseMotionFamily)
	}
}

func TestOverlayPlanCanvasPreservesZeroExactChainSequenceIndex(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{
		AnimationDirectives: []scriptpkg.AnimationDirective{{
			Scope: "element", SceneRef: "scene-06", Target: scriptpkg.AnimationTargetDate,
			Mode: scriptpkg.AnimationDirectiveExact, MotionID: "date_typewriter_timeline_feed",
			Content: "1989", ChainSequenceID: "timeline", SequenceIndex: 0,
		}},
	})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if len(canvas.AnimationDirectives) != 1 {
		t.Fatalf("animation directives = %d, want 1", len(canvas.AnimationDirectives))
	}
	var wire map[string]any
	if err := json.Unmarshal(canvas.AnimationDirectives[0], &wire); err != nil {
		t.Fatalf("decode projected directive: %v", err)
	}
	index, ok := wire["sequence_index"].(float64)
	if !ok || index != 0 {
		t.Fatalf("wire sequence_index = %#v, want explicit 0", wire["sequence_index"])
	}
}

func TestOverlayPlanCanvasDefaultsTheCertifiedImageMotionPools(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if len(canvas.ImageMotions) < 2 {
		t.Fatalf("image motions = %v, want the certified rotation pool", canvas.ImageMotions)
	}
	if len(canvas.EntityImageMotions) == 0 {
		t.Fatal("entity image motions must default to the certified pool")
	}
	if len(canvas.EntityCaptionMotions) == 0 {
		t.Fatal("entity caption motions must default to the certified pool")
	}
}

// TestOverlayPlanCanvasPinsTheAnimationCatalogDigest is PHRASEMOT-10: every
// request must carry the versioned fingerprint of the registry the planner
// selects from, so a sealed plan can be replayed against the same catalog.
func TestOverlayPlanCanvasPinsTheAnimationCatalogDigest(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if canvas.AnimationCatalogDigest != animreg.CatalogDigest() {
		t.Fatalf("animation_catalog_digest = %q, want the canonical registry digest %q",
			canvas.AnimationCatalogDigest, animreg.CatalogDigest())
	}
	explicit, err := OverlayPlanCanvas(OverlayCanvasSpec{AnimationCatalogDigest: "sha256:explicit:v9"})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if explicit.AnimationCatalogDigest != "sha256:explicit:v9" {
		t.Fatalf("explicit animation_catalog_digest was replaced with %q", explicit.AnimationCatalogDigest)
	}
}

func TestOverlayPlanCanvasPreservesExplicitImageMotionPools(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{
		ImageMotions:         []string{"image_one", "image_two"},
		EntityImageMotions:   []string{"entity_one"},
		EntityCaptionMotions: []string{"caption_one"},
	})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if len(canvas.ImageMotions) != 2 || canvas.ImageMotions[0] != "image_one" || canvas.ImageMotions[1] != "image_two" {
		t.Fatalf("explicit image motions were replaced: %v", canvas.ImageMotions)
	}
	if len(canvas.EntityImageMotions) != 1 || canvas.EntityImageMotions[0] != "entity_one" {
		t.Fatalf("explicit entity image motions were replaced: %v", canvas.EntityImageMotions)
	}
	if len(canvas.EntityCaptionMotions) != 1 || canvas.EntityCaptionMotions[0] != "caption_one" {
		t.Fatalf("explicit entity caption motions were replaced: %v", canvas.EntityCaptionMotions)
	}
}

func TestOverlayPlanCanvasFiltersVulkanUnsupportedImageMotions(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{
		ImageMotions:       []string{"image_fade_reveal", "image_one"},
		EntityImageMotions: []string{"image_fade_reveal"},
	})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if len(canvas.ImageMotions) != 1 || canvas.ImageMotions[0] != "image_one" {
		t.Fatalf("image motions = %v, want only supported explicit motion", canvas.ImageMotions)
	}
	if len(canvas.EntityImageMotions) == 0 {
		t.Fatal("unsupported-only entity image pool should fall back to a non-empty certified pool")
	}
	for _, id := range append(canvas.ImageMotions, canvas.EntityImageMotions...) {
		if reason, unsupported := animreg.VulkanUnsupported(id); unsupported {
			t.Errorf("unsupported image motion %q reached the planner: %s", id, reason)
		}
	}
}

// TestOverlayPlanCanvasCarriesTheCanonicalPhraseFamilies is the wire half of
// PHRASEMOT-06: the planner's family classifier must travel with every phrase
// pool the canvas ships. A missing map is what silently pushed BrainRust back
// onto id prefixes.
func TestOverlayPlanCanvasCarriesTheCanonicalPhraseFamilies(t *testing.T) {
	canvas, err := OverlayPlanCanvas(OverlayCanvasSpec{})
	if err != nil {
		t.Fatalf("OverlayPlanCanvas: %v", err)
	}
	if len(canvas.PhraseMotionFamilies) == 0 {
		t.Fatal("phrase motion families were not projected onto the canvas")
	}
	registry := animreg.PhraseMotionFamilies()
	check := func(id string) {
		if reason, unsupported := animreg.VulkanUnsupported(id); unsupported {
			t.Errorf("Vulkan-quarantined phrase motion %q leaked into the automatic planner pool: %s", id, reason)
		}
		if canvas.PhraseMotionFamilies[id] == "" {
			t.Errorf("shipped phrase motion %q has no family on the wire", id)
		}
		if canvas.PhraseMotionFamilies[id] != registry[id] {
			t.Errorf("phrase family for %q = %q, registry says %q",
				id, canvas.PhraseMotionFamilies[id], registry[id])
		}
	}
	if len(canvas.LongPhraseMotions) == 0 {
		t.Fatal("long phrase pool is empty")
	}
	for _, id := range canvas.LongPhraseMotions {
		check(id)
	}
	for words, bucket := range canvas.ShortPhraseMotionsByWord {
		if len(bucket) == 0 {
			t.Errorf("short phrase bucket %s is empty", words)
		}
		for _, id := range bucket {
			check(id)
		}
	}
}
