# Failover / restore drill log

| Data (UTC) | Tipo | Dump/backup usato | Esito | RTO misurato | RPO misurato | Note |
|---|---|---|---|---:|---:|---|
| 2026-12-23 | Restore drill PostgreSQL + SQLite | `pipelinegen_media-20261223T104729Z.dump`, backup SQLite `20261223T104709Z` | OK (dopo fix FK registry_events, ticket 06) | ~3 min | < 1 h | Primo drill post-audit; eseguito con `scripts/db-restore-check.sh` |
