# Database failover & restore runbook — PipelineGen

**Stato:** 2026-12-23 (audit `database-audit-20261223/10`).
**Topologia:** singolo host, primario `pipelinegen-postgres` (porta 16432,
volume `pipelinegen-postgres-data`). Replica streaming: **non configurata** su
questo host singolo; la protezione contro guasti hardware/ransomware è affidata
al backup verificato giornaliero + WAL archiving su `/var/backups/pipelinegen/postgres/archive`
(montato dall'host). RPO: ≤ 24 h senza archivio, ≤ 5 min con WAL archiving
(`archive_timeout=300`). RTO misurato: ~3 minuti (`scripts/db-restore-check.sh`).

## Precondizioni

- Backup del giorno verificato: `ls -lh /var/backups/pipelinegen/postgres/`.
- `pipelinegen-postgres` healthy (`docker ps`), `pg_stat_activity` senza lock.
- Accesso a `pipelinegen_admin` (`/etc/pipelinegen/postgres-admin.env`, root-only).

## Failover su guasto del container/volume

1. Fermare i writer:
   `sudo systemctl stop pipelinegen.service renderinggen-queue.service renderinggen-worker.service`.
2. Ripristinare il volume:
   ```bash
   docker compose -f docker-compose.postgres.yml stop postgres
   # spostare il volume corrotto (non cancellarlo finché il nuovo non è verificato)
   docker volume create pipelinegen-postgres-restore
   # montare il dump più recente in un nuovo container usando il volume restore,
   # oppure (se il volume è corrotto) partire da un volume vuoto:
   docker compose -f docker-compose.postgres.yml up -d --wait
   docker exec -i pipelinegen-postgres pg_restore -U pipelinegen_admin -d pipelinegen_media \
     --no-owner --exit-on-error < /var/backups/pipelinegen/postgres/pipelinegen_media-<TS>.dump
   ```
   Con WAL archiviato, ripristinare il base backup più recente e i WAL fino al
   punto desiderato (PITR) prima di riaprire i servizi.
3. Verificare: `SELECT count(*) FROM media_assets;`, `admin db doctor --skip-sqlite`,
   `admin db quality`, `curl -fsS http://127.0.0.1:8000/ready`.
4. Riavviare i writer: `sudo systemctl start renderinggen-queue.service renderinggen-worker.service pipelinegen.service`.
5. Annotare data, causa, RTO/RPO misurati in `docs/operations/database-failover-log.md`.

## Failover test trimestrale (restore drill)

```bash
refactored/scripts/db-restore-check.sh
```

Lo script ripristina il dump più recente in `restore_check`, verifica conteggi e
orfani, verifica i backup SQLite con `admin db restore --verify`, poi elimina il
database temporaneo. L'esito va registrato in `database-failover-log.md`.

## Replica streaming (opzionale)

Su un secondo host: `pg_basebackup -h <prod> -U pipelinegen -D <data> -Fp -Xs -P -R`,
configurare `hot_standby=on`, monitorare `pg_stat_replication.replay_lag_bytes`,
eseguire una promozione di prova (`SELECT pg_promote();`) e documentarla qui.
Su singolo host la replica non aggiunge protezione hardware: per questo motivo
non è attiva; la scelta va riesaminata quando esisterà un secondo host/volume.
