# 04 · P0 · PostgreSQL esposto su 0.0.0.0:16432 con ruolo applicativo superuser

**Stato:** CHIUSO · 2026-12-23
**Area:** `docker-compose.test-postgres.yml`, `docker/postgres/init-media.sql`, `.env`, documentazione operativa
**Evidenza:**
- `docker ps`: `pipelinegen-postgres-test  pgvector/pgvector:pg18  0.0.0.0:16432->5432/tcp, [::]:16432->5432/tcp`.
- `docker-compose.test-postgres.yml:31` → `- "16432:5432"` (bind su tutte le interfacce).
- `SELECT rolsuper, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolname='pipelinegen'` → `t|t|t`: il ruolo usato dall'applicazione **e** dai test è superuser.
- La password nei file/documenti è quella di default di sviluppo (`pipelinegen`), la stessa del DSN di test.
- Container e volume si chiamano `pipelinegen-postgres-test` / `postgres-test-data`, ma ospitano il DB di produzione `pipelinegen_media`; lo stesso container ospita anche `pipelinegen_media_test`.
- Commento in `docker-compose.test-postgres.yml`: `` `down --volumes` remains an explicit destructive reset `` — un comando di test può distruggere il volume di produzione.

**Impatto:** chiunque raggiunga la porta 16432 (rete locale/host esposto) può tentare il login; il ruolo applicativo può creare ruoli/DB, disattivare trigger, leggere/scrivere tutto; un `docker compose -f docker-compose.test-postgres.yml down --volumes` distrugge il catalogo di produzione. Il guard `pgtest.RequireDestructive` protegge solo i test Go che usano `TEST_POSTGRES_DSN`, non `down --volumes` né gli script admin.

---

## Causa radice

Il compose nato per i test è stato promosso a infrastruttura di produzione senza hardening: bind pubblico, credenziali condivise, ruolo owner/superuser, naming e ciclo di vita "test".

---

## Soluzione completa, file per file

### 1. Mitigazione immediata (5 minuti, senza downtime)

```bash
# 1. Ruolo applicativo senza privilegi amministrativi (resta owner degli oggetti
#    per poter applicare le migrazioni media al boot, ticket 02).
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -c \
  "ALTER ROLE pipelinegen NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;"

# 2. Rotazione password (non salvare la nuova password in chiaro nel repo).
#    Imposta un valore nuovo e aggiornalo in .env (PIPELINEGEN_MEDIA_POSTGRES_DSN)
#    e nel container (POSTGRES_PASSWORD), poi ricrea il container.
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -c \
  "ALTER ROLE pipelinegen PASSWORD '<nuova-password-forte>';"
# aggiornare .env (non stampare il valore) e riavviare:
#   docker compose -f docker-compose.postgres.yml up -d --force-recreate
```

### 2. Bind solo loopback

`docker-compose.test-postgres.yml:31`:

```yaml
    ports:
      - "127.0.0.1:16432:5432"
```

In questo modo host e container locali continuano a funzionare (il server nativo usa `127.0.0.1:16432`), ma la porta non è raggiungibile dall'esterno. Verifica: `ss -ltnp | grep 16432` deve mostrare `127.0.0.1:16432`, non `0.0.0.0:16432`.

### 3. Separare produzione e test in due compose

Il compose di test non deve più possedere il volume di produzione. Creare `docker-compose.postgres.yml`:

```yaml
# docker-compose.postgres.yml — PostgreSQL 18 + pgvector di PRODUZIONE.
services:
  postgres:
    image: pgvector/pgvector:pg18@sha256:<digest-pinnato>
    container_name: pipelinegen-postgres
    restart: unless-stopped
    environment:
      POSTGRES_USER: pipelinegen
      POSTGRES_PASSWORD: "${PIPELINEGEN_POSTGRES_PASSWORD:?set PIPELINEGEN_POSTGRES_PASSWORD in .env}"
      POSTGRES_DB: pipelinegen_media
    ports:
      - "127.0.0.1:16432:5432"
    volumes:
      - pipelinegen-postgres-data:/var/lib/postgresql
      - ./docker/postgres/pg_hba.conf:/etc/postgresql/pg_hba.conf:ro
    command:
      - postgres
      - -c
      - hba_file=/etc/postgresql/pg_hba.conf
      - -c
      - shared_preload_libraries=pg_stat_statements
      - -c
      - pg_stat_statements.track=all
      - -c
      - log_min_duration_statement=250
      - -c
      - statement_timeout=60000
      - -c
      - idle_in_transaction_session_timeout=60000
      - -c
      - shared_buffers=512MB
      - -c
      - work_mem=16MB
      - -c
      - random_page_cost=1.1
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U pipelinegen -d pipelinegen_media"]
      interval: 2s
      timeout: 3s
      retries: 30

volumes:
  pipelinegen-postgres-data:
```

`docker/postgres/pg_hba.conf`:

```
local   all   all                          trust
host    all   all  127.0.0.1/32            scram-sha-256
host    all   all  ::1/128                 scram-sha-256
host    all   all  172.16.0.0/12           scram-sha-256
```

(Nessuna riga `host all all all`; il traffico arriva dal bridge Docker `172.18.0.0/16` o loopback.)

`docker-compose.test-postgres.yml` resta per i test ma:
- porta `127.0.0.1:16433:5432`,
- volume `postgres-test-data` (separato),
- `POSTGRES_DB: pipelinegen_media_test` (solo test),
- container `pipelinegen-postgres-test`.

Migrazione del volume di produzione (finestra di manutenzione, con backup del ticket 01 già eseguito):

```bash
# 1. dump logico dal container attuale
docker exec pipelinegen-postgres-test pg_dump -U pipelinegen -d pipelinegen_media -Fc -f /tmp/prod.dump
docker cp pipelinegen-postgres-test:/tmp/prod.dump /var/backups/pipelinegen/postgres/pre-split.dump
# 2. avvia il nuovo compose produzione (nuovo volume vuoto)
docker compose -f docker-compose.postgres.yml up -d --wait
# 3. ripristina il dump nel nuovo container
docker cp /var/backups/pipelinegen/postgres/pre-split.dump pipelinegen-postgres:/tmp/prod.dump
docker exec pipelinegen-postgres docker-entrypoint-initdb.d 2>/dev/null || true
docker exec pipelinegen-postgres pg_restore -U pipelinegen -d pipelinegen_media --clean --if-exists /tmp/prod.dump
# 4. verifica conteggi e chiavi, poi rimuovi il vecchio container/volume
```

### 4. Hardening dei privilegi (least privilege)

Per un setup a due ruoli (consigliato):

- `pipelinegen_migrator` (owner del DB, usato solo da `admin`/migrazioni, NOSUPERUSER);
- `pipelinegen_app` (NOSUPERUSER, `GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public` + `USAGE` su sequence, `GRANT CREATE` NON concesso).

Poiché al boot il server esegue `RunMediaMigrations` (ticket 02), in alternativa mantenere un solo ruolo owner ma **senza** `SUPERUSER`/`CREATEDB`/`CREATEROLE` e con `pg_hba` scram. Aggiungere in `docker/postgres/init-media.sql` per i nuovi volumi:

```sql
-- init-media.sql — solo al primo bootstrap del volume
ALTER ROLE pipelinegen NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
REVOKE ALL ON DATABASE pipelinegen_media FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE pipelinegen_media TO pipelinegen;
-- pg_stat_statements
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
```

### 5. Guardrail contro reset accidentale

- In `docker-compose.test-postgres.yml` il volume `postgres-test-data` non deve più essere quello di produzione; aggiungere in testa al file un commento bloccante e un nome volume esplicito `pipelinegen-postgres-test-data`.
- Aggiungere a `scripts/with-velox-media-env` un controllo che il DSN di produzione non contenga `pipelinegen_media_test` e che il DSN di test non contenga `pipelinegen_media` (già parzialmente in `pgtest.RequireDestructive`).
- Documentare in `docs/operations/database-inventory.md` (ticket 15) che il DB di produzione è `pipelinegen_media` nel container `pipelinegen-postgres`.

---

## Verifica

```bash
ss -ltnp | grep 16432                      # atteso 127.0.0.1:16432
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media -Atc \
  "SELECT rolsuper, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolname='pipelinegen';"   # f|f|f
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media -c \
  "SELECT count(*) FROM pg_stat_activity;"   # app connessa col nuovo DSN
# tentativo di connessione dall'esterno del host deve fallire (timeout/refused)
```

Criterio: porta non raggiungibile dall'esterno, ruolo non superuser, credenziali ruotate, container/volume di produzione separati da quelli di test.

## Rollback

In caso di problemi di ripristino: mantenere il vecchio container/volume spento (non rimuoverlo) fino alla verifica del nuovo, poi riavviare `docker-compose.test-postgres.yml` con la porta riportata a `127.0.0.1:16432`. Non ripristinare `SUPERUSER` senza necessità.

## Esito implementazione (2026-12-23)

container `pipelinegen-postgres` + volume `pipelinegen-postgres-data` separati dal compose test (16433/pipelinegen-postgres-test-data); bind 127.0.0.1; ruolo `pipelinegen` NOSUPERUSER (owner DB), admin separato, password ruotata; `pg_hba.conf` scram.
