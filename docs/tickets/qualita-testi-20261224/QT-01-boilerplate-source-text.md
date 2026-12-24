# QT-01 — Boilerplate metodologico nei `source_text` + guardia strutturale

**Stato:** RISOLTO (2026-12-24)
**Evidenza:** `segment_meta_commentary.go` esteso con i pattern del boilerplate IT/EN; `generation_validator.go` rifiuta un `source_text` condiviso da 3+ segmenti (`duplicatedSourceSentence`); `ops/tools/purge_source_boilerplate.py` ripulisce i payload (`grep -rl "In questa parte è utile fermarsi" ops/jobs --include=*.json` → 0 file). Test: `go test ./internal/capabilities/scripts/usecase/gencore/...` verde.
**Priorità:** P0
**Area:** payload longform + `internal/capabilities/scripts/usecase/gencore`

## Sintomo

Tutti gli episodi longform del 22/12 (biglino, garlasco_news, garlasco_saggezza, malanga,
saggezza) hanno lo **stesso paragrafo di ~90 parole** in coda a 18 segmenti su 19:

> «In questa parte è utile fermarsi sui termini usati e verificare quale fonte sostiene ogni
> passaggio. Una dichiarazione va mantenuta nel suo contesto; un'interpretazione va attribuita a
> chi la propone; un dato tecnico va accompagnato da metodo e limiti. Se due ricostruzioni
> divergono, il disaccordo non autorizza a scegliere quella più spettacolare. Cerchiamo invece
> quali elementi le distinguono e quali controlli potrebbero risolvere la differenza. È così che
> il racconto resta comprensibile senza promettere più di quanto le fonti consentano.»

Prova: `grep -rl "In questa parte è utile fermarsi" ops/jobs --include=*.json` → **33 file**.
Prova a valle: 29 SRT in `data/media/voiceovers/` rileggono quella frase (es.
`scene_run_32aaf088-99fc-_80f843d3_saggezza_pensiero-critico_20261222_cap-02_it.srt`).

Il paragrafo è stato aggiunto da uno script one-off di sessione
(`codex-session-01a29f3e-...md`, r. 8279–8386) con `s['source_text'] += ' ' + append` *per
gonfiare il conteggio parole*, e mai rimosso.

## Causa radice nel codice

1. `internal/capabilities/scripts/usecase/gencore/engine_prompt.go:64` —
   `cleanSegmentSourceText()` chiama solo `stripSourceInstructionSentences`.
2. `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:30-48` —
   `sourceInstructionSentencePatterns` riconosce solo imperativi/meta-frame; il boilerplate è
   dichiarativo → **non viene filtrato**.
3. `engine_prompt.go:258` `buildSegmentBody` stampa `Source text:\n<segmentSource>` + `REWRITE
   RULE: rewrite this source text…`: il modello lo riscrive/espande e lo pubblica.
4. `internal/capabilities/scripts/usecase/gencore/generation_validator.go:199`
   `validateScriptSegmentShape` non controlla che i `source_text` dei segmenti siano distinti:
   un testo dup­licato in 18 segmenti passa il preflight.

## Soluzione (file per file)

### 1) `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go`

Aggiungere in coda a `sourceInstructionSentencePatterns` (dopo la riga 47) i pattern del
boilerplate noto, IT e EN. Non tocca frasi fattuali: ognuno richiede almeno due parole chiave
del framing metodologico.

```go
	// QT-01: il boilerplate "metodo" che i builder longform del 22/12 hanno
	// appeso a ogni source_text. È dichiarativo, non imperativo, quindi i
	// pattern QT-53 non lo vedevano. Rimuoverlo prima del prompt evita che un
	// modello piccolo lo espanda in narrazione.
	regexp.MustCompile(`(?i)^\s*in questa parte è utile fermarsi\b`),
	regexp.MustCompile(`(?i)\buna dichiarazione va mantenuta nel suo contesto\b`),
	regexp.MustCompile(`(?i)\bun['’]interpretazione va attribuita a chi la propone\b`),
	regexp.MustCompile(`(?i)\bse due ricostruzioni divergono\b`),
	regexp.MustCompile(`(?i)\bcerchiamo invece quali elementi le distinguono\b`),
	regexp.MustCompile(`(?i)\bè così che il racconto resta comprensibile\b`),
	regexp.MustCompile(`(?i)\bogni conclusione deve quindi restare proporzionata\b`),
	regexp.MustCompile(`(?i)\ble clip aiutano a seguire le parole e le domande\b`),
	// I source_text whack100 (24 payload) portano istruzioni redazionali vere.
	regexp.MustCompile(`(?i)^\s*treat the clip as a limited source\b`),
	regexp.MustCompile(`(?i)^\s*compare this material with\b`),
	regexp.MustCompile(`(?i)^\s*develop the chapter topic using\b`),
	regexp.MustCompile(`(?i)\bfocus for this passage:\s*`),
```

Nota: `stripSentencesMatching` divide per `.`/`!`/`?`; il boilerplate è 6 frasi separate, quindi
i pattern `^…` catturano l'attacco e i pattern `\b…\b` catturano le altre. Il risultato resta la
sola parte fattuale del brief.

### 2) `internal/capabilities/scripts/usecase/gencore/generation_validator.go`

Aggiungere una guardia **fail-fast** in `validateScriptSegmentShape` (dopo la validazione
`target/min/max`, circa riga 240) che rifiuta lo stesso `source_text` ripetuto in ≥ 3 segmenti.
Serve a impedire che un builder sbagliato rientri di nuovo.

```go
	// QT-01: un source_text condiviso da molti segmenti è quasi sempre un
	// boilerplate di padding, non contenuto. Lo rifiutiamo al preflight con il
	// nome della frase, così il payload si corregge prima di bruciare un job.
	if dup := duplicatedSourceSentence(sp.Segments, 3); dup != "" {
		d = append(d, fmt.Sprintf("%s: script_params.segments share the same source_text sentence %q in 3+ segments (likely boilerplate): replace each segment's brief with its own story beat", ref, dup))
	}
```

e in coda al file (o in un nuovo file `source_boilerplate_guard.go` nello stesso package):

```go
// duplicatedSourceSentence returns the first sentence longer than 50 chars that
// appears verbatim in at least minSegments segment source_texts.
func duplicatedSourceSentence(segments []scriptpkg.ScriptSegment, minSegments int) string {
	counts := make(map[string]int)
	first := make(map[string]string)
	for _, seg := range segments {
		seen := make(map[string]struct{})
		for _, raw := range splitMetaSentences(seg.SourceText) {
			s := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
			if len(s) < 50 {
				continue
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			counts[s]++
			if _, ok := first[s]; !ok {
				first[s] = strings.TrimSpace(raw)
			}
		}
	}
	for s, n := range counts {
		if n >= minSegments {
			return first[s]
		}
	}
	return ""
}
```

### 3) Pulizia dei payload esistenti

File nuovo `refactored/ops/scripts/purge_source_boilerplate.py` (da salvare nel repo, non in
`/tmp`), da lanciare una volta sui 33 file:

```python
#!/usr/bin/env python3
"""QT-01: rimuove dai payload longform il boilerplate metodologico e ricalcola i budget."""
import glob, json, re, sys

BOILERPLATE = [
    r"In questa parte è utile fermarsi sui termini usati e verificare quale fonte sostiene ogni passaggio\.",
    r"Una dichiarazione va mantenuta nel suo contesto; un[’']interpretazione va attribuita a chi la propone; un dato tecnico va accompagnato da metodo e limiti\.",
    r"Se due ricostruzioni divergono, il disaccordo non autorizza a scegliere quella più spettacolare\.",
    r"Cerchiamo invece quali elementi le distinguono e quali controlli potrebbero risolvere la differenza\.",
    r"È così che il racconto resta comprensibile senza promettere più di quanto le fonti consentano\.",
    r"Ogni conclusione deve quindi restare proporzionata alle fonti disponibili\.",
    r"Le clip aiutano a seguire le parole e le domande, ma una selezione non equivale all[’']intero archivio\.",
    r"Quando il materiale non chiarisce un dettaglio, lo lasciamo aperto invece di completarlo con una supposizione\.",
    r"Il prossimo passo è controllare gli originali, confrontare le versioni e aggiornare il racconto quando emergono informazioni verificabili\.",
    r"La curiosità resta importante, ma va accompagnata da attenzione al contesto, alle date e al metodo\.",
    r"Questa è la sintesi più solida che possiamo offrire oggi\.",
]
PAT = re.compile(r"\s*(" + "|".join(BOILERPLATE) + r")\s*", re.S)

def clean(text: str) -> str:
    return re.sub(r"\s{2,}", " ", PAT.sub(" ", text)).strip()

def main(paths):
    changed = 0
    for p in paths:
        d = json.load(open(p, encoding="utf-8"))
        touched = False
        for item in d.get("items", []):
            segs = item.get("script_params", {}).get("segments", [])
            for s in segs:
                before = s.get("source_text", "")
                after = clean(before)
                if after != before:
                    s["source_text"] = after
                    s["target_words"] = max(60, len(after.split()))
                    touched = True
            if touched:
                total = sum(s.get("target_words", 0) for s in segs)
                item["script_params"]["target_words"] = total
                item["script_params"]["min_total_words"] = max(0, total - 50)
                item["script_params"]["max_total_words"] = total + 50
                item["script_params"]["min_words"] = max(0, total - 100)
        if touched:
            json.dump(d, open(p, "w", encoding="utf-8"), indent=2, ensure_ascii=False)
            open(p, "a", encoding="utf-8").write("\n")
            print("cleaned", p)
            changed += 1
    print("files changed:", changed)

if __name__ == "__main__":
    paths = sys.argv[1:] or glob.glob("ops/jobs/**/*.json", recursive=True)
    main(paths)
```

Attenzione: dopo la pulizia i segmenti avranno ~140 parole di brief invece di ~320. Questo è
voluto: il target parole va poi rifissato dal builder QT-03, non dal padding. Per un episodio
da rigenerare subito, usare il target originale (235 parole/segmento) e lasciare che sia il
motore a espandere il fatto reale, non il disclaimer.

### 4) Verifica del filtro esistente

`engine_prompt.go:64` chiama già `cleanSegmentSourceText`, quindi dopo il punto 1 il boilerplate
viene rimosso anche a runtime sui payload non ripuliti (difesa in profondità). Il validatore del
punto 2 serve per non rispedire in produzione un payload che ripete lo stesso testo.

## Test da aggiungere

In `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary_test.go`:

```go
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
```

In `generation_validator` test (file esistente `generation_validator_test.go`, sezione segmenti):

```go
func TestValidateRejectsBoilerplateSharedAcrossSegments(t *testing.T) {
	seg := func(id string) scriptpkg.ScriptSegment {
		return scriptpkg.ScriptSegment{
			ID:         id,
			Topic:      id,
			SourceText: "Fatto specifico del segmento " + id + " con data e luogo. Una dichiarazione va mantenuta nel suo contesto; un’interpretazione va attribuita a chi la propone; un dato tecnico va accompagnato da metodo e limiti.",
		}
	}
	item := scriptpkg.GenerationItemV2{/* ... source e params minimi ... */}
	item.ScriptParams.Segments = []scriptpkg.ScriptSegment{seg("a"), seg("b"), seg("c")}
	if errs := item.Validate(); !strings.Contains(strings.Join(errs, " "), "share the same source_text sentence") {
		t.Fatalf("expected boilerplate guard, got %v", errs)
	}
}
```

## Verifica

```bash
grep -rl "In questa parte è utile fermarsi" ops/jobs --include=*.json | wc -l   # → 0
go test ./internal/capabilities/scripts/usecase/gencore/... -count=1
```

## Impatto

- La frase ripetuta sparisce dai payload e (grazie al filtro) anche dai prompt dei job futuri.
- Nessun cambiamento di schema o API pubblica.
- Rischio: il pattern `(?i)^\s*treat the clip as` è specifico per l'inglese; verificare che non
  rimuova una frase narrativa che inizia per «Treat…» in un payload di storia (test dedicato).
