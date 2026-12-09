package script

import (
	"context"
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type stubClipSemantic struct {
	fit   ClipSemanticFit
	err   error
	calls int
}

func (s *stubClipSemantic) Fit(_ context.Context, clipID, theme string) (ClipSemanticFit, error) {
	s.calls++
	if s.err != nil {
		return ClipSemanticFit{}, s.err
	}
	return s.fit, nil
}

func clipSemanticEnv(title string, finalJob bool) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		FinalJob: finalJob,
		Items: []scriptpkg.GenerationItemV2{{
			Title: title,
			MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{
				Mode: mediadomain.VisualSelectionManual,
				Clips: []mediadomain.VisualClip{
					{AssetID: "intro-1", DurationMs: 2000},
				},
			}},
		}},
	}
}

func runClipSemantic(t *testing.T, h *HandlerGenerate, env *scriptpkg.GenerationEnvelopeV2) preflightReport {
	t.Helper()
	report := preflightReport{}
	h.collectPreflightClipSemantics(context.Background(), env, &report)
	return report
}

func TestClipSemanticWarnsOffTheme(t *testing.T) {
	t.Setenv(ClipSemanticMinSimilarityEnv, "0.30")
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: true, Similarity: 0.11}}
	report := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, clipSemanticEnv("Matrimonio a Ravello", true))
	if len(report.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", report.Errors)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "CLIP_SEMANTIC_OFF_THEME") ||
		!strings.Contains(report.Warnings[0], "intro-1") || !strings.Contains(report.Warnings[0], "0.11") {
		t.Fatalf("warnings = %v, want CLIP_SEMANTIC_OFF_THEME with clip and score", report.Warnings)
	}
}

func TestClipSemanticFailsClosedOnNegativeTopic(t *testing.T) {
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: true, Similarity: 0.62, NegativeTopics: []string{"war"}}}
	report := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, clipSemanticEnv("A wedding in wartime", true))
	if len(report.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", report.Warnings)
	}
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "CLIP_SEMANTIC_NEGATIVE_TOPIC") ||
		!strings.Contains(report.Errors[0], "war") {
		t.Fatalf("errors = %v, want CLIP_SEMANTIC_NEGATIVE_TOPIC naming the topic", report.Errors)
	}
}

func TestClipSemanticReportsUnmeasuredInsteadOfPassing(t *testing.T) {
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: false, Reason: "nessun embedding testo indicizzato"}}
	report := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, clipSemanticEnv("Matrimonio", true))
	if len(report.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", report.Errors)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "CLIP_SEMANTIC_UNMEASURED") {
		t.Fatalf("warnings = %v, want CLIP_SEMANTIC_UNMEASURED", report.Warnings)
	}
}

func TestClipSemanticWarnsWhenReaderIsNotWired(t *testing.T) {
	report := runClipSemantic(t, &HandlerGenerate{}, clipSemanticEnv("Matrimonio", true))
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "CLIP_SEMANTIC_UNMEASURED") {
		t.Fatalf("warnings = %v, want CLIP_SEMANTIC_UNMEASURED", report.Warnings)
	}
}

func TestClipSemanticThresholdIsConfigurable(t *testing.T) {
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: true, Similarity: 0.5}}
	env := clipSemanticEnv("Matrimonio", true)

	t.Setenv(ClipSemanticMinSimilarityEnv, "0.9")
	if warnings := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, env).Warnings; len(warnings) != 1 {
		t.Fatalf("threshold 0.9 warnings = %v, want one", warnings)
	}
	t.Setenv(ClipSemanticMinSimilarityEnv, "0.2")
	if warnings := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, env).Warnings; len(warnings) != 0 {
		t.Fatalf("threshold 0.2 warnings = %v, want none", warnings)
	}
	t.Setenv(ClipSemanticMinSimilarityEnv, "not-a-number")
	if got := clipSemanticMinSimilarity(); got != DefaultClipSemanticMinSimilarity {
		t.Fatalf("malformed threshold = %v, want default %v", got, DefaultClipSemanticMinSimilarity)
	}
}

func TestClipSemanticSkipsNonFinalJobPayloads(t *testing.T) {
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: true, Similarity: 0.01}}
	report := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, clipSemanticEnv("Matrimonio", false))
	if len(report.Warnings) != 0 || len(report.Errors) != 0 {
		t.Fatalf("non-final payload evaluated: warnings=%v errors=%v", report.Warnings, report.Errors)
	}
	if reader.calls != 0 {
		t.Fatalf("reader calls = %d, want 0", reader.calls)
	}
}

func TestClipSemanticWarnsWhenThemeIsMissing(t *testing.T) {
	reader := &stubClipSemantic{fit: ClipSemanticFit{Measured: true, Similarity: 0.9}}
	report := runClipSemantic(t, &HandlerGenerate{preflightClipSemantic: reader}, clipSemanticEnv("  ", true))
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "CLIP_SEMANTIC_THEME_MISSING") {
		t.Fatalf("warnings = %v, want CLIP_SEMANTIC_THEME_MISSING", report.Warnings)
	}
}
