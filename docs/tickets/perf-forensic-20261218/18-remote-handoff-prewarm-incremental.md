# 18 — [P1] Handoff remoto: prewarm selettivo e push incrementale verificato

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report handoff 47,6s, 118 asset offerti, 22 asset/212 MB prewarm non usati in un episodio; #134 e docs/tickets/risoluzione-20261216/11-P1-code-finali-audio-compile-remote-final-job.md già trattano queue/polling. Dati di un caso non generalizzabili.
## Implementazione
1. Rilevare offered/fetched/used/unused per plan rev e asset SHA, transfer bytes, cache hit, handoff, Master queue, execution, wait, status poll e artifact download; evitare doppio conteggio wait/execution. Correlare job id e receipt, confrontare almeno N>=12 episodi.
2. Dopo compilazione e freeze del piano (ticket 07/10/11) calcolare exact manifest di asset/fragment richiesti; prewarm solo riferimenti necessari con priorità, dedup per SHA e ask missing manifest al Master. Nessun prewarm per stock/candidate scartati, nessun invio di asset non autorizzati.
3. Dopo ogni scene certificate, enqueue upload/prewarm CAS incrementale con revision e content hash, bounded parallelism e backpressure; non pubblicare fragment non verificato o pointer signed scaduto. Se piano cambia, nuovo manifest rev, oggetti unreferenced rimangono GC eligible dopo lease/TTL; non far partire Master fino a completeness verified.
4. Per job remote già creato usare status notifications/event o long-poll con backoff e last-seen monotonic revision, reconnect e polling fallback; endpoint slim per stato, /full solo terminale/dettaglio esplicito. No busy loop. Route local dove ticket 17 eleggibile.
5. Separare queue SLA per worker capacity e data locality; aumentare worker solo dopo misura saturazione; retry transfer idempotente/cached, no re-render. Pin fino a final receipt.
## Accettazione
- Fixture piano cambia, duplicate SHA, missing/corrupt, expired URL, Master offline, retry dopo partial upload, cancel; exact asset set e no stale publish.
- P50/P95 handoff, bytes unused/prewarm, queue, request count, wall; target unused ~0 sul piano frozen e calo wait/poll, bytes/IO peak bounded. Non garantire handoff 0s quando l'ultimo asset è prodotto.
- Rollback prewarm legacy con limit e flag; prewarm non requisito di correttezza, assembly valida sempre.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/134
