# 10 · P1 · Nessuna replica, nessun failover test, image non pinnata

**Stato:** CHIUSO · 2026-12-23
**Area:** `docker-compose*.yml`, `docs/operations/`, systemd
**Evidenza:**
- `SELECT count(*) FROM pg_stat_replication` = **0**; `pg_replication_slots` = **0**.
- Unico container `pipelinegen-postgres-test` (`restart: unless-stopped`), volume `postgres-test-data`.
- `wal_level = replica`, ma nessuna `archive_mode`/`archive_command` e nessuno standby.
- `docker-compose.test-postgres.yml:22`: `image: pgvector/pgvector:pg18` — tag mobile, non pinnata per digest.
- Versioni: PostgreSQL **18.6** (supportato), pgvector **0.8.6** (supportato), Ubuntu **22.04.5** (supporto standard fino a 2027-04), Go toolchain 1.26.12, pgx v5.10.0, sqlite3 v1.14.17.
- Nessun documento di failover test / RTO / RPO (vedi `docs/operations/`).

**Impatto:** un guasto del container/volume o un errore logico non ha una copia calda; il ripristino dipende dal backup del ticket 01 (che oggi non esiste); il tag mobile può cambiare major/minor a un `docker pull` rendendo non riproducibile il deploy.

---

## Soluzione completa, file per file

### 1. Pinnare l'immagine e tracciare le versioni

```bash
docker image inspect pgvector/pgvector:pg18 --format '{{index .RepoDigests 0}}'
# copiare il digest in docker-compose.postgres.yml:
#   image: pgvector/pgvector:pg18@sha256:<digest>
```

Aggiungere in `docs/operations/database-inventory.md` (ticket 15) la tabella versioni con data di verifica e finestra di supporto:
- PostgreSQL 18.x → supporto fino a ~2030; pianificare minor upgrade trimestrale.
- pgvector 0.8.x → seguire le release; l'estensione va aggiornata con `ALTER EXTENSION vector UPDATE`.
- Ubuntu 22.04 → EOL aprile 2027: pianificare upgrade a 24.04 entro il 2026.
- Aggiungere un check settimanale (script `scripts/check-db-versions.sh`) che confronta le versioni live con quelle attese e logga/failisce.

### 2. WAL archiving (protezione punto-nel-tempo) — prerequisito per il disaster recovery

Sul compose di produzione:

```yaml
    command:
      - postgres
      - -c
      - wal_level=replica
      - -c
      - archive_mode=on
      - -c
      - archive_timeout=300
      - -c
      - archive_command=test ! -f /var/lib/postgresql/archive/%f && cp %p /var/lib/postgresql/archive/%f
    volumes:
      - pipelinegen-postgres-data:/var/lib/postgresql
      - /var/backups/pipelinegen/postgres/archive:/var/lib/postgresql/archive
```

In alternativa, se si sceglie solo il backup logico giornaliero (ticket 01), documentare esplicitamente che **RPO = 24 h** e **non esiste PITR**.

### 3. Replica streaming (opzionale ma raccomandata per ridurre RTO)

Aggiungere al compose di produzione un servizio `postgres-replica` con lo stesso volume/immagine:

```yaml
  postgres-replica:
    image: pgvector/pgvector:pg18@sha256:<digest>
    container_name: pipelinegen-postgres-replica
    restart: unless-stopped
    environment:
      POSTGRES_USER: pipelinegen
      POSTGRES_PASSWORD: "${PIPELINEGEN_POSTGRES_PASSWORD:?set in .env}"
      PGUSER: pipelinegen
    depends_on:
      postgres:
        condition: service_healthy
    ports:
      - "127.0.0.1:16434:5432"
    volumes:
      - pipelinegen-postgres-replica-data:/var/lib/postgresql
    command:
      - bash
      - -c
      - |
        if [ ! -f /var/lib/postgresql/data/PG_VERSION ]; then
          pg_basebackup -h postgres -U pipelinegen -D /var/lib/postgresql/data -Fp -Xs -P -R
        fi
        exec postgres -c hot_standby=on
```

Nota: su host singolo la replica protegge da errori logici/corruzione del primario solo se il guasto non è hardware/host; per il disaster recovery serve comunque una copia off-host (ticket 01). Verificare che `pg_hba.conf` consenta la replication dal bridge Docker (`host replication pipelinegen 172.16.0.0/12 scram-sha-256`).

Monitorare il lag:

```sql
SELECT client_addr, state, sent_lsn, replay_lsn,
       pg_wal_lsn_diff(sent_lsn, replay_lsn) AS replay_lag_bytes
FROM pg_stat_replication;
```

### 4. Failover test documentato e schedulato

Creare `docs/operations/database-failover-runbook.md` con:
- precondizioni (backup verificato, replica in sync);
- procedura di promozione (`pg_ctl promote` / `SELECT pg_promote();`), cambio DSN, riavvio di `pipelinegen.service` e `renderinggen-queue`;
- verifica post-failover (count `media_assets`, `media_schema_migrations`, `/ready`, un job canarino);
- rollback.

Eseguire il test **almeno una volta** e poi ogni 3 mesi (`pipelinegen-db-failover-drill.timer`), registrando data, durata (RTO misurato), perdita dati (RPO misurato) e firma in `docs/operations/database-failover-log.md`. Senza un test eseguito, la HA "esiste solo sulla carta".

### 5. Allineare il documento di inventario

In `docs/operations/database-inventory.md` (ticket 15) scrivere: topologia (primario + eventuale replica), RPO, RTO, ultimo failover test, versioni e data ultimo upgrade.

---

## Verifica

```bash
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media -Atc \
 "SHOW wal_level; SHOW archive_mode; SELECT count(*) FROM pg_stat_replication;"
docker image inspect pgvector/pgvector:pg18 --format '{{index .RepoDigests 0}}'
ls -la /var/backups/pipelinegen/postgres/archive | tail
grep -n "pgvector/pgvector" docker-compose.postgres.yml
```

Criterio: immagine pinnata, `archive_mode=on` o RPO documentato, replica in sync o motivazione scritta, failover test eseguito con esito registrato.

## Rollback

Disattivare `archive_mode`/replica rimuovendo i servizi/parametri dal compose e riavviando il primario; nessuna modifica ai dati.

## Esito implementazione (2026-12-23)

immagine pinnata per digest; `archive_mode=on` + `archive_timeout=1800` + `archive_command` verificati (pg_stat_archiver failed_count=0); runbook/failover log/restore log; `scripts/check-db-versions.sh`; restore drill eseguito. Replica streaming non attiva su host singolo (motivata nel runbook).
