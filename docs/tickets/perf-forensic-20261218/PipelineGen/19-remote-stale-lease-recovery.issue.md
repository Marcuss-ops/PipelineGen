# PipelineGen #144 — [P0] REMOTE_JOB_STALE e publishing: riconciliazione idempotente senza rifare il render

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/144

Stato GitHub: open; aggiornamento: 2026-12-18T06:47:59Z

# 19 — [P0] REMOTE_JOB_STALE e publishing: riconciliazione idempotente senza rifare il render

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report REMOTE_JOB_STALE 16.170s e PUBLISHING_DOCUMENTS_FAILED 10.039s; categorie potenzialmente sovrapposte, non sommarle senza dedup attempt. #114 e #127 già coprono retry e timeout capability; questo riguarda state/liveness e resume dopo handoff, non invalid_v2_plan (ticket 10).
## Implementazione
1. Ricostruire log producer/master/worker per failed job: remote id, plan SHA/rev, submission timestamp, heartbeat/lease TTL, last status/revision, network error, terminal outcome e artifacts. Classificare heartbeat lease expires vs status HTTP timeout vs missing job vs remote terminal fail. Stale non equivale a job morto.
2. Usare durable registry mapping local parent+plan SHA→remote id e idempotency key (stable across retries), submission intent prima POST, lookup/reconcile on uncertain response. Master create idempotent and status lookup by key; fencing token per attempt e monotonic state transitions.
3. Detector: heartbeat renew entro TTL con jitter e grace basata su misure; un timeout transitorio => retryable unknown, non terminal FAILED né nuovo submit; se lease definitivamente expired, master atomico reclaim con fencing, riuso certified CAS. Reconnect e polling fallback bounded.
4. Separare result ready da publishing docs/Drive come outbox idempotente (ticket 17), retry la sola fase fallita. Persistire final receipt, immutable output SHA e destination id; verificare ack/exists; non rifare scene/TTS/audio se plan revision invariata. 422 deterministico non retry; riportare typed violation.
5. Operator resume/reconcile con dry-run e audit trail, cancellazione propagata solo per matching rev, DLQ dopo tentativi limitati con resume manuale. Test deploy compatibile con worker vecchi.
## Accettazione
- Simulare timeout dopo remote create, ack perso, worker down/heartbeat, stale status out-of-order, lease reclaim con vecchio worker che finisce, publish 429/503 e duplicate delivery, cancel concorrente.
- Nessun doppio final artifact/pubblicazione, nessun job erroneamente fallito a singolo timeout, zero rerender di scene valide, recovery misurato e counters stale-by-cause. Real canary almeno 12 episodi.
- Rollback nuova reconciliation via flag, mapping/outbox mai cancellati; mantenere retry bounded e source revision fences.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/19-remote-stale-lease-recovery.md) (branch di documentazione, non produzione).
