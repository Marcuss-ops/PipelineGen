# [P1] Profilare e ridurre la coda di handoff finale e il polling /full

**Baseline:** c7c399c2d. **Stato:** aperto; verifica runtime necessaria.
**Issue:** [#134](https://github.com/Marcuss-ops/PipelineGen/issues/134)

## Evidenza
`docs/tickets/risoluzione-20261216/11-P1-code-finali-audio-compile-remote-final-job.md` e audit perf 05/07: final job 150–326 s su sei episodi, ~36 poll in 42 s, ~18 s handoff; /full 22.661 richieste, p95 1,366 s. Questi sono numeri pre-deploy, non prestazioni attuali. #114 copre recovery, #127 timeout, #128 ledger; qui solo efficienza e contratto di status.
## Soluzione
1. Tracciare ogni run con correlation ID: queue, transfer/upload, remote execution, wait di polling, download, verify; usare intervalli non sovrapposti, non sommare wait e execution se inclusivi. Misurare payload bytes e query count per poll.
2. Individuare status endpoint leggero esistente e usarlo da submit-and-poll e remote adapter; se mancante aggiungere proiezione minima job_id/stage/status/progress/updated_at/error_code/delivery state, senza payload/results/events e senza scansioni aggregate. /full solo per terminale o debug.
3. Backoff con jitter o long-poll solo se supportato, rispetto deadline/lease/cancel e riconciliazione idempotente. Il polling non deve dichiarare completion prima del file finale verificato. Handoff content-addressed e HEAD prima di trasferire, riusare artifact certificati; niente nuovo object store.
4. Test load e fake remote (slow, 404 transitorio, terminal success, cancel, retry). Misurare p95 status <100ms obiettivo, query/bytes drasticamente ridotti, nessuna duplicazione; comparare final-job wall su identico piano e documentare colli residui senza promettere tempo irreducibile di render.
## Chiusura
Test API compatibilità, replay log storico, report before/after con job ID e digest. Non modificare la semantica di consegna o allentare guardie; rollback client al polling precedente.
