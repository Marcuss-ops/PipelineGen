# 14 — [P1] YouTube: separare worker di estrazione dalla consegna Drive/index

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
internal/capabilities/youtube/jobs/job_handler.go:213–247: AwaitDelivery non è semplice attesa accidentale; commento stabilisce SUCCEEDED solo con Drive e index terminali; deferred config non toglie barriera. Report caso 99s cut + 613s barrier. #135 già tratta Drive fuori critical path.
## Implementazione
1. Definire stati progetto/API compatibili: estrazione locale LOCAL_READY + DELIVERY_PENDING/DELIVERING/DELIVERED/FAILED, oppure parent non terminal WAITING_DELIVERY ma senza lease worker di estrazione. Non segnare SUCCEEDED quando requisito Drive/index non soddisfatto. Audit consumer UI/orchestrator e endpoint prima di cambiare stato.
2. Transazione durable: commit clip/certificate + asset row + outbox per upload/index con identity idempotente asset_sha+dest+recipe, intent e dependencies (index/Drive secondo contratto). Dopo commit e result receipt rilasciare slot; distinguere local-only/probe/register=false; evitare perdita tra commit e enqueue. Aggiungere local artifact pin fino a delivery terminal.
3. Worker delivery separati con leases/fencing, retry/backoff+jitter, idempotent Drive identity e index upsert, rate/parallelism bounded e quota; gestire crash remote accepted/local ack missing con reconciliation. Parent rollup event-driven, termina solo tutti required terminal; failure delivery retry senza recut.
4. Preservare AwaitDelivery per callers sincroni opt-in o endpoint wait, non in worker slot; aggiornare polling/UI con progress locale vs delivery, cancellation policy e metriche. Coerenza tra storage/Drive/index e fetch path: non offrire asset a consumer che richiede Drive prima readiness.
5. Canary 1 worker e osservare backlog, storage headroom (ticket 01); alzare clip_indexer max solo se il DB/index sopporta concorrenza. Schema backward-compatible durante rollout.
## Accettazione
- Job 11 clip con delivery artificiale 10m: extraction slot restituito subito post-commit, successivo extract parte; parent non falsamente succeeded, retry upload non ricodifica.
- Crash tra commit/outbox, upload prima ack, index failure, cancel, queue full, quota 429, file stale/idempotency; nessun doppio Drive/index e no file GC premature.
- Misure P95 worker occupancy, local ready latency, delivery SLA, backlog e disk; non promettere azzeramento coda se altri bottleneck. Rollback sync barrier su nuovi job e drain outbox esistente.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/135
