# Database backup & restore — PipelineGen

**Stato:** attivo dal 2026-12-23 (ticket `database-audit-20261223/01`).
**RPO:** ≤ 24 h (locale); ≤ 24 h off-host quando `VELOX_BACKUP_OFFHOST_DIR` è configurato.
**RTO:** ≤ 4 h (misurato: dump 2,4 GB + restore in pochi minuti; include verifica e riavvio).

## Cosa viene salvato

| Piano | File | Metodo | Retention |
|---|---|---|---|
| PostgreSQL `pipelinegen_media` | `/var/backups/pipelinegen/postgres/pipelinegen_media-<UTC>.dump` | `pg_dump -Fc -Z 6` + verifica `pg_restore --list` | 14 giorni (`-keep`) |
| SQLite media | `/var/backups/pipelinegen/sqlite/<UTC>/media.db.sqlite` | `VACUUM INTO` | 14 giorni |
| SQLite jobs | `.../jobs.db.sqlite` | `VACUUM INTO` | 14 giorni |
| SQLite observability | `.../observability.db.sqlite` | `VACUUM INTO` | 14 giorni |
| SQLite cache | — | escluso: stato derivato, si rigenera come miss | — |
| Manifest | `.../manifest.json` | SHA-256 + schema version per piano | 14 giorni |

Il comando canonico è `admin db backup --plane all --data-dir ./data --out <dir>` (usa
`DatabaseSet.BackupSet`), più `admin db backup-postgres --dir <dir>`. Lo script
`scripts/db-backup-all.sh` orchestra i due passi ed è eseguito dal timer
`pipelinegen-db-backup.timer` (02:15 UTC, `Persistent=true`).

## Ripristino PostgreSQL (verificato mensilmente)

```bash
# 1. database temporaneo di verifica
docker exec pipelinegen-postgres psql -U pipelinegen -d postgres \
  -c "DROP DATABASE IF EXISTS restore_check WITH (FORCE); CREATE DATABASE restore_check;"

# 2. restore del dump più recente
docker exec -i pipelinegen-postgres pg_restore -U pipelinegen -d restore_check \
  --no-owner --exit-on-error \
  < /var/backups/pipelinegen/postgres/pipelinegen_media-<TS>.dump

# 3. verifica
docker exec pipelinegen-postgres psql -U pipelinegen -d restore_check -c \
  "SELECT count(*) FROM media_assets;"
# gli orfani devono essere 0 (vincoli FK 024)

# 4. pulizia
docker exec pipelinegen-postgres psql -U pipelinegen -d postgres \
  -c "DROP DATABASE restore_check WITH (FORCE);"
```

Lo script `scripts/db-restore-check.sh` (timer `pipelinegen-db-backup-restore-check.timer`,
giorno 1 del mese alle 03:00 UTC) esegue i passi 1–4 più `admin db restore --verify` sui
piani SQLite. L'esito va registrato in `docs/operations/database-restore-log.md`.

## Ripristino in caso di incidente

1. Fermare i writer: `sudo systemctl stop pipelinegen.service renderinggen-queue.service`.
2. Ripristinare il dump PostgreSQL nel database/container di produzione (o in un nuovo
   container/volume, vedi `database-failover-runbook.md`).
3. Ripristinare i piani SQLite con `bin/admin db restore --verify --src <backup> --dst <path>`
   dopo aver messo da parte i file correnti (mai sovrascrivere senza `--verify`).
4. Avviare i servizi, verificare `/ready` e i conteggi chiave.
5. Registrare l'incidente e l'esito del restore in `database-restore-log.md`.

## Off-host

Impostare `VELOX_BACKUP_OFFHOST_DIR` in `/etc/pipelinegen/retention.env` verso un mount
distinto dall'host (object store montato o NFS/SFTP). Lo script copia lì dump e backup
SQLite dopo la verifica locale e non cancella mai la copia locale. Senza off-host il RPO
resta valido per guasti logici, ma non per la perdita dell'host.
