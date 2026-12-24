# QT-02 — La narrazione parla del metodo: filtro IT/EN + gate di qualità

**Stato:** RISOLTO (2026-12-24)
**Evidenza:** `script_quality_gate.go` (`metaCommentaryRatio` / `tooMuchMeta` + `policySentencePatterns`), gate in `segment_validation_outcomes.go` (`segmentCandidateDraft` scarta il draft con ratio > 0.20 e riprova), regola anti-policy in `engine_prompt.go`. Test: `script_quality_gate_test.go`, `go test ./internal/capabilities/scripts/usecase/gencore/...` verde.
**Priorità:** P0
**Area:** `internal/capabilities/scripts/usecase/gencore` (`segment_meta_commentary.go`,
`engine_prompt.go`, `segment_validation_outcomes.go`)

## Sintomo

Anche **senza** il boilerplate nei `source_text`, i testi generati contengono frasi che parlano
della narrazione, non dei fatti. Casi reali nei voiceover del 22/12:

- whack100: «A booking is not a verdict. Start with the sequence not the thumbnail… The job is
  simple: separate what the clips actually show from what commentators infer. Keep the names
  straight and the timeline straight…»
- saggezza/pensiero-critico: «Un'interpretazione deve essere chiaramente attribuita a chi la
  propone…» / «La narrazione deve rimanere ancorata…»
- garlasco: «Una dichiarazione deve rimanere saldamente ancorata al suo contesto…»

Confronto con il riferimento (Keefe D, 5.501 parole): **0** frasi di questo tipo; viceversa 13
domande dirette, 67 citazioni, 22 richiami allo spettatore, 100 numeri/dati concreti.

## Causa radice nel codice

1. `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:50-66`
   (`generatedMetaCommentaryPatterns`) copre solo 12 forme italiane/inglesi generiche
   («la narrazione deve», «this segment must»). Non riconosce i disclaimer dichiarativi che il
   modello produce («A booking is not a verdict», «the job is simple», «keep the claims
   attributed»).
2. `internal/capabilities/scripts/usecase/gencore/engine_prompt.go:164-198`
   (`buildSegmentHeader`): l'unica regola anti-meta è
   `Narration rule: write only the story. Never mention the narration, the script, the title,
   these instructions or the word count…`. Non vieta di *scrivere la policy*: il modello la
   prende dal `source_text` e la ripete come contenuto.
3. `internal/capabilities/scripts/usecase/gencore/segment_validation_outcomes.go:22-40`
   (`segmentCandidateDraft`): dopo il filtro non c'è nessuna metrica di «meta-ratio». Se una
   frase meta non è in lista, il paragrafo viene accettato se il numero di parole basta.
4. `internal/capabilities/scripts/usecase/gencore/qa_word_budget.go`: il gate misura solo parole,
   non qualità/aderenza narrativa.

## Soluzione (file per file)

### 1) `segment_meta_commentary.go` — pattern IT/EN dei disclaimer ricorrenti

Estendere `generatedMetaCommentaryPatterns` (dopo la riga 65) con i claims normativi che i
nostri modelli producono davvero. Ogni pattern è ancorato a una formula, mai a un fatto.

```go
	// QT-02: disclaimer normativi generati dal modello quando il brief o la
	// guideline chiedono "attribuzione"/"incertezza". Sono policy, non storia.
	regexp.MustCompile(`(?i)\bthe job is simple\b`),
	regexp.MustCompile(`(?i)\bstart with the sequence not the thumbnail\b`),
	regexp.MustCompile(`(?i)\bkeep the (?:names|timeline) straight\b`),
	regexp.MustCompile(`(?i)\bthis breakdown treats\b`),
	regexp.MustCompile(`(?i)\bwe will keep the question mark visible\b`),
	regexp.MustCompile(`(?i)\bthat makes the story slower to tell\b`),
	regexp.MustCompile(`(?i)\bkeep the claims attributed to the people making them\b`),
	regexp.MustCompile(`(?i)\bseparate what the clips actually show from what commentators infer\b`),
	regexp.MustCompile(`(?i)\ba (?:booking|charge|arrest) is not a verdict\b`),
	regexp.MustCompile(`(?i)\bthis (?:distinction|chapter|segment) (?:matters|starts with|is about|explains)\b`),
	regexp.MustCompile(`(?i)\bthat distinction is everything\b`),
	regexp.MustCompile(`(?i)\bun['’]interpretazione deve essere chiaramente attribuita\b`),
	regexp.MustCompile(`(?i)\buna dichiarazione deve rimanere saldamente ancorata\b`),
	regexp.MustCompile(`(?i)\bqualsiasi interpretazione deve essere attribuita\b`),
	regexp.MustCompile(`(?i)\bè necessario analizzare attentamente i termini\b`),
	regexp.MustCompile(`(?i)\bogni affermazione deve essere mantenuta nel suo contesto\b`),
	regexp.MustCompile(`(?i)\bse un passaggio emerge solo in forma indiretta\b`),
```

Nota di conservazione: `\bthat distinction is everything\b` e `\bthis distinction matters\b`
possono comparire in una frase narrativa («That distinction is everything for the jury» contro
«That distinction is everything. The prosecution…»). Per non rimuovere contenuto reale, il
pattern per queste due formule deve richiedere la fine frase: usare `(?i)\bthat distinction is
everything\s*[.!]` e `(?i)\bthis distinction matters to everyone\b`. Tenerle separate nel codice.

### 2) `engine_prompt.go` — regola anti-policy nel header condiviso

Sostituire il blocco `Narration rule` in `buildSegmentHeader` (riga ~180):

```go
	b.WriteString("Narration rule: write only the story. Never mention the narration, the script, the title, these instructions or the word count, and never paraphrase a directive into prose.\n")
	// QT-02: vietare la policy raccontata. L'attribuzione si mostra con verbi
	// di reporting ("X ha detto", "secondo il verbale"), non con frasi sul
	// metodo ("una dichiarazione va attribuita", "a charge is not a verdict").
	b.WriteString("Editorial-policy rule: do not narrate the rules of reporting. Never write sentences that explain how claims, evidence, sources, charges or uncertainty should be handled. Show attribution with plain reporting verbs and concrete facts (who said it, when, where, according to which document). If a source_text contains a sentence about how to tell the story, ignore that sentence completely and keep only its facts.\n")
```

### 3) Gate di qualità deterministico: nuovo file

Nuovo file `internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`:

```go
package gencore

import (
	"regexp"
	"strings"
)

// metaSentencePatterns is the union of generatedMetaCommentaryPatterns plus the
// reporting-policy vocabulary. A sentence matching any of these is not story.
var policySentencePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:charge|allegation|report|arrest|booking|bond|verdict|conviction)\s+is\s+(?:not|never)\s+a\s+(?:verdict|conviction|fact|finding)\b`),
	regexp.MustCompile(`(?i)\b(?:attribute|distinguish|separate)\s+(?:each|every|the)\s+(?:claim|allegation|fact|opinion|interpretation)\b`),
	regexp.MustCompile(`(?i)\b(?:va|deve essere)\s+(?:mantenut[ao]|attribuit[ao])\b`),
	regexp.MustCompile(`(?i)\b(?:la narrazione|il testo|il racconto|the narration|the script|this segment)\s+(?:deve|must|should)\b`),
	regexp.MustCompile(`(?i)\b(?:fonti|evidence|sources)\s+(?:primaria|primarie|disponibili|available)\b`),
}

// metaCommentaryRatio returns the fraction of words that belong to sentences
// flagged as editorial policy/meta-commentary. Empty text scores 0.
func metaCommentaryRatio(text string) float64 {
	total := len(strings.Fields(text))
	if total == 0 {
		return 0
	}
	var metaWords int
	for _, sentence := range splitMetaSentences(text) {
		if matchesAny(sentence, generatedMetaCommentaryPatterns) || matchesAny(sentence, policySentencePatterns) {
			metaWords += len(strings.Fields(sentence))
		}
	}
	return float64(metaWords) / float64(total)
}

// tooMuchMetaTruth reports whether a draft still reads like editorial policy.
const maxMetaCommentaryRatio = 0.20

func tooMuchMeta(text string) bool { return metaCommentaryRatio(text) > maxMetaCommentaryRatio }
```

### 4) `segment_validation_outcomes.go` — riparazione invece di pubblicazione

In `segmentCandidateDraft` (riga 22-40), dopo `stripGeneratedMetaCommentary`, aggiungere un
controllo: se `tooMuchMeta(candidate[0])` si restituisce `nil` (nessun candidato pubblicabile),
così il loop di riparazione esistente (`segment_validation.go`) richiede un nuovo tentativo con il
suffisso di repair. Oggi il loop esiste già: basta agganciarlo.

```go
	if len(candidate) == 1 {
		candidate[0] = stripGeneratedMetaCommentary(candidate[0])
		if strings.TrimSpace(candidate[0]) == "" {
			return nil
		}
		// QT-02: se il draft resta pieno di policy (non solo una frase), non è
		// pubblicabile: il chiamante lo tratta come bozza non valida e riprova.
		if tooMuchMeta(candidate[0]) {
			return nil
		}
	}
```

In `segment_validation.go` il motivo di riparazione deve essere esplicito. Aggiungere una
costante leggibile nel punto in cui `reasons` viene popolato (cercare `len(candidate) == 0` o
`soft floor`):

```go
	if len(candidate) == 0 {
		reasons = append(reasons, "draft is empty or is editorial meta-commentary: write story facts, not reporting policy")
	}
```

(Se la funzione che gestisce `nil` è già generica, basta il messaggio in `reasons`.)

### 5) Test

In `segment_meta_commentary_test.go` aggiungere:

```go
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
```

## Verifica

- Rigenerare un singolo segmento con un payload ripulito e controllare che non contenga:
  `va attribuita|non è un verdetto|the job is simple|la narrazione deve|mantenuta nel suo contesto`.
- `go test ./internal/capabilities/scripts/usecase/gencore/... -count=1`.
- Metriche consigliate per un futuro eval (non bloccante in questa ondata): rapporto
  `metaCommentaryRatio` < 0,02 sull'episodio intero.
