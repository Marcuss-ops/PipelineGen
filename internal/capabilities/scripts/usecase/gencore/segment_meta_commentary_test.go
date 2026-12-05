package gencore

import (
	"context"
	"strings"
	"testing"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// Ticket 53 regressions: an imperative brief must not reach the model as an
// order, and a draft that talks about the narration must not be published.

func TestCleanSegmentSourceTextDropsItalianDirectives(t *testing.T) {
	raw := "Il fatto risale al 1989. L'arresto avvenne a San Nicola l'Arena. Scrivi circa 150 parole. Non inventare dettagli."
	got := cleanSegmentSourceText(raw)
	if strings.Contains(strings.ToLower(got), "scrivi") || strings.Contains(strings.ToLower(got), "non inventare") || strings.Contains(strings.ToLower(got), "chiarisci") {
		t.Fatalf("directive survived cleanup: %q", got)
	}
	if !strings.Contains(got, "1989") || !strings.Contains(got, "San Nicola") {
		t.Fatalf("factual sentences were lost: %q", got)
	}
}

func TestStripSourceInstructionSentencesIsConservative(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "negative fact survives",
			in:   "Non esiste alcun video di Contorno che uccide De Gennaro. Il titolo è una formula editoriale.",
			want: "Non esiste alcun video di Contorno che uccide De Gennaro. Il titolo è una formula editoriale.",
		},
		{
			name: "imperative is removed",
			in:   "Ricostruisci la carriera di De Gennaro. Fu capo della Polizia nel 2000.",
			want: "Fu capo della Polizia nel 2000.",
		},
		{
			name: "word-count instruction is removed mid-sentence",
			in:   "Il fatto è del 2026. Poi scrivi circa 150 parole per la parte.",
			want: "Il fatto è del 2026.",
		},
		{
			name: "english legacy brief",
			in:   "Milton leaves the courthouse. Write a funny introduction.",
			want: "Milton leaves the courthouse.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripSourceInstructionSentences(tc.in); got != tc.want {
				t.Fatalf("stripSourceInstructionSentences(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestStripGeneratedMetaCommentaryKeepsFacts(t *testing.T) {
	draft := strings.Join([]string{
		"De Gennaro è morto il 21 novembre 2026 nella sua tenuta in Maremma.",
		"La narrazione deve rimanere strettamente ancorata a ciò che le fonti documentano.",
		"Le ricostruzioni devono basarsi su fatti accertati e mai su illazioni.",
		"Contorno fu arrestato nel 1989 a San Nicola l'Arena per un covo armato.",
		"Non si deve mai lanciare un nuovo gancio narrativo in chiusura.",
		"L'obiettivo è offrire una conclusione sobria.",
	}, " ")
	got := stripGeneratedMetaCommentary(draft)
	for _, forbidden := range []string{
		"La narrazione deve", "Le ricostruzioni devono", "Non si deve mai", "L'obiettivo è",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("meta sentence %q survived: %q", forbidden, got)
		}
	}
	for _, fact := range []string{"21 novembre 2026", "San Nicola l'Arena"} {
		if !strings.Contains(got, fact) {
			t.Fatalf("fact %q was removed: %q", fact, got)
		}
	}
}

func TestStripGeneratedMetaCommentaryKeepsFactualNarrationNoun(t *testing.T) {
	// "Le ricostruzioni di Saviano" is content; only the manual-voice frame is
	// filtered.
	draft := "Le ricostruzioni di Saviano sul caso sono analisi, non sentenze."
	if got := stripGeneratedMetaCommentary(draft); got != draft {
		t.Fatalf("factual use of 'ricostruzioni' was removed: %q", got)
	}
}

func TestPlanBackgroundSourceOnlyForSegmentedTextPlans(t *testing.T) {
	base := func() *scriptpkg.ResolvedGenerationPlan {
		return &scriptpkg.ResolvedGenerationPlan{
			SourceText: "Contesto fattuale sul caso De Gennaro e sul ruolo di Contorno.",
			Segments: []scriptpkg.ScriptSegment{
				{ID: "one", Topic: "one", SourceText: "Brief uno."},
				{ID: "two", Topic: "two", SourceText: "Brief due."},
			},
		}
	}
	plan := base()
	if got := planBackgroundSource(plan); !strings.Contains(got, "Contesto fattuale") {
		t.Fatalf("segmented text plan lost its background: %q", got)
	}
	plan.ClipEvidence = scriptpkg.NewClipEvidence(scriptpkg.ClipEvidence{})
	if got := planBackgroundSource(plan); got != "" {
		t.Fatalf("clip plan must not duplicate evidence as background: %q", got)
	}
	plan = base()
	plan.Segments = []scriptpkg.ScriptSegment{{ID: "one", Topic: "one", SourceText: plan.SourceText}}
	if got := planBackgroundSource(plan); got != "" {
		t.Fatalf("a single-segment plan whose brief IS the plan source must not repeat it: %q", got)
	}
	plan = base()
	plan.Segments[0].SourceText = ""
	plan.Segments[1].SourceText = ""
	if got := planBackgroundSource(plan); got != "" {
		t.Fatalf("plan without segment briefs must stay byte-identical: %q", got)
	}
}

// TestPlanBackgroundSourceKeepsTheWholeScriptSource pins the streaming path:
// there SourceText carries the segment brief, so the background must come from
// PlanBackground or the epilogue prompt loses its only factual context.
func TestPlanBackgroundSourceKeepsTheWholeScriptSource(t *testing.T) {
	const wholeScript = "De Gennaro morì il 21 novembre 2026 in Maremma; l'inchiesta riguarda il pool."
	plan := &scriptpkg.ResolvedGenerationPlan{
		SourceText:     "Brief epilogo.",
		PlanBackground: wholeScript,
		Segments:       []scriptpkg.ScriptSegment{{ID: "epilogo", Topic: "epilogo", SourceText: "Brief epilogo."}},
	}
	if got := planBackgroundSource(plan); !strings.Contains(got, "21 novembre 2026") {
		t.Fatalf("PlanBackground lost: %q", got)
	}
	// The generic frame "La narrazione deve…" is not factual context.
	plan.PlanBackground = "Scrivi circa 150 parole. La narrazione deve restare ancorata ai fatti."
	if got := planBackgroundSource(plan); got != "" {
		t.Fatalf("instruction-only background must be filtered: %q", got)
	}
	// A background identical to the brief would print the same text twice.
	plan.PlanBackground = "Brief epilogo."
	if got := planBackgroundSource(plan); got != "" {
		t.Fatalf("background equal to the brief must not repeat: %q", got)
	}
}

func TestEngineGenerateCarriesPlanBackgroundIntoEverySegmentPrompt(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(textOfNWords(12)), proseResult(textOfNWords(12)),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 0)
	plan := &scriptpkg.ResolvedGenerationPlan{
		Title: "background", Language: "en", Mode: "text", TargetWords: 24,
		SourceText: "Global factual background about the case and its documents.",
		Segments: []scriptpkg.ScriptSegment{
			{ID: "one", Topic: "one", SourceText: "Brief one.", TargetWords: 12},
			{ID: "two", Topic: "two", SourceText: "Brief two.", TargetWords: 12},
		},
	}
	if _, err := engine.Generate(context.Background(), plan); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	prompts := gen.promptSnapshot()
	if len(prompts) != 2 {
		t.Fatalf("provider calls = %d, want one per segment", len(prompts))
	}
	for i, prompt := range prompts {
		if !strings.Contains(prompt, "Global factual background about the case and its documents.") {
			t.Errorf("request[%d] lost the plan background: %s", i, prompt)
		}
	}
}

func TestBuildSegmentHeaderCarriesBackgroundAndNoMetaRule(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		Style:      "documentario",
		SourceText: "De Gennaro è morto il 21 novembre 2026 nella tenuta in Maremma.",
		Segments: []scriptpkg.ScriptSegment{
			{ID: "one", Topic: "one", SourceText: "Brief uno."},
			{ID: "two", Topic: "two", SourceText: "Brief due."},
		},
	}
	header := buildSegmentHeader(plan)
	for _, want := range []string{
		"Editorial style for every segment: documentario",
		"Narration rule: write only the story",
		"Factual background for the whole script",
		"21 novembre 2026",
	} {
		if !strings.Contains(header, want) {
			t.Fatalf("header missing %q: %q", want, header)
		}
	}
}
