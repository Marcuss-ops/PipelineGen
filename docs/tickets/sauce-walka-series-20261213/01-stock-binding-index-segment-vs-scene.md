# 01 — `stock_bindings.index` non può soddisfare preflight e runtime insieme

Stato: **CHIUSO** (2026-12-13)
Osservato: 2026-12-13 16:43–16:52 UTC
Job: `job_1797180270293910353_86a0d74e` (runtime), preflight-only sullo stesso
payload (rifiuto 422)
Payload: `ops/jobs/sauce_walka_series_20261213/payloads/sauce-walka-massive-raid-20261213.generate.json`

## Sintomo

Con `index` scritto come posizione del segmento (37 per `epilogue-02`), il run
fallisce in `GENERATING_SCENE_TEXT`:

```
stock binding epilogue-02: index 37 does not match the scene position 19
```

Con `index` scritto come posizione della scena (18…30), il preflight rifiuta il
payload:

```
STOCK_BINDING_INDEX_MISMATCH: stock_bindings[7] segment_id "epilogue-08"
sits at segment position 43 but declares index 25; the runtime would bind a
different scene
```

I due numeri sono corretti entrambi: 43 è la posizione in
`script_params.segments`, 25 è la posizione della scena dopo la fusione clip +
commento. Non esiste un valore che passi i due gate.

## Causa

Le due verifiche misurano spazi diversi:

| Gate | File | Cosa conta |
|---|---|---|
| preflight e submit | `internal/capabilities/scripts/payloadcheck/stock_bindings.go:29-47` | indice del segmento in `script_params.segments` |
| runtime | `internal/capabilities/scripts/workunits/scene_bindings.go:54,195` | `bodyOrdinal`, cioè la posizione della **scena** |

La fusione è la regola normale, non un caso limite: un segmento `clip` e il suo
segmento `commento`/`chapter` portano la stessa `clip_id`, quindi diventano una
scena sola. Il payload di questa sessione ha 49 segmenti (5 clip + 5 commenti,
13 capitoli + 13 clip, 13 epiloghi) e 31 scene.

Il ticket `docs/tickets/produzioni-20261206/02-verbatim-stock-scena-clip-only.md`
aveva già fissato la regola "segment_id è l'identità, index è fallback" e ha
aggiunto il confronto. Il confronto però è stato scritto con due definizioni di
posizione diverse, quindi un payload con scene fuse non può dichiarare `index`
in nessun modo.

## Impatto

- Ogni payload longform con epilogo stock e clip fusa perde il job in
  `GENERATING_SCENE_TEXT` oppure non passa il preflight.
- Il campo è documentato come opzionale; il messaggio d'errore suggerisce un
  numero che l'altro gate rifiuta, quindi chi legge non ha una via d'uscita
  evidente.
- Aggiramento usato: rimuovere del tutto `index` (solo `segment_id`). Funziona,
  ma è una regola non scritta.

## Criteri di accettazione

1. Un binding con `segment_id` valido e `index` assente passa entrambi i gate
   (già vero oggi).
2. Con `segment_id` valido e `index` presente, i due gate devono misurare la
   stessa posizione. Scegliere UNA definizione e usarla in entrambi i punti.
3. Test di regressione: payload con 49 segmenti e 31 scene, binding
   `segment_id: epilogue-08` più `index` corretto → accettato da
   `payloadcheck.SubmissionErrors` e da `ApplyDurableStockBindings`.
4. Messaggio d'errore che nomina la definizione attesa ("segment position" o
   "scene position"), non solo il numero.

## Fix proposto

La posizione della scena è quella che conta al runtime, quindi il preflight deve
proiettare i binding sulle scene con la stessa fusione:

- esporre da `workunits` la proiezione usata dal runner (o una funzione pura
  equivalente) e chiamarla da `payloadcheck` invece di contare i segmenti;
- in alternativa, quando `segment_id` risolve, il runtime non confronta più
  `index` e lo tratta come informazione storica.

La prima opzione è preferibile: un solo calcolo, usato da tutti i gate.

## Evidenza

- `job_1797180270293910353_86a0d74e` — errore runtime con `index: 37`.
- Preflight-only del 2026-12-13 16:52Z — `STOCK_BINDING_INDEX_MISMATCH` con
  `index: 25`.
- Payload finale senza `index`: `/api/script/preflight` `ok=true`, poi
  `job_1797182678925707207_86400959` in esecuzione.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

La correzione è più piccola del "fix proposto": **la scena porta già la posizione
del segmento**, quindi i due gate possono misurare lo stesso numero senza
costruire una proiezione nuova.

### Fatti verificati

| Punto | File | Riga | Cosa usa oggi |
|---|---|---|---|
| preflight | `internal/capabilities/scripts/payloadcheck/stock_bindings.go` | 35-39 | `position[segment_id] = i` su `script_params.segments`: posizione del segmento |
| runtime, batch | `internal/capabilities/scripts/workunits/scene_bindings.go` | 53-55 | `position` = indice in `body`, cioè la scena non-fixed |
| runtime, streaming | idem | 194-196 | `bodyOrdinal` |
| nascita della scena | `internal/capabilities/scripts/runner_scene_materialization.go` | 200-207 | `Index: i`, posizione del segmento |
| uso già esistente | `workunits/scene_bindings.go` | 246 | `StreamingBodyOrdinal` usa `scene.Index` come indice di segmento |

Quindi `contract.Scene.Index` **è** la posizione in `script_params.segments`: è lo
spazio che il payload può esprimere e che il preflight già usa.

### Passi

1. `workunits/scene_bindings.go`, `resolveStockBindingTarget` (riga 47): sostituire
   il confronto con l'ordinale di corpo con la posizione del segmento.

   ```go
   if input.IndexSet && scenes[index].Index >= 0 && input.Index != scenes[index].Index {
       return -1, fmt.Errorf("stock binding %s: index %d does not match the segment position %d (index is the position in script_params.segments)", identity, input.Index, scenes[index].Index)
   }
   ```

2. Stessa funzione, ramo senza identità (riga 63): un binding con solo `index` è
   una posizione di segmento, non un ordinale di corpo. Rifiutare se
   `req.ScriptParams.Segments[input.Index].NoVoiceover` (un taglio fixed non è una
   scena di corpo), altrimenti cercare la scena con `scene.Index == input.Index`.

3. `ApplyDurableStockBindingToScene` (riga 185): usare `scene.Index` e tenere
   `bodyOrdinal` solo come ripiego quando la scena non ha un indice.

   ```go
   position := scene.Index
   if position < 0 {
       position = bodyOrdinal
   }
   ```

   Non cambiare la firma: `StreamingBodyOrdinal` resta com'è e ha il suo test
   (`scene_bindings_streaming_test.go`).

4. `payloadcheck/stock_bindings.go`: la regola è già corretta ("sits at segment
   position"). Non toccarla.

5. Test nuovi in
   `internal/capabilities/scripts/workunits/scene_bindings_index_space_test.go`:
   - quattro segmenti, le scene 1 e 2 fuse in una scena con `Index: 1`; binding
     `segment_id` + `index: 1` → `ApplyDurableStockBindings` senza errore e stock
     sulla scena fusa;
   - stesso fixture con `index: 0` → errore che nomina "segment position".
   In `internal/capabilities/scripts/payloadcheck/payloadcheck_stock_binding_test.go`:
   lo stesso fixture passa `SubmissionErrors` con `index` uguale alla posizione del
   segmento.

6. Prova live sul payload della sessione, con `index` rimesso sugli epiloghi
   (posizione del segmento, non della scena):

   ```bash
   cd refactored
   VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh \
     ops/jobs/sauce_walka_series_20261213/payloads/sauce-walka-massive-raid-20261213.generate.json \
     sauce_walka_series_20261213
   # atteso: ok, nessun STOCK_BINDING_INDEX_MISMATCH
   ```

### Criterio di chiusura

Il payload con 49 segmenti, 31 scene e `index` su ogni epilogo passa il preflight
**e** arriva oltre `GENERATING_SCENE_TEXT` senza
`index N does not match`. I due gate sono coperti dallo stesso fixture di test.

### Esito (2026-12-13)

`workunits/scene_bindings.go` confronta ora `index` con la posizione in
`script_params.segments`: `segmentPositionForScene` risolve per ID del segmento,
poi `scene.Index`, e `bodyOrdinal` resta il ripiego per richieste senza
`script_params`. `ApplyDurableStockBindingToScene` usa la stessa posizione. Il
messaggio nomina "segment position". Test:
`scene_bindings_index_space_test.go` (scena fusa, indice corretto accettato,
ordinale di corpo rifiutato, binding di solo indice) più i test esistenti
aggiornati alla stessa semantica. Il preflight non cambia.
