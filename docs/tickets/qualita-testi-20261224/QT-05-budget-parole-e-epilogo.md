# QT-05 — Budget parole gonfiato con padding; epilogo ripetuto 2–3×

**Stato:** RISOLTO (2026-12-24)
**Evidenza:** `budget()` derivato dai beat nel builder (180–260 parole per beat, `min_total_words = 0.9×`); `repeatedSentenceRatio` / `tooMuchRepetition` in `script_quality_gate.go` integrate in `segment_validation_outcomes.go` (ratio > 0.10 → draft scartato); `repeatedSentenceInSegment` rifiutato al preflight in `generation_validator.go`; test in `script_quality_gate_test.go`.
**Priorità:** P1
**Area:** payload longform + `internal/capabilities/scripts/usecase/gencore/qa_word_budget.go`

## Sintomo

Lo script di sessione che ha creato i payload del 22/12 (`codex-session-01a29f3e-...md`
r. 8279-8386) faceva esattamente questo:

```python
append = ' In questa parte è utile fermarsi sui termini usati ...'
for s in i['script_params']['segments'][:-1]:
    s['source_text'] += ' ' + append
    s['target_words'] = len(s['source_text'].split())
ep = i['script_params']['segments'][-1]
ep['source_text'] += epilogue_add * 2          # ← ripetuto due volte
ep['target_words'] = len(ep['source_text'].split())
words = sum(s['target_words'] for s in i['script_params']['segments'])
i['script_params'].update({
    'target_words': words,
    'min_total_words': words - 100,
    'min_words': words - 150,
    'min_duration_ms': 1800000, 'max_duration_ms': 2700000,
})
```

Conseguenze verificate:

- il target parole nasce dalla lunghezza del **padding**, non dai fatti da raccontare:
  `malanga_coscienza-realta_20261222` → 5.400 parole minime con segmenti da 320 parole, così il
  modello è costretto a riempire (e riempie con il metodo);
- l'epilogo (`epilogo-finale`) ha `source_text` = blocco conclusivo × 2 → nel voiceover la sintesi
  finale viene ripetuta 2–3 volte;
- `min_words = total - 150` rende non pubblicabile un testo più asciutto, premiando la verbosità.

## Causa radice

1. Nessuna lunghezza di riferimento derivata dalla storia: il builder usa `len(source_text)`.
2. Nessun controllo di **duplicazione di frasi** nel testo generato o nel payload.
3. Le soglie `min_*` sono settate a mano a ridosso del target gonfiato.

## Soluzione (file per file)

### 1) Builder QT-03: budget derivato dai beat

In `ops/scripts/build_longform_story_payload.py` il budget si calcola dai beat e mai dal testo:

```python
def budget(segments: list[dict]) -> dict:
    total = sum(s["target_words"] for s in segments)
    return {
        "target_words": total,
        "segment_words": max(s["target_words"] for s in segments),
        "min_total_words": int(total * 0.9),
        "max_total_words": int(total * 1.15),
        "min_words": int(total * 0.85),
    }
```

Regola: `target_words` di un beat è una stima (180–260 parole) decisa dallo schema di storia,
non allungata aggiungendo testo al brief. Per un longform da 28 minuti (~5.500 parole) servono
≈ 24 beat da 230 parole, non 19 segmenti gonfiati a 320.

### 2) `segment_meta_commentary.go` — divieto di duplicazione

Nel gate di qualità (file `script_quality_gate.go` di QT-02) aggiungere:

```go
// repeatedSentenceRatio returns the fraction of sentences that repeat an
// earlier sentence verbatim (case/space-insensitive). A healthy script scores 0.
func repeatedSentenceRatio(text string) float64 {
	sentences := splitMetaSentences(text)
	if len(sentences) == 0 {
		return 0
	}
	seen := make(map[string]struct{}, len(sentences))
	var dup int
	for _, s := range sentences {
		key := strings.Join(strings.Fields(strings.ToLower(s)), " ")
		if len(key) < 25 {
			continue
		}
		if _, ok := seen[key]; ok {
			dup++
			continue
		}
		seen[key] = struct{}{}
	}
	return float64(dup) / float64(len(sentences))
}
```

Integrarne l'uso in `segment_validation_outcomes.go` (`segmentCandidateDraft`) insieme a
`tooMuchMeta`: se `repeatedSentenceRatio(candidate[0]) > 0.1` restituire `nil` e forzare il loop
di riparazione. Per l'epilogo, in `qa_word_budget.go` o nel validatore finale, fallire il job se
una singola frase di ≥ 25 caratteri compare 3+ volte nel testo completo (`Script`).

### 3) Validatore preflight sul payload

In `internal/capabilities/scripts/usecase/gencore/generation_validator.go` aggiungere un
controllo che rifiuta un segmento il cui `source_text` ripete una frase al proprio interno:

```go
	// QT-05: un epitaffio/boilerplate ripetuto dentro lo stesso source_text
	// triplica il testo senza aggiungere informazione.
	if dup := repeatedSentenceInSegment(s.SourceText); dup != "" {
		d = append(d, fmt.Sprintf("%s: script_params.segments[%d].source_text repeats its own sentence %q", ref, i, dup))
	}
```

```go
func repeatedSentenceInSegment(text string) string {
	seen := make(map[string]struct{})
	for _, raw := range splitMetaSentences(text) {
		key := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
		if len(key) < 40 {
			continue
		}
		if _, ok := seen[key]; ok {
			return strings.TrimSpace(raw)
		}
		seen[key] = struct{}{}
	}
	return ""
}
```

### 4) Soglie min/max

Con il builder QT-03 le soglie seguono il target reale (`±10/15%`). In `generation_validator.go`
nessuna regola nuova: le soglie attuali vanno solo riportate a valori derivati, non più
`words - 150` su testo gonfiato.

## Test

```go
func TestRepeatedSentenceInSegmentRejected(t *testing.T) {
	dup := "Il prossimo passo è controllare gli originali e confrontare le versioni. " +
		"Il fatto è accaduto il 23 dicembre a Kiev. " +
		"Il prossimo passo è controllare gli originali e confrontare le versioni."
	if got := repeatedSentenceInSegment(dup); got == "" {
		t.Fatalf("expected duplicated sentence detection")
	}
}

func TestRepeatedSentenceRatioCleanScript(t *testing.T) {
	clean := "Kiev non ha dormito. Sei ondate di attacchi nella notte. Almeno diciannove morti. " +
		"Orsini parla di munizioni. Zelensky chiede difese aeree."
	if r := repeatedSentenceRatio(clean); r != 0 {
		t.Fatalf("clean script flagged: %.2f", r)
	}
}
```

## Verifica

- Nessun episodio nuovo con `min_total_words` maggiore di 1,1 × `target_words`.
- Epilogo con una sola sintesi (nessuna frase ripetuta).
- Rigenerando `malanga_coscienza-realta` con il builder QT-03, il totale parole scende da
  ~3.400 (con padding) a ~2.800–3.200 di contenuto reale senza perdere informazione.
