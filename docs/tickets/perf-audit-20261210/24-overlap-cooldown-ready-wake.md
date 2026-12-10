# 24 — B7: overlap render/upload, cooldown sticky 30 s, wake su READY

**Stato:** **fatto** nel codice (`VeloxEditiingg` commit `4509c8be` +
`f52a42b5`); resta il deploy congiunto Master 51 / Worker 57.

## 24.1 `decrementPhase` nel defer finale — **fatto**

`VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/worker/task_execution.go`
liberava `concurrencyLimiter` prima dell'upload (per sovrapporre il render
successivo) ma `decrementPhase(taskPhase)` restava nel defer di fine task.
Risultato: `activeRender` saturo per tutta la durata dell'upload e task
successivo rifiutato.

Fix: dopo il rilascio del limiter e prima di `PhasePublishing`:

```go
if phaseAccounted {
    w.decrementPhase(taskPhase)
    phaseAccounted = false
}
```

Il defer resta la rete di sicurezza per i rami di errore.

## 24.2 Cooldown 30 s mai azzerato — **fatto**

`VeloxEditiingg/DataServer/internal/grpcserver/handler_placement.go:35-71`
imposta `capacityFullCooldown = 30s` su `TaskRejected(capacity_full)` e nessun
evento lo azzerava. Il worker, dopo un errore, dormiva 2-30 s tenendo lo slot e
rispondeva `capacity_full` all'offerta immediata: il Master lo escludeva per
30 s anche dopo il completamento.

Fix:
- `workerSession.clearCapacityCooldown()`.
- Chiamato su `TaskResult` riuscito (handler_result.go), cioè quando lo slot è
  davvero libero.
- Chiamato su heartbeat **solo** se `renderJobsActive < maxParallelJobs`:
  un heartbeat che prova capacity libera è evidenza autoritativa, mentre
  azzerarlo a ogni battito renderebbe il cooldown inutile e riaprirebbe il
  reject/reoffer storm che il commento del codice vuole evitare.

## 24.3 Wake su PENDING → READY — **fatto**

Il fan-out di certificazione promuove task di **altri** job a READY, ma
`dispatchMessage` svegliava solo `sess.signalPlacement()` del worker che aveva
riportato il risultato. I peer idle aspettavano il ticker da 10 s.

Fix: `Handler.signalAllPlacements()` (snapshot delle sessioni sotto RLock,
poi `signalPlacement()` su ognuna) e uso nel case `TaskResult`. Il segnale è
non bloccante e coalescente.

## 24.4 `DeliveryRunner.tick()` blocca 4 slot su `wg.Wait()` — **fatto**

`DataServer/internal/deliveries/runner.go` lanciava il batch e aspettava il
**più lento**: un upload lento teneva fermi tutti e 4 gli slot anche quando gli
altri erano finiti.

Fix:
- `tick` calcola solo gli slot liberi (`maxInFlight - inFlightCount`), reclama
  quel numero di delivery e le lancia in goroutine; ritorna subito.
- `inFlight`/`inFlightCount` tracciano le consegne vive; il tick successivo
  riempie i posti liberati senza attendere il batch precedente.
- Gli errori di stato sono accodati e riportati al chiamante, non persi nel
  goroutine.
- Test `TestTickReturnsWhileDeliveryIsInFlight` pinna il ritorno immediato e
  il refill al tick successivo.

Residuo: una metrica `delivery_slot_idle_seconds` non è stata aggiunta; il
guadagno si misura dai log `delivery tick` e dal tempo di drain della coda.

## 24.5 `PhaseRender` per `video.source.certify.v1` — **fatto (lato worker)**

La premessa del ticket era imprecisa: `taskCandidatesFromDispatchableJobs`
lascia `Phase` vuota (`TaskPhaseUnknown`), quindi il matcher usa i `FreeSlots`
generali e **non** forza il render. Il consumo dello slot render avveniva sul
worker: `worker_capacity.go` classificava ogni executor sconosciuto come
`PhaseRender`.

Fix: `classifyExecutor` mappa `video.source.certify.v1` (e le sue versioni
`@N`) su `PhasePrefetch`; il task di certificazione non apre un motore di
render e ora usa il pool I/O. Non serve una modifica alla query SQL.

Il test `TestClassifyExecutorUsesPhasePools` ha inoltre scoperto un bug
pre-esistente: `asset_prefetch@N` e `artifact_publish@N` cadevano nel fallback
render perché il confronto usava una slice di 14/16 caratteri invece di 15/17.
Corretto con `strings.HasPrefix` in `f52a42b5`.

Verifica: `go test ./internal/worker/ -run 'Classify|Capacity'` (worker) e
`go test ./internal/placement/` (il fallback flat resta coperto).

## Verifica eseguita

```bash
cd VeloxEditiingg/DataServer && go build ./... && \
  go test ./internal/grpcserver/ ./internal/deliveries/ ./internal/deliveries/providers/ ./internal/assets/
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go && go build ./... && \
  go test ./internal/worker/ ./internal/publisher/
```

## Rollback

- 24.1: rimettere `decrementPhase` solo nel defer.
- 24.2: rimuovere le due chiamate a `clearCapacityCooldown`.
- 24.3: tornare a `sess.signalPlacement()`.
