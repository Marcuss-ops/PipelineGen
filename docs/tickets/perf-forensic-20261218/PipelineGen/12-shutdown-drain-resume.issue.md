# PipelineGen #138 — [P1] Shutdown dei worker: drain, lease fencing e ripresa per artifact

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/138

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:46Z

# 12 — [P1] Shutdown dei worker: drain, lease fencing e ripresa per artifact

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report 18 worker shutdown interrupted (~14.653 s cumulativi). Non è prova di crash specifici o perdita tutta evitabile. Correlare job lease/status, restart/deploy, signal, OOM, supervisor, object-store receipt e progress.
## Implementazione
1. Inventariare lifecycle worker, claim/heartbeat, retry/cancel, systemd timeout e renderinggen daemon shutdown; distinguere SIGTERM controllato, crash e rete. Persistire per job piano/revision, artifact manifest/hash, fase completata e checkpoint atomico.
2. Implementare drain: readiness false per nuove claim, mantenere heartbeat lease su attivi, lasciare terminare step idempotenti entro grace configurabile; non segnare succeeded prima commit artifact. Per step non concluso cancellare contesto, kill process group controllato, attendere child e cleanup workspace solo non leased. Emit reason structured.
3. Retry con fencing monotono/attempt token in ogni publish/commit, CAS per manifest e source hash+recipe. Nuovo owner scarta commit del vecchio, recupera artifact già certificati e ricalcola solo mancanti. Distinguere cancel utente (terminal) da interruption (retryable bounded), non azzerare stato editoriale.
4. Reconcile all'avvio job con lease scadute e outbox pendenti; retry exponential+jitter, max attempt, dead-letter e operator action. Per deploy usare drain verificato e timeout > step safe boundary, rolling restart 1 worker per volta; non estendere senza limiti.
## Accettazione
- SIGTERM durante TTS, render scena 45, audio, object upload e final plan; crash -9 e lease lost simulati su test host; riavvio riprende artifact validi, zero doppio publish e nessuna perdita/stale overwrite.
- Batch con deploy rolling: 0 fallimenti evitabili da shutdown controllato; tempo rework, retry count, drain duration, resumed artifacts esposti. Rollback release precedente con migrazione backward-compatible; conservare attempt fencing e ledger.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/12-shutdown-drain-resume.md) (branch di documentazione, non produzione).
