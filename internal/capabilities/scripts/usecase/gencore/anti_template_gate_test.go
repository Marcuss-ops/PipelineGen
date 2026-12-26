package gencore

import (
	"fmt"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// QT-REG-01: i connettivi del 25/12 devono sparire dal source_text prima del
// prompt e non devono sopravvivere nei draft generati.
func TestQTRegexStripNewConnectors(t *testing.T) {
	source := "Nel capitolo 1, tratto da Bugalalla Crime, il focus è l'udienza di Pavia. " +
		"Il 23 dicembre il tribunale ha respinto la richiesta."
	got := stripSourceInstructionSentences(source)
	if strings.Contains(got, "Nel capitolo") {
		t.Fatalf("source connector survived: %q", got)
	}
	if !strings.Contains(got, "23 dicembre") {
		t.Fatalf("fact lost: %q", got)
	}

	draft := "Ascoltiamo ora la clip 3 originale per valutare ogni parola. " +
		"Il procuratore ha citato tre atti del 2019."
	got = stripGeneratedMetaCommentary(draft)
	if strings.Contains(got, "Ascoltiamo ora") {
		t.Fatalf("generated connector survived: %q", got)
	}
	if !strings.Contains(got, "procuratore") {
		t.Fatalf("fact lost: %q", got)
	}
}

func TestConnectorTemplateRatioSeparatesBadAndCleanCorpus(t *testing.T) {
	connectors := []string{
		"Nel capitolo 1, tratto da Rai, l'attenzione si concentra su Pavia.",
		"Con la sequenza 2 di Tg1 entriamo nel nodo su Stasi.",
		"Il passaggio 3, documentato da Il Mattino, mette a fuoco le carte.",
	}
	var bad []scriptpkg.ScriptSegment
	for i := 0; i < 12; i++ {
		bad = append(bad, scriptpkg.ScriptSegment{
			ID:         fmt.Sprintf("c%02d", i+1),
			Topic:      "capitolo",
			SourceText: connectors[i%len(connectors)],
		})
	}
	ratio, sample := connectorTemplateRatio(bad)
	if ratio != 1 {
		t.Fatalf("rotating templates scored %.2f, want 1.00", ratio)
	}
	if !strings.Contains(sample, "capitolo") {
		t.Fatalf("sample not useful: %q", sample)
	}

	clean := []scriptpkg.ScriptSegment{
		{ID: "a", SourceText: "Il 23 dicembre Kiev è stata colpita da sei ondate."},
		{ID: "b", SourceText: "Secondo Orsini la Nato non riesce a rifornire Zelensky."},
		{ID: "c", SourceText: "La Croce Rossa ha confermato danni alla sede."},
	}
	if r, _ := connectorTemplateRatio(clean); r != 0 {
		t.Fatalf("clean story scored %.2f", r)
	}

	joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: bad}, "item"), " | ")
	if !strings.Contains(joined, "template connector") {
		t.Fatalf("preflight did not reject template density: %v", joined)
	}
	for _, detail := range validateScript(scriptpkg.ScriptSpec{Segments: clean}, "item") {
		if strings.Contains(detail, "template connector") {
			t.Fatalf("clean story rejected: %v", detail)
		}
	}
}

// QS-02: a transcript dump must be rejected at both boundaries, with a
// stable error code the builders can assert on.
func TestRawASRFindingsRejectsTranscriptDumps(t *testing.T) {
	segments := []scriptpkg.ScriptSegment{
		{ID: "c01", Topic: "Il caso", SourceText: "Eh, dunque, dal mio punto di vista io ho insegnato chimica organica."},
		{ID: "c02", Topic: "Le indagini", SourceText: "Il procuratore ha citato tre atti del 2019 …"},
		{ID: "c03", Topic: "Procuratore aggiunto di Catania", SourceText: "Procuratore aggiunto di Catania, mio carissimo amico, ha risposto nel 2022."},
		{ID: "c04", Topic: "Sentenza", SourceText: "Il tribunale ha respinto la richiesta: Nel 2019 era gia' intervenuto."},
	}
	joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: segments}, "item"), " | ")
	for _, code := range []string{"RAW_ASR_MARKER", "RAW_ASR_TRUNCATION", "RAW_ASR_DUPLICATE"} {
		if !strings.Contains(joined, code) {
			t.Fatalf("missing %s in gate output: %v", code, joined)
		}
	}

	clean := []scriptpkg.ScriptSegment{
		{ID: "c01", Topic: "Il caso", SourceText: "Nel 2019 il tribunale ha respinto la richiesta della difesa."},
	}
	if bad := RawASRFindings(clean, "item"); len(bad) != 0 {
		t.Fatalf("clean story rejected: %v", bad)
	}
}

// QS-04/QS-05: the same gate also closes the generic-epilogue and
// overlay-without-evidence loopholes.
func TestGenericEpilogueAndOverlayGuards(t *testing.T) {
	bad := []scriptpkg.ScriptSegment{
		{ID: "epilogo-01", Act: "Epilogo", Kind: "epilogue", SourceText: "Non smettere mai di cercare le fonti originali e non credere agli slogan."},
	}
	joined := strings.Join(GenericEpilogueFindings(bad, "item"), " | ")
	if !strings.Contains(joined, "GENERIC_EPILOGUE") {
		t.Fatalf("generic epilogue accepted: %v", joined)
	}
	good := []scriptpkg.ScriptSegment{
		{ID: "epilogo-01", Act: "Epilogo", Kind: "epilogue", SourceText: "Nel 1992 e nel 1993 i fascicoli sono ancora consultabili: 35 anni dopo, tre atti restano da esaminare."},
	}
	if errs := GenericEpilogueFindings(good, "item"); len(errs) != 0 {
		t.Fatalf("factual epilogue rejected: %v", errs)
	}

	overlay := []scriptpkg.ScriptSegment{
		{ID: "c01", SourceText: "Nessun dato qui.", OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{scriptpkg.OverlayCategoryNumbers: scriptpkg.ToggleEnabled}},
		{ID: "c02", Act: "Atto 1", SourceText: "Nel 2022 il tribunale ha deciso.", OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{}},
	}
	joined = strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: overlay}, "item"), " | ")
	if !strings.Contains(joined, "numbers overlay without a date") || !strings.Contains(joined, "leaves numbers overlay unspecified") {
		t.Fatalf("overlay guard missing: %v", joined)
	}
}

// QS-03: acted stories must not narrate by attribution. The same ratio must
// not be enforced on historical payloads that do not declare an act.
func TestAttributionRatioGuardsActedStoriesOnly(t *testing.T) {
	make := func(n, attributed int, withAct bool) []scriptpkg.ScriptSegment {
		var out []scriptpkg.ScriptSegment
		for i := 0; i < n; i++ {
			text := fmt.Sprintf("Nel 1992 il tribunale ha esaminato %d atti consultabili.", i+1)
			if i < attributed {
				text = "Lo racconta il canale XML. " + text
			}
			seg := scriptpkg.ScriptSegment{ID: fmt.Sprintf("c%02d", i+1), SourceText: text}
			if withAct {
				seg.Act = "Le stragi"
			}
			out = append(out, seg)
		}
		return out
	}

	if joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: make(12, 6, true)}, "item"), " |"); !strings.Contains(joined, "attribute the clip") {
		t.Fatalf("acted payload with 50%% attribution was accepted: %v", joined)
	}
	if joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: make(12, 1, true)}, "item"), " |"); strings.Contains(joined, "attribute the clip") {
		t.Fatalf("acted payload with 1/12 attribution was rejected: %v", joined)
	}
	if joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: make(12, 6, false)}, "item"), " |"); strings.Contains(joined, "attribute the clip") {
		t.Fatalf("historical payload without acts was rejected retroactively: %v", joined)
	}
}

func TestRepeatedIncipitGuardNeedsSixSegments(t *testing.T) {
	makeSegs := func(n int) []scriptpkg.ScriptSegment {
		var out []scriptpkg.ScriptSegment
		for i := 0; i < n; i++ {
			out = append(out, scriptpkg.ScriptSegment{
				ID:         fmt.Sprintf("c%02d", i+1),
				Topic:      "topic",
				SourceText: "L'udienza di stamattina in tribunale a Pavia riguarda la revisione.",
			})
		}
		return out
	}
	if got := repeatedIncipitInSegments(makeSegs(5), 6); got != "" {
		t.Fatalf("five segments flagged: %q", got)
	}
	if got := repeatedIncipitInSegments(makeSegs(6), 6); got == "" {
		t.Fatal("six identical incipits not flagged")
	}
	joined := strings.Join(validateScript(scriptpkg.ScriptSpec{Segments: makeSegs(6)}, "item"), " | ")
	if !strings.Contains(joined, "first five content words") {
		t.Fatalf("preflight missing incipit detail: %v", joined)
	}
}
