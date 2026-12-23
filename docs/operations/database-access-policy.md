# Policy di accesso ai database — PipelineGen

**Stato:** 2026-12-23 (audit `database-audit-20261223/15`).

## Ruoli PostgreSQL

- **`pipelinegen`** (applicazione): `NOSUPERUSER NOCREATEDB NOCREATEROLE
  NOREPLICATION`; owner di `pipelinegen_media` (necessario per applicare le
  migrazioni media al boot); membro di `pg_read_all_settings` e
  `pg_read_all_stats` per diagnostica in sola lettura.
- **`pipelinegen_admin`** (amministrazione): SUPERUSER; usato solo da comandi
  di manutenzione (`docker exec pipelinegen-postgres psql -U pipelinegen_admin`).
  Password in `/etc/pipelinegen/postgres-admin.env` (root:root 0600).
- **`pipelinegen_root`**: bootstrap superuser residuo del volume migrato; non
  usato dai servizi; password in `/etc/pipelinegen/postgres-admin.env`.
- `PUBLIC` non ha privilegi su `pipelinegen_media`; `CONNECT/TEMPORARY` solo a
  `pipelinegen`.

## Superficie di rete

- Compose produzione: bind `127.0.0.1:16432`; nessuna esposizione esterna.
- Compose test: bind `127.0.0.1:16433`, volume e database separati
  (`pipelinegen_media_test`), password di test dedicata.
- `pg_hba.conf`: `local trust` dentro il container; TCP scram-sha-256 solo per
  `127.0.0.1/32`, `::1/128`, `172.16.0.0/12`.

## Segreti

- `PIPELINEGEN_MEDIA_POSTGRES_DSN`, `PIPELINEGEN_POSTGRES_PASSWORD` in
  `.env` (permessi 0600, non committato) e `/etc/pipelinegen/retention.env`
  (root, 0644 — contiene anche altre variabili operative).
- `PIPELINEGEN_POSTGRES_ADMIN_PASSWORD` in `.env`, `retention.env` e
  `/etc/pipelinegen/postgres-admin.env`.
- Nessuna password in file di repository, unit systemd o output dei comandi
  (`admin db backup-postgres` usa l'auth locale del container).

## Rotazione credenziali

1. Generare una nuova password (≥ 32 hex) e aggiornare `PIPELINEGEN_MEDIA_POSTGRES_DSN`
   in `.env` e `/etc/pipelinegen/retention.env` (stessa password in
   `PIPELINEGEN_POSTGRES_PASSWORD`).
2. `docker exec -i pipelinegen-postgres psql -U pipelinegen_admin -d pipelinegen_media`
   con `ALTER ROLE pipelinegen PASSWORD '<nuova>';`.
3. `sudo systemctl restart pipelinegen.service renderinggen-queue.service renderinggen-worker.service`.
4. Verificare `/ready`, `admin db doctor` e un job canarino. Annotare la data.

## Revoca

- Accesso applicativo: `ALTER ROLE pipelinegen NOLOGIN;` e riavvio servizi.
- Accesso admin: ruotare/azzerare la password in `postgres-admin.env`,
  riavviare eventuali sessioni.
- File SQLite: solo utente `pierone` (permessi 0640/0600); il servizio gira
  come `pierone`.
