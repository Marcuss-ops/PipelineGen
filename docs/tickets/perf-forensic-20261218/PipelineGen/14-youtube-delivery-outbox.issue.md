# PipelineGen #135 — [P2] Estrazione e materialize: dedup per finestra e Drive fuori dal critical path

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/135

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:48Z

## Evidenza
Risoluzione 12 al commit c7c399c2d: 777 cut x 25 s, 772 finestre uniche (quindi non attribuire il costo a duplicati); 3.079 upload Drive sincroni riportati; 183 materialize x35 s, max 542 s. `YouTubeClipExistencePort.FindExistingClipID` segnalato come URL-only. Questo ticket riguarda residui del 16/12 non coperti dal #125 (completezza tracce).
## Soluzione
1. Profilo per operazione e source revision su lotto fisso: cut/encode, stage, upload, ASR/fetch, DB. Confermare i call site nel codice corrente e la policy effettiva di Drive prima di modificare.
2. Lookup canonico `(video_id, source_revision, start/end normalizzati, extraction_profile)` e unicità transazionale; singleflight per finestra, retry idempotente, compatibilità per asset storici; mai riusare una finestra diversa solo perché stesso URL. Asset non certificato non entra in assembly-ready.
3. Per intermedio overlay valutare cut-copy/NVENC su fixture, ma conservare source window esatta e certificare output; per delivery mantenere profilo canonico. Nessun fallback automatico CPU o degrado qualità per inseguire numeri.
4. Spostare solo upload intermedi non necessari alla consegna sulla outbox esistente se policy lo consente; CAS verificato, intent durable, retry/backpressure e drain; non perdere metadata né dichiarare pubblicato prima di Drive ID verificato.
5. Materialize: distinguere fetch per video/lingua/versione da binding per asset/placement; batch o singleflight solo se identità identica. Profilare prima l'outlier da 542s.
## Test/DoD
go test sui pacchetti youtube/mediaexec/asset realmente modificati; concorrenza 10 caller, stesso URL finestre diverse, crash prima/dopo upload, Drive indisponibile, track stale, canary ≥20 asset. Misurare p95 e upload sincroni before/after; target indicativi 5s/cut e p95 materialize 10s solo se verificati. Collegare docs/tickets/risoluzione-20261216/12-P2-estrazione-drive-materialize.md.

---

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

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/14-youtube-delivery-outbox.md) (branch di documentazione, non produzione).

## Verifica locale — 2026-12-18

- Il modo `deferred` è presente nella configurazione del servizio e il processo
  PipelineGen espone `VELOX_YOUTUBE_CLIP_DELIVERY_MODE=deferred`.
- L'intento Drive viene committato nella stessa transazione PostgreSQL della
  clip; il consumer carica video e sidecar, riconcilia l'identità Drive e marca
  `delivery_status=completed` soltanto alla fine.
- Il job YouTube prende uno snapshot non bloccante della delivery; se è ancora
  pending restituisce una deferral tipizzata, senza spendere retry e senza
  tenere lo slot mentre aspetta l'upload.
- Verificati localmente: commit/intent, payload incompleto, file scomparso o
  cambiato, upload di video+sidecar e retry dello stesso intent dopo un errore
  transitorio. `go test` passa per `app/modules/clips`, `youtube/jobs`,
  `youtube/usecase`, `app/wiring/buildbundle` e `postgres/media`.
- Restano fuori da questa verifica: crash/restart con un outbox PostgreSQL
  live, upload artificiosamente ritardato con misura della capacità liberata,
  canary reale e misure di backlog/delivery SLA. Ticket non chiudibile finché
  queste prove non sono registrate.
