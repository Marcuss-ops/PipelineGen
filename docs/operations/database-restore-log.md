# Restore drill log

Vedere `docs/operations/database-failover-log.md` per il registro unico dei
restore drill (timer `pipelinegen-db-backup-restore-check.timer`, giorno 1 del
mese alle 03:00 UTC).

| Data (UTC) | Trigger | Esito | Note |
|---|---|---|---|
| 2026-12-23 | manuale (post-audit) | OK dopo fix 024 | `scripts/db-restore-check.sh` |
