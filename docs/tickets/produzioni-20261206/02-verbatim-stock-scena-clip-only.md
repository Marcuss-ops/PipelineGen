# Epilogo stock: il binding finisce sulle scene sbagliate e l'epilogo diventa clip-only

**Status:** RESOLVED (2026-12-06) — vedi «Implementazione» in fondo
**Priority:** P1 (fallimento a fine render e rischio di visuale sbagliata silenziosa)
**Area:** Stock binding / proiezione sulle scene / PUBLISHING_DOCUMENTS
**Observed:** 2026-12-06 (e già 2026-12-05)
**Job:** `job_1796546736192703681_16d41198`, `job_1796546675202160862_8160afc8`
**Payload:** `ops/jobs/produzioni-20261206/contorno-inchiesta-2026.v26-remy-it-20261206.generate.json`
(r13)

## Errore

```text
generate job handler: durable run failed:
status=FAILED stage=PUBLISHING_DOCUMENTS run attempt 1/3 code=ENQUEUE_FAILED
message=remote final job: final_job clip-only scene "epilogo-riflessione-01"
has no certified rendered clip for language "it":
refusing to hand the unmodified source clip to the runtime
(class=deterministic_contract stage=PUBLISHING_DOCUMENTS code=ENQUEUE_FAILED)
```

Lo stesso errore era già comparso il 2026-12-05 sui job
`job_1796500851563928469_3ed55bef`, `job_1796502316892013107_19b16305`,
`job_1796502327063775841_c3e15a07`, `job_1796502984170735680_e9021084`.

## Causa verificata

Il payload ha 50 segmenti: 22 `clip-*` e 22 `contesto-*` alternati (indici
0–43), poi i sei epiloghi (indici 44–49). I `stock_bindings` del `v26` sono:

| `segment_id` dichiarato | `index` dichiarato | scena che riceve il binding |
| --- | ---: | --- |
| `epilogo-riflessione-01` | 22 | `clip-12` |
| `epilogo-riflessione-02` | 23 | `contesto-12` |
| `epilogo-riflessione-03` | 24 | `clip-13` |
| `epilogo-riflessione-04` | 25 | `contesto-13` |
| `epilogo-riflessione-05` | 26 | `clip-14` |
| `epilogo-finale` | 27 | `contesto-14` |

`workunits.ApplyDurableStockBindings` (`internal/capabilities/scripts/workunits/scene_bindings.go`)
abbina **solo** `scene_id` e poi `index`; `segment_id` non viene mai letto e un
indice che non trova una scena viene saltato con `continue`. Le sei clip stock
quindi sono state assegnate alle scene centrali e l'epilogo è rimasto senza
`Stock`. Nel builder finale una scena senza binding viene instradata come
clip-only (`appendClipScene`), e `clipSceneRuntimeAsset`
(`final_job_clip_assets.go:133-140`) pretende un render certificato che per uno
stock non esiste: da qui il messaggio.

La variante `v30`/r17 usa gli stessi `segment_id` ma `index: 44–49` e consegna i
cinque video: `source_text_verbatim` quindi **non c'entra**. Nella sessione era
stato attribuito al verbatim perché il `v27` aveva tolto il flag e il `v30`
l'aveva rimesso insieme agli indici corretti: due variabili cambiate insieme.

## Impatto

- Fallimento a `PUBLISHING_DOCUMENTS` dopo TTS e 49 render.
- Peggiore della sola perdita del job: se l'epilogo non fosse stato l'unico
  consumatore critico, il run avrebbe pubblicato **clip stock sbagliate a metà
  script** senza alcun errore. Il binding sbagliato è silenzioso.
- Ogni payload che scrive `segment_id` + `index` a mano è esposto: nessuna
  verifica che i due identifichino la stessa scena.

## Criteri di accettazione

1. `segment_id` è l'identità primaria del binding; `index` è solo fallback
   legacy e deve essere verificato contro la scena risolta.
2. Un binding che non trova la scena fallisce con un errore tipizzato
   (`STOCK_BINDING_UNBOUND`) che nomina `segment_id` e `index`, mai `continue`.
3. Dopo la proiezione vale l'invariante `len(StockBindings) == scene con Stock`
   (una per binding, nessuna in più); violazione = errore prima di TTS/render.
4. Il preflight simula la proiezione sui soli segmenti (senza LLM) e rifiuta un
   indice incoerente con `segment_id`.
5. Test di regressione: payload a 50 segmenti con binding `segment_id:
   epilogo-*` e indice sbagliato → errore di validazione, non un binding su
   `clip-12`.
6. Test che dimostri che `source_text_verbatim` + stock produce sei scene stock
   (la variante `v30` come fixture).

## Implementazione (2026-12-06)

1. **Resolver unico.** `workunits.ApplyDurableStockBindings` e
   `ApplyDurableStockBindingToScene` risolvono prima `segment_id`, poi
   `scene_id`, e solo senza identità usano `index` come ordinale del corpo.
   `StockBindingInput` decodifica ora anche `IndexSet`: un `index` assente non
   viene confuso con `index: 0`. Se il payload dichiara sia l'identità sia
   l'indice, i due devono concordare; un indice stantio è un errore
   `stock binding <id>: index N does not match the scene position M`.
2. **Nessun `continue` silenzioso.** Un `segment_id` che non trova una scena
   non fissa, un indice fuori range e due binding sulla stessa scena sono
   errori. La proiezione batch restituisce `error`, il percorso streaming lo
   propaga da `emit`, lo snapshot replay lo propaga al chiamante. Il runner
   fallisce in `GENERATING_SCENE_TEXT` con la causa annotata.
3. **Invariante dopo lo streaming.** `ValidateStockBindingsApplied` riprova il
   mapping sulla lista finale: ogni binding deve risolvere, la scena deve
   portare `Stock`, nessun target duplicato.
4. **Preflight senza LLM.** `payloadcheck.StockBindingErrors` (usato da
   `SubmissionErrors`, quindi sia `/api/script/preflight` sia `/api/script/generate`
   sia `velox preflight`) rifiuta `STOCK_BINDING_UNBOUND`,
   `STOCK_BINDING_INDEX_MISMATCH`, `STOCK_BINDING_INDEX_OUT_OF_RANGE` e
   `STOCK_BINDING_DUPLICATE`. `scene_id` puro resta accettato: è un id che il
   payload non possiede.
5. **Final job tipizzato.** Se una scena dichiarata stock dal payload arriva al
   builder senza binding, `appendSegment` restituisce `STOCK_BINDING_LOST`
   invece di instradarla come clip-only; `failure_class` la classifica
   deterministica.

Test: `runner_stock_binding_identity_test.go` (identità vince l'indice, indice
stantio, unbound, fuori range, duplicato, lost binding),
`payloadcheck_stock_binding_test.go` (422 sul payload v26, accettazione del
v30, unbound, fuori range, duplicato, scene_id),
`final_job_stock_binding_lost_test.go`.

Verifica eseguita: `go test ./internal/capabilities/scripts/` (PASS),
`go test ./internal/capabilities/scripts/payloadcheck/` (PASS),
`go test ./internal/capabilities/scripts/finaljob/ ./internal/capabilities/scripts/jobs/`
(PASS).

Verifica runtime (2026-12-06): un binding con `segment_id` e senza `index` è
stato rifiutato perché la riserializzazione del round trip aggiungeva
`"index":0`, che il decode successivo leggeva come posizione esplicita.
`StockBindingInput.MarshalJSON` ora omette il campo quando non è stato
dichiarato; test `TestStockBindingInputMarshalKeepsAbsentIndexAbsent`.

## Note

