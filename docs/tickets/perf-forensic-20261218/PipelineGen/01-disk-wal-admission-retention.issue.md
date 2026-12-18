# PipelineGen #136 — [P0] Disco al limite: admission control, WAL e retention verificabile

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/136

Stato GitHub: open; aggiornamento: 2026-12-18T06:41:58Z

# 01 — [P0] Disco al limite: admission control, WAL e retention verificabile

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza e diagnosi
Il report 13–17/12 dichiara 98% di utilizzo, 6,7 GB liberi, WAL jobs 2,38 GB e API 485 MB. Sono dati riportati, non una lettura live. Un output da 1 GB non è l'intero fabbisogno: backup, frammenti, download, tmpfs con spill e outbox amplificano il picco. Esiste già il fix retention del 16/12 (docs/tickets/risoluzione-20261216/09-P2-retention-db-e-dimensioni.md) e il runbook docs/operations/db-offline-vacuum-and-growth.md; non riproporre la vecchia correzione come nuova.
## Piano operativo (prima di altri interventi)
1. Rilevare filesystem e inode con df -hT, df -i, du -x --max-depth=2 sulle sole root dati; identificare mount di DB, staging, cache, outbox, workspace e backup; mappare i file a lease/job attivo. Misurare WAL/DB, file cancellati ancora aperti e journald. Non cancellare nessun WAL/SHM o asset referenziato.
2. Sospendere nuove ammissioni longform/ingest, lasciare terminare o checkpointare gli attivi mediante drain; salvare inventario job, hash e stato outbox. Recuperare spazio solo da cache ricostruibile non leased e log secondo policy; spostare backup consistenti su volume separato, non duplicarli sul disco quasi pieno.
3. Identificare writer e lettori lunghi. Dopo backup SQLite .backup e quick_check sul backup, usare PRAGMA wal_checkpoint(PASSIVE) e registrare la tripla busy/log/checkpointed. In finestra offline, dopo drain/stop concordati, TRUNCATE; se busy, diagnosticare transazioni/connessioni prima di riprovare. VACUUM o VACUUM INTO solo con spazio temporaneo calcolato (fino a ~2 volte DB) e rollback verificato, mai d'urgenza a disco pieno. Seguire runbook citato; confrontare conteggi job/outbox e integrity_check dopo.
4. In internal/platform/sqlite/retention.go e internal/capabilities/assets/maintenance/run_cleanup.go misurare risultati effettivi: non loggare checkpoint completato se busy; usare retention a batch, limite transazioni, pianificazione off-peak, cancellazione a età/stato e pin. Evitare doppio VACUUM (già corretto); verificare timeout reale e config deployata. journal_size_limit non limita un WAL bloccato da reader.
5. Introdurre un admission gate comune (spazio e inode per mount, stima bytes per job + riserva atomica condivisa, hysteresis e TTL/lease). Soglie iniziali proposte: warning 80%, stop nuove ammissioni 90% oppure spazio libero inferiore al budget prevedibile; riserva separata per DB. Ripristino automatico solo dopo margine stabile. Alert trend WAL, checkpoint busy, bytes per cache, outbox backlog, time-to-full.
## Test e chiusura
- Simulare ENOSPC, reader SQLite lungo, concorrenza 3 render e crash a metà GC su volume di test; nessuna eliminazione di file attivi, nessun job falsamente riuscito, backpressure typed e recovery.
- Eseguire dry-run retention e confronto prima/dopo; preservare job non terminali, risultati e delivery pendenti; quick_check/integrity_check ok; verificare restore in ambiente isolato.
- Monitorare 72 ore e almeno una wave: niente nuovi errori ENOSPC, spazio sempre sopra riserva, WAL non crescente indefinitamente, report per mount. Non chiudere per il solo checkpoint una tantum.
## Rollback
Disabilitare solo nuovo gate in emergenza autorizzata; mai ripristinare DB mentre writer attivi. Restore solo backup consistente dopo stop e verifica delle operazioni successive. Dipendenza: precede tutti i benchmark.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/01-disk-wal-admission-retention.md) (branch di documentazione, non produzione).
