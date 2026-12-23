# Database audit 2026-12-23 — PipelineGen / RenderingGen

**Data audit:** 2026-12-23 (UTC, host `YOutube`, repo `refactored` + `RenderingGen`).
**Perimetro:** tutti i datastore operativi raggiungibili da questa workstation: PostgreSQL `pipelinegen_media`, i quattro piani SQLite di `refactored/data/*`, backup, file zombie, cataloghi statici.
**Modalità:** ispezione live (read-only) di PostgreSQL e SQLite, systemd/cron, codice sorgente. Nessuna modifica applicata.
**Report completo:** [00-DATABASE-AUDIT-REPORT.md](00-DATABASE-AUDIT-REPORT.md)

Tutti i ticket sono **APERTI**: descrivono il problema, l'evidenza misurata, la causa radice nel codice e la correzione completa file-per-file con verifiche e rollback.

## P0 — bloccanti / rischio dati o sicurezza

- [x] [01 — Nessun backup automatico di PostgreSQL (né timer per i piani SQLite)](01-P0-nessun-backup-postgres.md)
- [x] [02 — Ledger migrazioni media in collisione con RenderingGen; 013 non convergente](02-P0-collisione-ledger-migrazioni-media.md)
- [x] [03 — Telemetria e request-log scritti nel DB media SQLite (dati sensibili + 1 GB sprecato)](03-P0-telemetria-nel-db-media-sqlite.md)
- [x] [04 — PostgreSQL esposto su 0.0.0.0:16432 con ruolo applicativo superuser](04-P0-esposizione-e-privilegi-postgres.md)

## P1 — crescita, integrità, affidabilità

- [x] [05 — Tabelle PostgreSQL senza retention (processing_metrics 1,18 GB)](05-P1-retention-postgres-mancante.md)
- [x] [06 — Foreign key mancanti sulle tabelle media](06-P1-foreign-key-mancanti.md)
- [x] [07 — Deriva schema media_assets: timestamp doppi e colonne embedding legacy](07-P1-deriva-schema-media-assets.md)
- [x] [08 — WAL SQLite a 523 MB e VACUUM/checkpoint insufficienti](08-P1-wal-sqlite-e-vacuum.md)
- [x] [09 — Osservabilità query e tuning PostgreSQL assenti](09-P1-tuning-e-osservabilita-postgres.md)
- [x] [10 — Nessuna replica, nessun failover test, image non pinnata](10-P1-ha-failover-e-versioni.md)
- [x] [11 — Qualità dati e validazione lato database](11-P1-qualita-dati-e-vincoli.md)
- [x] [12 — Deriva clip_folders SQLite↔PostgreSQL e nessun verifier di schema](12-P1-deriva-clip-folders.md)

## P2 — igiene e governabilità

- [x] [13 — Istanze zombie, file SQLite morti e backup manuali senza retention](13-P2-istanze-zombie-e-file-morti.md)
- [x] [14 — Indici inutilizzati e duplicati (82 MB)](14-P2-indici-inutilizzati.md)
- [x] [15 — Inventario database, ownership e ultimo controllo non documentati](15-P2-inventario-e-ownership.md)

## Esito 2026-12-23

Tutti i ticket 01–15 sono stati implementati e verificati live. Resta un solo follow-up prestabilito: 07/026 (drop fisico delle colonne TEXT dei timestamp, con mirror `_ts` già convergenti e sincronizzati via trigger). Tutti i criteri di accettazione verificabili sono verdi; dettagli in ogni ticket alla sezione "Esito implementazione".
