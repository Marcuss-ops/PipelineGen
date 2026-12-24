package gencore

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// QT-01: il boilerplate IT dei payload del 22/12 deve sparire prima del prompt.
func TestStripItalianMethodologyBoilerplate(t *testing.T) {
	in := "La notte del 23 dicembre Kiev non ha dormito. " +
		"In questa parte è utile fermarsi sui termini usati e verificare quale fonte sostiene ogni passaggio. " +
		"Una dichiarazione va mantenuta nel suo contesto; un’interpretazione va attribuita a chi la propone. " +
		"È così che il racconto resta comprensibile senza promettere più di quanto le fonti consentano."
	got := stripSourceInstructionSentences(in)
	if !strings.Contains(got, "Kiev") {
		t.Fatalf("factual sentence lost: %q", got)
	}
	for _, bad := range []string{"In questa parte", "mantenuta nel suo contesto", "resta comprensibile"} {
		if strings.Contains(got, bad) {
			t.Fatalf("boilerplate %q survived: %q", bad, got)
		}
	}
}

// QT-02: i disclaimer normativi in inglese vengono rimossi, i fatti restano.
func TestStripGeneratedMetaCommentaryEnglishPolicy(t *testing.T) {
	draft := "Keefe D walked into the courtroom. " +
		"A booking is not a verdict. " +
		"Keep the names straight and the timeline straight. " +
		"The judge sentenced him to 40 years to life."
	got := stripGeneratedMetaCommentary(draft)
	for _, bad := range []string{"booking is not a verdict", "Keep the names straight"} {
		if strings.Contains(got, bad) {
			t.Fatalf("policy survived: %q", got)
		}
	}
	for _, fact := range []string{"Keefe D", "40 years to life"} {
		if !strings.Contains(got, fact) {
			t.Fatalf("fact lost: %q", got)
		}
	}
}

func TestMetaCommentaryRatioThreshold(t *testing.T) {
	story := "Nel 2026 Keefe D fu condannato a 40 anni. La sorella di Tupac parlò in aula."
	if tooMuchMeta(story) {
		t.Fatalf("pure story flagged as meta: %.2f", metaCommentaryRatio(story))
	}
	policy := "Una dichiarazione va mantenuta nel suo contesto. La narrazione deve restare ancorata alle fonti. Un'interpretazione va attribuita a chi la propone."
	if !tooMuchMeta(policy) {
		t.Fatalf("policy text not flagged: %.2f", metaCommentaryRatio(policy))
	}
}

func TestRepeatedSentenceRatioCleanScript(t *testing.T) {
	clean := "Kiev non ha dormito. Sei ondate di attacchi nella notte. Almeno diciannove morti. " +
		"Orsini parla di munizioni. Zelensky chiede difese aeree."
	if r := repeatedSentenceRatio(clean); r != 0 {
		t.Fatalf("clean script flagged: %.2f", r)
	}
	dup := "Il prossimo passo è controllare gli originali e confrontare le versioni. " +
		"Il fatto è accaduto il 23 dicembre a Kiev. " +
		"Il prossimo passo è controllare gli originali e confrontare le versioni. " +
		"Un altro fatto distinto chiude il paragrafo."
	if !tooMuchRepetition(dup) {
		t.Fatalf("repeated text not flagged: %.2f", repeatedSentenceRatio(dup))
	}
}

// QT-01: la stessa frase in 3 segmenti è boilerplate di padding.
func TestValidateRejectsBoilerplateSharedAcrossSegments(t *testing.T) {
	shared := " Una dichiarazione va mantenuta nel suo contesto; un’interpretazione va attribuita a chi la propone; un dato tecnico va accompagnato da metodo e limiti."
	seg := func(id string) scriptpkg.ScriptSegment {
		return scriptpkg.ScriptSegment{
			ID:         id,
			Topic:      id,
			SourceText: "Fatto specifico del segmento " + id + " con data e luogo." + shared,
		}
	}
	sp := scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{seg("a"), seg("b"), seg("c")}}
	joined := strings.Join(validateScript(sp, "item"), " | ")
	if !strings.Contains(joined, "share the same source_text sentence") {
		t.Fatalf("expected boilerplate guard, got %v", joined)
	}
}

// QT-05: una frase ripetuta dentro lo stesso source_text viene rifiutata.
func TestValidateRejectsRepeatedSentenceInsideSegment(t *testing.T) {
	line := "Il prossimo passo è controllare gli originali e confrontare le versioni."
	sp := scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
		ID:         "c1",
		Topic:      "c1",
		SourceText: line + " Il fatto è accaduto il 23 dicembre a Kiev. " + line,
	}}}
	joined := strings.Join(validateScript(sp, "item"), " | ")
	if !strings.Contains(joined, "repeats its own sentence") {
		t.Fatalf("expected repeated-sentence guard, got %v", joined)
	}
}

// QT-04: la stessa clip in due segmenti consecutivi viene rifiutata.
func TestValidateRejectsConsecutiveDuplicateClip(t *testing.T) {
	sp := scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
		{ID: "c1", Topic: "c1", ClipIDs: []string{"yt_a"}},
		{ID: "c2", Topic: "c2", ClipIDs: []string{"yt_a"}},
	}}
	joined := strings.Join(validateScript(sp, "item"), " | ")
	if !strings.Contains(joined, "repeats the previous segment's clip") {
		t.Fatalf("expected consecutive-clip guard, got %v", joined)
	}
}

// QT-01/05: un payload sano non deve essere toccato dalle nuove guardie.
func TestValidateAllowsDistinctSegments(t *testing.T) {
	sp := scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
		{ID: "c1", Topic: "c1", SourceText: "Il 23 dicembre Kiev è stata colpita da sei ondate di attacchi.", ClipIDs: []string{"yt_a"}},
		{ID: "c2", Topic: "c2", SourceText: "Secondo Orsini la Nato non riesce a rifornire Zelensky.", ClipIDs: []string{"yt_b"}},
		{ID: "c3", Topic: "c3", SourceText: "La Croce Rossa ha confermato danni alla propria sede.", ClipIDs: []string{"yt_a"}},
	}}
	for _, detail := range validateScript(sp, "item") {
		if strings.Contains(detail, "source_text") || strings.Contains(detail, "previous segment's clip") {
			t.Fatalf("healthy payload rejected: %v", detail)
		}
	}
}
