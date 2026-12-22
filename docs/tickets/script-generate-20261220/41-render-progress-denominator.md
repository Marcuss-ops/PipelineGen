# SG-41 · Contatore progresso `render 6/5..38/5` superiore al denominatore

**Stato:** PARZIALE · migrazione strutturale completata il 22/12; resta solo la verifica live su un job Villa Milano reale

**Priorità:** P1

**Area:** `internal/capabilities/scripts/scene_ready_coordinator.go`, `internal/capabilities/scripts/runner_localized_render.go`, `internal/capabilities/scripts/runner_stage_heartbeat.go`

**Evidenza:** `TestRenderProgressNeverReportsMoreCompletedThanTotal`, `TestSG41FixedMediaDispatchIsSingleSourceOfTruth`, `TestSG41PlannedTotalCoversWholeFanOut`, `TestSG41StructuredRenderProjection`, `TestSG41ProjectionNeverClaimsCompletedAboveTotal`, `TestSG41ResultSnapshotSeparatesCacheHits`. Comando: `go test ./internal/capabilities/scripts/... -run 'SG41|RenderProgress' -count=1` → OK.

**Correlati:** SG-28 (contatore run), `docs/tickets/2026-12-20-finaljob-audio-encode-timeout.md`

## Problema ed evidenza verificata

Durante i run v20, v21, v22 e v23 (righe 66012, 66570, 70617, 70807, 70918, 70957 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`) il tracker del job padre ha stampato avanzamenti impossibili:

- v21 (`job_1797790725106059907_971f1715`): `render 6/5`, `render 7/5`, `render 18/5`
- v22: `render 13/5`, `render 25/5`, `render 33/5`, `render 38/5` (mentre il media plan conteneva 119 clip uniche!)

La percentuale restava fissata a 70% o 85% e operatori/watcher non potevano distinguere quanti render mancassero davvero né se il contatore indicasse una consegna completa.

**Aggiornamento 22/12:** il job `job_1797926967692216037_02c70028` (`villa_milano_02_longform_v2`) ha emesso progressi `render 163/5` … `render 169/5` tra le 08:47Z e le 08:49Z, poi è stato annullato alle 08:55Z con progresso 85%. Il valore 169 con denominatore 5 è lo stesso difetto, osservato su un job di produzione e non solo sui canarini v20–v23.

## Causa radice verificata nel codice

In `internal/capabilities/scripts/scene_ready_coordinator.go`:

- `renderProgress()` (righe 717–721) calcola:
  ```go
  return len(c.rendered) + len(c.failures), c.rendersDispatched
  ```
- `c.rendersDispatched` viene incrementato **solo** in due punti:
  - `enqueueSceneLocalizedRender` (riga 530): `+1`
  - `launchFixedMediaRenderNow` (righe 548–554): `units * langs` **solo se** `c.req.Render.Enabled && fixedMediaNeedsLocalizedRender(c.req, scene)`.
- In parallelo, i callback `OnRendered` e `OnFailed` (righe 472–483 e 556–567) appendono sempre in `c.rendered` e `c.failures`, anche per unità che non erano state incluse nel conteggio `c.rendersDispatched` (es. render body clip, cache hit o mismatch tra `fixedRenderLanguages` qui e il fan-out effettivo inside `c.runner.launchFixedMediaRenders`).
- In `internal/capabilities/scripts/runner_stage_heartbeat.go` (righe 536–567) il rapporto `pct := completed * 100 / total` viene clampato a `100`, quindi `38/5` resta bloccato al tetto della banda di stage mentre la stringa continua a mostrare `render 38/5`.

## Soluzione passo per passo

1. **Rendere `c.rendersDispatched` l'unico risultato di ciò che viene effettivamente accodato**:
   - Modificare `Runner.launchFixedMediaRenders` (o aggiungere una callback `OnDispatched func()`) così da incrementare `c.rendersDispatched` **esattamente una volta** per ogni unità render realmente lanciata (e **nello stesso punto** in cui viene registrato il sink `OnRendered`/`OnFailed`).
   - Rimuovere il calcolo duplicato `units * langs` in `launchFixedMediaRenderNow` (righe 548–554): calcolare la stessa formula in due posti diversi è la fonte garantita della deriva.
2. **Separare i contatori per unità uniche, cache hit e fallimenti**:
   - Esporre campi strutturati nel payload di progresso (`runner_stage_heartbeat.go:567`):
     - `completed` (render certificati nuovi)
     - `reused` (cache hit validi)
     - `failed` (unità fallite)
     - `total` (totale unità pianificate/dispatched, sempre `>= completed + reused + failed`)
   - Mantenere `detail` leggibile come `"render 38/124"` (o `"render 38/124 (cache 12, fail 0)"`).
3. **Aggiungere una guardia fail-safe e log strutturato sull'invariante `completed <= total`**:
   - Se per un bug futuro `completed + failed > total`, emettere un `warn` strutturato con `job_id`, `stage`, `completed`, `failed`, `total` invece di stampare silenziosamente `38/5` come se fosse normale.
   - Se `total == 0`, non calcolare percentuali fittizie né dichiarare completamento.
4. **Escludere gli overlay/clip non renderizzati dal denominatore, ma includere tutti i render che invocano il sink**:
   - Verificare che `pendingRenders` e `pendingFixed` siano entrambi inclusi nel `total` iniziale già al momento di `dispatchPendingRenders()`, così `total` non salta bruscamente da 5 a 124 durante l'esecuzione.

## Test da aggiungere

1. Estendere `internal/capabilities/scripts/scene_ready_wait_observer_test.go`:
   - Caso 1: 5 clip intro fixed-media + 119 clip body + cache hit: asserire che `total == 124` (mai `5`) e che in ogni snapshot osservato valga `0 <= completed <= total`.
   - Caso 2: `fixedMediaNeedsLocalizedRender` falso ma un callback `OnRendered` viene comunque invocato per test: verificare l'emissione del warning e che il contatore non inganni i chiamanti.
2. Test su `runner_stage_heartbeat.go`:
   - Asserire formato di `detail` e campi JSON strutturati (`completed`, `reused`, `failed`, `total`) senza sforamento della banda percentuale.

## Aggiornamento 22/12 — fail-safe immediato

Il caso `render 169/5` del job `job_1797926967692216037_02c70028` non può
più essere emesso: sia `sceneReadyCoordinator.renderProgress()` sia
`localizedRenderProgressLocked()` crescono il denominatore fino al numero di
unità terminali osservate. Il test
`TestRenderProgressNeverReportsMoreCompletedThanTotal` riproduce il valore
169 con denominatori storici pari a 5 su entrambi i punti di proiezione.

## Migrazione strutturale completata (22/12)

- `launchFixedMediaRenderNow` non stima più `units * langs`: il conteggio
  avviene solo in `fixedMediaRenderSink.OnDispatched`, chiamato nello stesso
  punto in cui vengono legati `OnRendered`/`OnFailed`.
- `sceneReadyCoordinator.recordRenderDispatched()` è l'unico incremento di
  `rendersDispatched`, usato sia dal percorso regolare sia da quello fixed.
- `wait()` calcola `plannedRenders = expectedRenderUnits(req, scenes)`
  all'apertura della barriera: il denominatore iniziale copre intro e body.
- `renderProgressSnapshot` espone `completed`, `reused`, `failed`, `total` e
  `terminal`; `writeRenderProgress` emette `detail` leggibile
  (`"50/124 (cache 12, fail 0)"`) e i campi strutturati nel progress event.
- L'invariante `terminal <= total` è difesa in due punti (snapshot e
  proiezione) con warning strutturato; il test con `169/5` verifica il clamp.

Resta fuori dal repository la sola verifica osservativa su un job di
produzione: nessun job reale è stato rilanciato o modificato.

## Criteri di chiusura

- [x] Rimossa la stima duplicata `units * langs` in `launchFixedMediaRenderNow`.
- [x] Un solo punto di verità incrementa `rendersDispatched` in simmetria 1:1 con i callback del sink.
- [x] `total` riflette l'intero piano (intro + body) sin dall'inizio del fan-out.
- [x] Campi strutturati `completed`/`reused`/`failed`/`total` e warning sull'invariante.
- [x] Regressione `169/5` clampata in snapshot e proiezione, con test verde.
- [ ] Su un job Villa Milano reale non compare mai `completed > total` in `jobs.current_detail` o negli eventi `progress` (verifica live esterna).
