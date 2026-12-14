# 08 — `/api/clips/transcript` restituisce ogni cue due volte (progressiva + completa)

**Data:** 2026-12-12
**Priorità:** P2 (leggere una trascrizione richiede uno script di dedupe)
**Osservato durante:** estrazione dei momenti salienti dai 7 video
**Area:** `internal/capabilities/youtube` (provider transcript),
`internal/platform/httpserver` (route `/api/clips/transcript`)
**Stato:** CHIUSO-CODICE (2026-12-13) — `ParseVTTEntries` ora usa `dedupeRollingCues` + `trimCueOverlaps` come il path testuale; test in `subtitles_parse_test.go`.

---

## 1. Cosa è successo

`GET /api/clips/transcript?url=<watch>&language=it` restituisce cue in coppia: la prima
con il testo **parziale** (la caption "progressiva" che YouTube mostra mentre la frase si
compone), la seconda con la frase **completa** e la stessa finestra temporale allargata:

```json
{"start_ms": 12400, "end_ms": 13120, "text": "e mia sorella siamo"}
{"start_ms": 12400, "end_ms": 13800, "text": "e mia sorella siamo insieme da tutta la vita"}
```

Se si leggono in ordine si ottiene un testo che ripete ogni frase una volta e mezza, e i
`start_ms` non sono monotoni rispetto ai testi. Sul batch Rossella (7 video) la
trascrizione grezza era ~1,9× la lunghezza reale; ho dovuto deduplicare sul prefisso comune
prima di poter scegliere le clip.

## 2. Causa

Il formato sorgente (le caption automatiche, `json3`/`srv1` di YouTube) contiene sia i
segmenti in corso di composizione sia quelli finali. Il provider li converte in cue senza
applicare la regola «una cue finale per frase»: il risultato è corretto come *stream* di
eventi, sbagliato come *trascrizione*.

## 3. Impatto

- Chi consuma l'endpoint per scegliere i tagli legge testo duplicato e finestre ambigue.
- I selettori automatici (analisi dei momenti salienti, `selection.mode="important"`)
  ricevono un input gonfiato: costo token doppio e rischio di tagliare la stessa frase due
  volte.
- Ogni consumatore riscrive lo stesso dedupe (io l'ho scritto nel job, non nel prodotto).

## 4. Fix

### 4.1 Dedupe canonico nel provider

Nel provider transcript, dopo la conversione:

```go
// Collapse YouTube's progressive/final caption pairs. A cue whose text is a
// strict prefix of the NEXT cue starting at the same ms is the in-progress
// render of that sentence, not a separate line: keep the longer one.
out := cues[:0]
for _, c := range cues {
    if n := len(out); n > 0 {
        prev := &out[n-1]
        if prev.StartMs == c.StartMs && strings.HasPrefix(c.Text, prev.Text) && len(c.Text) > len(prev.Text) {
            *prev = c
            continue
        }
    }
    out = append(out, c)
}
```

Regola esatta da rispettare: **stesso `start_ms`** e prefisso stretto. Due frasi vere che
condividono l'inizio ma partono in momenti diversi non vengono toccate.

### 4.2 Il contratto dichiara cosa sono le cue

Nel DTO della risposta aggiungere un campo di versione/semantica:

```json
{"segments": [...], "segments_semantics": "final_only", "source_format": "json3"}
```

I consumatori possono distinguere una risposta deduplicata da una grezza senza indovinare,
e un futuro cambio di semantica non è un breaking silenzioso.

### 4.3 Test con fixture reale

Salvare 200 righe di trascrizione vera (una delle 7 del batch) come fixture in
`internal/capabilities/youtube/testdata/` e fissare:

- numero di cue dopo il dedupe,
- monotonia di `start_ms`,
- assenza di testo che sia prefisso stretto della cue successiva con lo stesso inizio.

## 5. Verifica / criteri di accettazione

- [ ] `GET /api/clips/transcript?url=https://www.youtube.com/watch?v=Fh1Ug7_8qoo&language=it`
      → nessuna cue che sia prefisso stretto della successiva con lo stesso `start_ms`.
- [ ] La lunghezza totale del testo è ~1,0× la durata dettata (non 1,9×).
- [ ] `selection.mode="important"` sullo stesso video consuma ~metà dei token di prima.
- [ ] Il `dedupe_cues.py` del job Rossella diventa inutile (lo lascio nel job come prova,
      non come passaggio obbligatorio).

## 6. Esito (2026-12-13)

**Stato:** CHIUSO-CODICE in `f6900628d`, antenato di `HEAD` (`61fdbe67a`).

```bash
cd refactored
go test ./internal/platform/youtube/ -run TestParseVTT -count=1 -v   # 18 test, ok
```

Il dedupe è nel parser (`ParseVTTEntries` → `dedupeRollingCues` +
`trimCueOverlaps`), quindi vale sia per `/api/clips/transcript`, sia per il path
testuale. La prova live sull'endpoint (le quattro voci di §5) non è stata
rieseguita il 2026-12-13: il server non è stato interrogato in questa passata.
