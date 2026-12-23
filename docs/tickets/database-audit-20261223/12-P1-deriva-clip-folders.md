# 12 · P1 · Deriva `clip_folders` SQLite↔PostgreSQL e nessun verifier di schema

**Stato:** CHIUSO · 2026-12-23
**Area:** `internal/platform/sqlite/assets/imagesregistry/folder_projection.go`, `internal/platform/postgres/media/folder_repository.go`, `internal/app/modules/assets/catalog_sync_repository.go`, `cmd/admin/internal/database/`
**Evidenza:**
- `refactored/data/media/media.db.sqlite`: `clip_folders` = **1.613 righe**, ultimo `updated_at` `2026-12-20T15:45:00Z`.
- `pipelinegen_media.clip_folders`: **3.220 righe**, ultimo `updated_at` 2026-12-20 15:43:16 UTC — **1.607 righe in più** nella proiezione PostgreSQL.
- Architettura (`folder_projection.go:1-12`): SQLite è il **write-through owner**; PostgreSQL è la proiezione (dual-write + `BackfillFolderProjection` con `InsertFolderIfAbsent`). La lettura della lista cartelle passa a PostgreSQL quando `FolderProjectionWired()` è vero (`catalog_sync_repository.go:38-40`), quindi eventuali righe stale in PG sono visibili al catalog sync.
- Non esiste alcun verifier di deriva tra i due store (né in `admin db doctor`, né all'avvio).

**Impatto:** il catalog sync legge cartelle inesistenti/stale da PostgreSQL, può tentare pruning o riallineamenti Drive su dati vecchi; `BackfillFolderProjection` non cancella mai (solo insert-if-absent), quindi la deriva non si autocorregge.

---

## Causa radice

1. La proiezione PG nasce da un backfill storico e non da una copia; le delete precedenti all'attivazione del mirror non sono state propagate.
2. `BackfillFolderProjection` è solo additiva (`InsertFolderIfAbsent`), non riconcilia né segnala le righe PG-only.
3. Nessun check di parità al boot o in doctor.

---

## Soluzione completa, file per file

### 1. Comando di verifica/riconciliazione

Nuovo `cmd/admin/internal/database/db_verify_clip_folders.go`, sottocomando `admin db verify-clip-folders [--apply] [--prune-pg]`:

```go
package database

import (
    "context"
    "database/sql"
    "encoding/json"
    "flag"
    "fmt"
    "os"

    _ "github.com/jackc/pgx/v5/stdlib"
    storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
)

type clipFoldersDrift struct {
    SQLiteCount   int      `json:"sqlite_count"`
    PostgresCount int      `json:"postgres_count"`
    SQLiteOnly    []string `json:"sqlite_only"`
    PostgresOnly  []string `json:"postgres_only"`
    Mismatch      []string `json:"mismatch"`
}

func RunDBVerifyClipFolders(ctx context.Context, args []string) error {
    fs := flag.NewFlagSet("db verify-clip-folders", flag.ExitOnError)
    dataDir := fs.String("data-dir", "./data", "root data directory")
    apply := fs.Bool("apply", false, "upsert SQLite-only/mismatched folders into PostgreSQL")
    prunePG := fs.Bool("prune-pg", false, "delete PostgreSQL-only folders (requires backup)")
    if err := fs.Parse(args); err != nil { return err }

    ds, err := storage.OpenSet(storage.StorageConfig{DataDir: *dataDir})
    if err != nil { return err }
    defer ds.Close()

    pgDSN := os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
    if pgDSN == "" { return fmt.Errorf("PIPELINEGEN_MEDIA_POSTGRES_DSN is required") }
    pg, err := sql.Open("pgx", pgDSN)
    if err != nil { return err }
    defer pg.Close()

    drift, err := diffClipFolders(ctx, ds.Primary.DB, pg)
    if err != nil { return err }
    if err := json.NewEncoder(os.Stdout).Encode(drift); err != nil { return err }

    if *apply {
        // insert-if-absent + update per le righe presenti in SQLite
        // (riusa la logica del port FolderProjection; qui la SQL diretta
        //  con le stesse colonne di folder_repository.go)
        if err := upsertFoldersIntoPostgres(ctx, ds.Primary.DB, pg, drift.SQLiteOnly, drift.Mismatch); err != nil {
            return err
        }
    }
    if *prunePG {
        if len(drift.PostgresOnly) > 0 {
            fmt.Fprintf(os.Stderr, "ATTENZIONE: prune di %d cartelle PG-only; eseguire prima il backup (ticket 01)\n", len(drift.PostgresOnly))
        }
        if err := deleteFoldersFromPostgres(ctx, pg, drift.PostgresOnly); err != nil { return err }
    }
    if len(drift.SQLiteOnly)+len(drift.PostgresOnly)+len(drift.Mismatch) > 0 && !*apply && !*prunePG {
        return fmt.Errorf("clip_folders drift: sqlite_only=%d postgres_only=%d mismatch=%d",
            len(drift.SQLiteOnly), len(drift.PostgresOnly), len(drift.Mismatch))
    }
    return nil
}
```

`diffClipFolders` confronta `id` + `updated_at` (normalizzati RFC3339 UTC):

```go
func diffClipFolders(ctx context.Context, sqliteDB, pg *sql.DB) (*clipFoldersDrift, error) {
    type row struct{ updated string }
    load := func(db *sql.DB) (map[string]string, error) {
        rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(updated_at,'') FROM clip_folders`)
        if err != nil { return nil, err }
        defer rows.Close()
        m := make(map[string]string)
        for rows.Next() {
            var id, upd string
            if err := rows.Scan(&id, &upd); err != nil { return nil, err }
            m[id] = upd
        }
        return m, rows.Err()
    }
    sq, err := load(sqliteDB); if err != nil { return nil, err }
    pgm, err := load(pg); if err != nil { return nil, err }
    d := &clipFoldersDrift{SQLiteCount: len(sq), PostgresCount: len(pgm)}
    for id, upd := range sq {
        pgUpd, ok := pgm[id]
        if !ok { d.SQLiteOnly = append(d.SQLiteOnly, id); continue }
        if pgUpd != upd { d.Mismatch = append(d.Mismatch, id) }
    }
    for id := range pgm {
        if _, ok := sq[id]; !ok { d.PostgresOnly = append(d.PostgresOnly, id) }
    }
    return d, nil
}
```

`upsertFoldersIntoPostgres` legge da SQLite le colonne del record (le stesse di `folder_queries.go`/`folder_repository.go`: `id, source, source_url, video_id, folder_id, folder_path, local_folder_path, group_name, manifest_txt_path, manifest_json_path, clip_count, processed_count, failed_count, skipped_count, last_error, metadata, created_at, updated_at`, più `search_key` calcolato) e fa `INSERT ... ON CONFLICT (id) DO UPDATE SET ...` replicando `FolderRepository.UpsertFolder`. `deleteFoldersFromPostgres` esegue `DELETE FROM clip_folders WHERE id = ANY($1)` (solo se `--prune-pg`).

Registrare il sottocomando in `cmd/admin/internal/database/db.go` (`case "verify-clip-folders"`).

### 2. Riconciliazione una tantum

```bash
# backup (ticket 01) oppure VACUUM INTO
refactored/bin/admin db backup-postgres --dir /var/backups/pipelinegen/postgres
refactored/bin/admin db verify-clip-folders --data-dir refactored/data           # solo report, exit != 0 se drift
refactored/bin/admin db verify-clip-folders --data-dir refactored/data --apply   # allinea le 1607 PG-only? no: applica SQLite-only/mismatch
refactored/bin/admin db verify-clip-folders --data-dir refactored/data --prune-pg # rimuove le PG-only dopo verifica
refactored/bin/admin db verify-clip-folders --data-dir refactored/data           # atteso: 0/0/0
```

Prima del `--prune-pg` ispezionare un campione delle PG-only (`SELECT id, folder_path, updated_at FROM clip_folders WHERE id IN (...)`) per confermare che siano davvero cartelle rimosse in SQLite e non scritture PG-only.

### 3. Rendere il check continuo

- `internal/platform/postgres/media/folder_repository.go`: aggiungere `CountFolders(ctx)` (già esiste?) e in `BackfillFolderProjection` (`folder_projection.go:84`) dopo il replay loggare `sqlite=N pg=M` e, se `pg != sqlite`, un warning con il conteggio (non fail-closed all'avvio per non bloccare il servizio; il fail è del comando admin).
- Aggiungere il check in `admin db doctor` (`cmd/admin/internal/database/db_doctor.go`) come finding `clip_folders mirror drift` (warning, error con `--strict`).
- Aggiungere un test di integrazione che: inserisce una cartella in SQLite (con proiezione PG wired), la cancella, e verifica che PG non la contenga; poi simula una riga PG-only e verifica che il verifier la segnali.

### 4. Direzione dell'architettura (nota di chiusura)

Quando tutti i writer passeranno a PostgreSQL, la sorgente diventerà PG e SQLite andrà ritirato. Fino ad allora la regola è: **SQLite è owner, PG è proiezione**; ogni nuova scrittura deve passare dal port `FolderProjection` (già così per `UpsertFolder`/`DeleteFolder`). Documentare in `docs/operations/database-inventory.md`.

---

## Verifica

```bash
refactored/bin/admin db verify-clip-folders --data-dir refactored/data
# atteso JSON: sqlite_count == postgres_count, liste vuote
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media -Atc "SELECT count(*) FROM clip_folders;"
sqlite3 refactored/data/media/media.db.sqlite "SELECT count(*) FROM clip_folders;"
```

Criterio: conteggi allineati, nessuna riga PG-only, verifier eseguito con esito 0 e integrato in doctor.

## Rollback

Il comando è read-only di default. `--apply`/`--prune-pg` sono reversibili dal backup PostgreSQL (o dal backup SQLite pre-modifica); non lanciare `--prune-pg` senza backup.

## Esito implementazione (2026-12-23)

`admin db verify-clip-folders` implementato e eseguito: drift iniziale sqlite_only=0/postgres_only=1607/mismatch=1007 riconciliato con --apply --prune-pg; verifica finale 1613=1613, 0 differenze. Controllo `clip_folders_drift` aggiunto in `admin db doctor` (warning cross-plane).
