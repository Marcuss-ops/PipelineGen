# 03 — I job `/api/clips/process` non applicano effetti

**Stato:** RISOLTO in `2fcfeb105` (documenti + guardrail `EXTRACTION_HAS_NO_EFFECTS`)
**Priorità:** P2
**Impatto:** sei famiglie di job del 2026-12-13 consegnano clip tagliate e
pulite, mentre l'operatore si aspetta glitch/chromatic/bloom.

## Sintomo

`h3_crew_20261213`, `andrew_tate_coffeezilla_20261213`, `king_azoulay_20261213`,
`fbi_kash_patel_20261213`, `wes_watson_20261213`, `vincent_fisher_20261213`
hanno prodotto clip senza alcun trattamento visivo.

## Causa

L'endpoint `POST /api/clips/process` decodifica `ExtractRequest`
(`internal/capabilities/youtube/dto/types.go`). Quel contratto **non ha un
campo effetti**, e il commento nel file lo dichiara: "no effects, no
transitions are applied". Il body è decodificato con `DisallowUnknownFields`,
quindi un `effects` aggiunto viene rifiutato con `unknown field` e il job non
parte.

Questo endpoint fa un taglio: nessuna GPU, nessun `clip.render`, nessun piano
di rendering. Gli effetti esistono solo nel contratto `clip.render` /
`output.render.effects` di `script.generate`.

## Soluzione — procedura

1. **Documentare il confine.** In `docs/operations/media-clip-discovery-and-review.md`
   e nello schema `script-generate-payload-schema.md` aggiungere una nota:
   "`/api/clips/process` taglia e basta; per un trattamento visivo serve
   `POST /api/clips/render` con `style_id` (catalogo `clip-style.v1`) oppure un
   payload `script.generate` con `output.render.effects`".
2. **Tabella di scelta nel README del job.** Nel README di ogni job
   `clips/process` scrivere che il risultato è grezzo e dove si aggiunge
   l'effetto dopo (clip.render per clip, oppure il payload di montaggio).
3. **Guardrail nel preflight locale (facoltativo, consigliato).** In
   `internal/capabilities/scripts/payloadcheck` (o in un preflight dedicato ai
   payload `ExtractRequest`) intercettare la chiave `effects` prima dell'invio e
   rispondere con un messaggio esplicito:

   ```
   EXTRACTION_HAS_NO_EFFECTS: /api/clips/process does not accept effects;
   enqueue clip.render with style_id after extraction
   ```

   Non serve toccare l'handler HTTP: il rifiuto esiste già, manca solo la
   spiegazione.
4. **Percorso consigliato per la prossima volta.** Per un look uniforme su un
   video lungo: `script.generate` con `output.render.effects` (clip archivio) e
   stock escluso. Per un singolo clip esistente: `POST /api/clips/render` con
   `{"source_asset_id": "...", "style_id": "fx-glitch"}`.

## Verifica

```bash
cd refactored
# il payload di estrazione non deve contenere "effects"
rg -n '"effects"' ops/jobs/h3_crew_20261213 ops/jobs/king_azoulay_20261213
# atteso: nessuna riga
```

## Criterio di chiusura

- La nota sul confine è nei due documenti operativi.
- I README dei job `clips/process` dicono che l'output è grezzo.
- Un payload di estrazione con `effects` produce un messaggio comprensibile,
  non solo `unknown field`.

## Cosa NON fare

- Non aggiungere `effects` a `ExtractRequest`: quel percorso non ha un piano di
  rendering, e un campo accettato e ignorato è peggio di un rifiuto.
- Non piegare l'endpoint di estrazione al renderer: la lane GPU ha un contratto
  separato.

## Esito (2026-12-13)

**Stato:** RISOLTO nel codice e nei documenti.

### Fatto

1. `docs/operations/media-clip-discovery-and-review.md`: nuova sezione
   "Visual treatment: extraction cuts are raw" con il contratto
   (`/api/clips/process` taglia e basta), i due percorsi che aggiungono un look
   (`/api/clips/render` con `style_id`, oppure `output.render.effects` in
   `script.generate`).
2. I sei README dei job del 2026-12-13 (`h3_crew`, `andrew_tate_coffeezilla`,
   `king_azoulay`, `fbi_kash_patel`, `wes_watson`, `vincent_fisher`) hanno la
   sezione "Output grezzo (nessun effetto)" con lo stesso messaggio.
3. Guardrail offline in `cmd/payloadlint`: riconosce un payload
   `ExtractRequest` (top-level `url` + `segments`) con una chiave `effects` e
   risponde `EXTRACTION_HAS_NO_EFFECTS: … enqueue POST /api/clips/render with a
   style_id after extraction, or use output.render.effects in a
   script.generate payload`. I dump dei job (nessun `url` top-level) restano
   ignorati.
4. Test `cmd/payloadlint/extraction_test.go`: payload con `effects` → 1
   fallimento con il messaggio giusto; payload normale → ok; dump → skipped.

### Prova

```bash
cd refactored
go test ./cmd/payloadlint/ -count=1
go run ./cmd/payloadlint -dir ops/jobs/h3_crew_20261213
# payloadlint: ok — 6 envelope(s) checked in ops/jobs/h3_crew_20261213
go run ./cmd/payloadlint -dir ops/jobs/fbi_kash_patel_20261213
# payloadlint: ok — 3 envelope(s) checked
```

Nessun falso positivo sui payload reali: non contengono `effects`.

### Residuo (fuori scope)

L'endpoint HTTP non è stato toccato: il rifiuto con `unknown field` resta, e il
percorso pulito è il preflight. Se serve un messaggio anche dall'API, si cambia
il decode nell'handler di estrazione, non il contratto.

### Chiusura (2026-12-13)

`git log -1 -- cmd/payloadlint/extraction_test.go` = `2fcfeb105`, antenato di
`HEAD` (`61fdbe67a`). Le prove del ticket sono state rieseguite:

```bash
go test ./cmd/payloadlint/ -count=1          # ok
go run ./cmd/payloadlint -dir ops/jobs/h3_crew_20261213
# payloadlint: ok — 6 envelope(s) checked
go run ./cmd/payloadlint -dir ops/jobs/fbi_kash_patel_20261213
# payloadlint: ok — 3 envelope(s) checked
```
