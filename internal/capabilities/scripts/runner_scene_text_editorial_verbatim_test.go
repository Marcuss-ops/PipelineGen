package scriptgeneration

import (
	"context"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// A verbatim script is never rewritten, but it still needs the semantic
// editorial projection when automatic titles/bullets are enabled: without it
// the v2 planner receives no `editorial` section and fails closed. The batch is
// skipped only when the caller disabled editorial overlays or the transcript is
// too large for the local embedder window.
func TestShouldComputeEditorialEnrichmentForVerbatimScripts(t *testing.T) {
	tests := []struct {
		name              string
		verbatim          bool
		disabled          bool
		disableEnrichment bool
		transcript        string
		want              bool
	}{
		{name: "non-verbatim runs", verbatim: false, want: true},
		{name: "verbatim with scene overlays disabled still computes phrases", verbatim: true, disabled: true, transcript: "Maria conduce due format.", want: true},
		{name: "explicit enrichment opt-out", verbatim: true, disabled: true, disableEnrichment: true, transcript: "Testo breve.", want: false},
		{name: "short verbatim with editorials enabled", verbatim: true, transcript: "Il pubblico urla. Tyson è tornato.", want: true},
		{
			name: "long verbatim keeps the historical skip", verbatim: true,
			transcript: strings.Repeat("a", maxVerbatimEditorialTranscriptRunes+1), want: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := GenerateRequest{DisableEditorialOverlays: tc.disabled, DisableEditorialEnrichment: tc.disableEnrichment}
			req.ScriptParams.SourceTextVerbatim = tc.verbatim
			if got := shouldComputeEditorialEnrichment(req, tc.transcript); got != tc.want {
				t.Fatalf("shouldComputeEditorialEnrichment = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEditorialManifestKeepsHighlightsWithoutTitlesOrBullets(t *testing.T) {
	title := "Titolo editoriale"
	manifest := buildEditorialManifest(GenerateRequest{DisableEditorialOverlays: true},
		[]scriptpkg.SceneAnalysisInput{{SceneID: "scene-1", Text: "Maria conduce il programma."}},
		scriptpkg.PhraseImpactResult{SceneHighlightsCertified: true, SceneHighlights: []scriptpkg.SceneHighlight{{
			SceneID: "scene-1", Title: &title,
			Bullets:    []scriptpkg.SceneBulletSpan{{Text: "Punto editoriale"}},
			Highlights: []scriptpkg.ScenePhraseSpan{{Text: "Maria conduce"}},
		}}})
	if manifest == nil || len(manifest.Scenes) != 1 {
		t.Fatalf("manifest = %+v, want one scene", manifest)
	}
	scene := manifest.Scenes[0]
	if scene.Title != nil || len(scene.Bullets) != 0 || len(scene.Highlights) != 1 {
		t.Fatalf("editorial scene = %+v, want highlights only", scene)
	}
}

func TestLongVerbatimSkipStillBuildsCertifiedEditorialManifest(t *testing.T) {
	req := defaultTestRequest()
	req.ScriptParams.SourceTextVerbatim = true
	transcript := strings.Repeat("narrazione authored. ", maxVerbatimEditorialTranscriptRunes/10)
	scenes := []Scene{{
		ID:   "scene-0",
		Text: map[Language]string{"en": "narrazione authored."},
	}}

	out, err := (&Runner{}).computePhraseImpactEnrichment(context.Background(), transcript, scenes, req)
	if err != nil {
		t.Fatalf("computePhraseImpactEnrichment: %v", err)
	}
	if out.editorial == nil {
		t.Fatal("long verbatim skip left the required editorial section nil")
	}
	if !out.editorial.Certified {
		t.Fatal("empty editorial manifest is not certified")
	}
	if len(out.editorial.Scenes) != 0 {
		t.Fatalf("expected no fabricated editorial scenes, got %d", len(out.editorial.Scenes))
	}
	if out.editorial.Fingerprint == "" {
		t.Fatal("editorial manifest has no fingerprint")
	}
	if err := out.editorial.Validate(); err != nil {
		t.Fatalf("editorial manifest is invalid: %v", err)
	}
}
