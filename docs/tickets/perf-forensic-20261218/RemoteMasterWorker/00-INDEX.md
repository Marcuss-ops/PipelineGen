# RemoteMasterWorker — ticket server-side (Master 51 · Worker 57)

Controparte server dei ticket Producer 77 in [../PipelineGen/](../PipelineGen/). L'architettura remota resta: Producer 77 genera, Master 51 prepara/schedula, Worker 57 assembla in stream-copy, consegna asincrona su Google Drive. **Nessun assemblaggio locale sul Producer (PipelineGen #141 resta escluso); nessun worker aggiuntivo finché Master 51 è il collo di bottiglia.**

Ordine di implementazione concordato:

| Ordine | Ticket | Server | Priorità | Correlati Producer |
| --- | --- | --- | --- | --- |
| 1 | [01-preparation-lease](01-preparation-lease.md) | 51 | P0 | #144, #138 |
| 2 | [02-idempotent-prepare](02-idempotent-prepare.md) | 51 | P0 | #144, #24 |
| 3 | [03-persistent-cas-prewarm](03-persistent-cas-prewarm.md) | 51–77 | P0 | #134, #11 (RenderingGen) |
| 4 | [04-capabilities-avcc](04-capabilities-avcc.md) | 51–57 | P1 | RenderingGen #5 |
| 5 | [05-async-drive-delivery](05-async-drive-delivery.md) | 51–57 | P1 | #135 |
| 6 | [06-status-longpoll-dryrun](06-status-longpoll-dryrun.md) | 51–77 | P1 | #140, #134 |
| 7 | [07-worker-concurrency](07-worker-concurrency.md) | 57 | P2 | — |

Nota sul prewarm: il Producer 77 ha **già** prewarm incrementale parziale (`remote_final_job_prewarm.go`, `prewarm_batcher.go`, overlay publisher, stock snapshot). Non va riscritto: il ticket 03 ne completa la controparte Master (CAS persistente, ask-missing, promozione atomica) e ne certifica il tasso di riutilizzo. Le specifiche originali Producer restano integrali in [../PipelineGen/](../PipelineGen/) e [../README.md](../README.md).
