# 02 · P0 · Ledger migrazioni media in collisione con RenderingGen; 013 non convergente

**Stato:** CHIUSO · 2026-12-23
**Area:** `migrations/postgres/`, `internal/platform/postgres/mediaops/migrate.go`, `internal/app/modules/media/database.go`
**Evidenza:**
- `pipelinegen_media.schema_migrations` è di RenderingGen: colonne `(version TEXT PK, applied_at TIMESTAMPTZ)`, 35 righe `001_render_jobs.sql … 035_render_job_claim_order_index.sql`.
- Il runner media `internal/platform/postgres/mediaops/migrate.go:91` esegue `SELECT checksum_sha256 FROM schema_migrations WHERE version = $1` → su questo DB fallisce (`column "checksum_sha256" does not exist`).
- `migrations/postgres/014_media_schema_migrations.sql` usa `CREATE TABLE IF NOT EXISTS schema_migrations (version BIGINT, …, checksum_sha256, …)` → no-op perché la tabella esiste già con altro schema.
- `RunMediaMigrations` non è chiamato al boot: `internal/app/modules/media/database.go:42` esegue solo `ensureMediaClipFoldersSchema` (DDL `clip_folders`). Le migrazioni media sono state applicate a mano/in passato.
- Prova del drift: `media_assets.thumb_url` esiste ancora con 56.052 righe e tutti i valori vuoti, mentre `013_media_thumb_url_contract.sql` la droppa; `thumbnail_url` è valorizzata su 55.648 righe. La 013 non è mai stata eseguita.
- `pgtest.ApplyMigrations` funziona solo su `pipelinegen_media_test` (schema_migrations assente → creato con schema 014).

**Impatto:** nessuna tracciabilità di quali migrazioni media sono applicate; `RunMediaMigrations` inutilizzabile in produzione; un ambiente ricreato dalle migrazioni embedded non converge con il DB vivo; rischio di applicare DDL in ordine sbagliato o di perdere una migrazione in un deploy.

---

## Causa radice

Due domini (PipelineGen media e RenderingGen queue) condividono lo stesso database **e lo stesso nome di tabella ledger** con schemi incompatibili. Il ledger media non è mai stato inizializzato e il runner non è invocato dal boot.

---

## Soluzione completa, file per file

### 1. Ledger media separato: `media_schema_migrations`

Modificare `migrations/postgres/014_media_schema_migrations.sql` (le DDL embedded sono compilate: aggiornare il file e la costante `MediaSchemaMigrationsDDL` tramite `go:embed`, nessun altro copia-incolla):

```sql
-- 014_media_schema_migrations.sql — ledger DEDICATO al piano media.
-- Non usare schema_migrations: quel nome è posseduto dal runner
-- RenderingGen (version TEXT, applied_at). Due ledger con lo stesso nome
-- in un database condiviso si annullavano a vicenda (audit 2026-12-23).
CREATE TABLE IF NOT EXISTS media_schema_migrations (
    version BIGINT PRIMARY KEY,
    migration_id TEXT NOT NULL DEFAULT '',
    filename TEXT NOT NULL,
    checksum_sha256 TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms BIGINT NOT NULL DEFAULT 0,
    app_git_sha TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_media_schema_migrations_applied_at
    ON media_schema_migrations (applied_at);
```

Verificare `migrations/postgres/embed_ddl.go` (il commento e `MediaSchemaMigrationsMigration` continuano a puntare a 014; nessun cambio di versione, ma il contenuto cambia — su DB dove il ledger nuovo non esiste non c'è checksum registrato, quindi nessun mismatch).

### 2. Runner media sul nuovo ledger

In `internal/platform/postgres/mediaops/migrate.go` sostituire ogni occorrenza di `schema_migrations` con `media_schema_migrations`:

```go
// riga ~68
if _, err := db.ExecContext(ctx, pgmigration.MediaSchemaMigrationsDDL); err != nil { ... }

// riga ~91
err := db.QueryRowContext(ctx,
    `SELECT checksum_sha256 FROM media_schema_migrations WHERE version = $1`,
    migration.Version,
).Scan(&recorded)

// riga ~121
INSERT INTO media_schema_migrations
    (version, migration_id, filename, checksum_sha256, duration_ms, app_git_sha)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (version) DO NOTHING
```

Aggiornare i test che contano/leggono il ledger:
- `internal/platform/postgres/media/migrate_test.go:69` → `SELECT count(*) FROM media_schema_migrations`
- `internal/platform/postgres/media/migrate_test.go:76` → `SELECT filename, checksum_sha256 FROM media_schema_migrations WHERE version = 1`
- `internal/platform/postgres/media/migrate_test.go:94` → `UPDATE media_schema_migrations SET checksum_sha256 = 'deadbeef' WHERE version = 1`
- eventuali altre query in `internal/platform/postgres/media/pgtest` o `cmd/admin` (grep `schema_migrations` in `internal/platform/postgres/`).

Aggiungere un test di regressione che crea **entrambe** le tabelle e verifica che i due runner non si tocchino:

```go
// internal/platform/postgres/media/migrate_ledger_collision_test.go
func TestMediaLedgerDoesNotCollideWithRenderLedger(t *testing.T) {
    // DB già con schema_migrations(version TEXT, applied_at) come RenderingGen
    // RunMediaMigrations non deve fallire e deve creare/usare media_schema_migrations.
}
```

### 3. Invocare il runner al boot (fail-closed)

In `internal/app/modules/media/database.go`, dopo `PingContext` e prima di `ensureMediaClipFoldersSchema`:

```go
import pgmediaops "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"

// ...
db.SetConnMaxLifetime(...)

if err := db.PingContext(ctx); err != nil { ... }

if _, err := pgmediaops.RunMediaMigrations(ctx, db); err != nil {
    _ = db.Close()
    return nil, fmt.Errorf("media PostgreSQL: run media migrations: %w", err)
}
if err := ensureMediaClipFoldersSchema(ctx, db, pgmigration.MediaClipFoldersDDL); err != nil { ... }
```

Verificare che non esista un import cycle: `mediaops` importa solo `database/sql`, `migrations/postgres`, `buildinfo` e `digest`; `postgres/media` già importa `mediaops`. Quindi `internal/app/modules/media` → `mediaops` è lecito.

Nota: le migrazioni 001–022 sono idempotenti per costruzione (`CREATE TABLE IF NOT EXISTS`, `DO $$ ... IF EXISTS`), tranne 010/011 che restano fuori dal registro (deployment-managed one-shots, come già documentato in `embed_ddl.go`). Sul DB vivo il primo run applicherà tutte le voci del registro, registrerà i checksum e **applicherà 013** (drop di `thumb_url`).

### 4. Convergenza del DB vivo (una tantum, ordinata)

Prima del deploy:
1. fermare i writer che usano `schema_migrations`? No: il ledger di RenderingGen non viene toccato.
2. eseguire le migrazioni media:

```bash
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media \
  -c "SELECT to_regclass('public.thumb_url');"  # esiste ancora
# riavvia pipelinegen: il boot esegue RunMediaMigrations
sudo systemctl restart pipelinegen.service
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media \
  -c "SELECT version, filename FROM media_schema_migrations ORDER BY version;"
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media \
  -c "SELECT column_name FROM information_schema.columns WHERE table_name='media_assets' AND column_name='thumb_url';"
# atteso: ledger popolato (14,1,2,3,4,6,7,8,9,12,13,15,16,17,18,19,20,22) e thumb_url assente
```

### 5. Allineare admin/backfill

`internal/platform/postgres/media/backfill/backfill.go:126` chiama già `RunMediaMigrations`: ora funzionerà. Verificare che nessun tool esterno (script in `ops/`) scriva su `schema_migrations` per il piano media.

---

## Verifica

```bash
# 1. test unitari runner + collisione
cd refactored && go test ./internal/platform/postgres/mediaops/... ./internal/platform/postgres/media/ -run 'Migrat|Ledger'
# 2. test live su pipelinegen_media_test
TEST_POSTGRES_DSN="${TEST_POSTGRES_DSN:?usa il DSN di pipelinegen_media_test fornito da make test-postgres}" \
  go test ./internal/platform/postgres/media -run TestRunMediaMigrations
# 3. verifica produzione dopo restart
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc \
  "SELECT count(*) FROM media_schema_migrations; SELECT to_regclass('public.thumb_url');"
```

Criterio: ledger media popolato e checksum-verificato, `thumb_url` rimosso, `schema_migrations` di RenderingGen intatta (35 righe), boot fail-closed se una migrazione embedded viene modificata.

## Rollback

- DDL: `ALTER TABLE media_assets ADD COLUMN thumb_url TEXT NOT NULL DEFAULT ''` (i reader usano solo `thumbnail_url`, quindi il rollback non perde dati).
- Codice: revert dei tre file; la tabella `media_schema_migrations` può restare (inerte) o essere droppata.
- Non toccare `schema_migrations` di RenderingGen.

## Esito implementazione (2026-12-23)

ledger dedicato `media_schema_migrations` (`014` riscritto, runner aggiornato, test di collisione); migrazioni 001–029 applicate al boot (ledger popolato, `thumb_url` rimossa, `schema_migrations` RenderingGen intatta a 36 righe).
