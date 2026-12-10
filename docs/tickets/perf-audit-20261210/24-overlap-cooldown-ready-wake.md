# 24 — B7: overlap render/upload, cooldown sticky 30 s, wake su READY

**Stato:** parziale. Tre fix su quattro applicati; il DeliveryRunner resta da
cambiare.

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

## 24.4 `DeliveryRunner.tick()` blocca 4 slot su `wg.Wait()` — **da fare**

`VeloxEditiingg/DataServer/internal/...DeliveryRunner` (cercare `wg.Wait` nel
pacchetto deliveries) lancia il batch e attende il **più lento**: un upload
lento tiene fermi tutti e 4 gli slot anche quando gli altri sono finiti.

Piano:
1. Sostituire il wait-group unico con un semaforo a `N` slot e una goroutine
   per delivery; il tick successivo riempie solo gli slot liberi.
2. Persistere lo stato `in-flight` per delivery, così un riavvio non duplica.
3. Metrica `delivery_slot_idle_seconds` per provare il guadagno.

## 24.5 `PhaseRender` per `video.source.certify.v1` — **da verificare**

`VeloxEditiingg/DataServer/internal/store/sqlite_task_query.go:174-191` non
imposta `Phase`: la certificazione finisce in `PhaseRender` invece che in I/O,
quindi consuma uno slot render che non usa. Va mappata esplicitamente a
`PhaseIO` e coperta da un test sulla query.

## Verifica eseguita

```bash
cd VeloxEditiingg/DataServer && go build ./... && \
  go test ./internal/grpcserver/ ./internal/deliveries/providers/ ./internal/assets/
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go && go build ./...
```

## Rollback

- 24.1: rimettere `decrementPhase` solo nel defer.
- 24.2: rimuovere le due chiamate a `clearCapacityCooldown`.
- 24.3: tornare a `sess.signalPlacement()`.
