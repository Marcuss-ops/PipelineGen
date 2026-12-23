# 08 · P1 · WAL SQLite a 523 MB e VACUUM/checkpoint insufficienti

**Stato:** CHIUSO · 2026-12-23
**Area:** `internal/platform/sqlite/pragmas.go`, `internal/platform/sqlite/pool.go`, `internal/platform/sqlite/retention.go`, `internal/platform/sqlite/doctor.go`
**Evidenza:**
- `refactored/data/media/media.db.sqlite-wal` = **523 MB** alle 10:26 UTC; il log di `pipelinegen-retention.service` delle 03:33 riporta `pre_wal_bytes: 1.020.264.472` (~1,02 GB) troncato a 0 dal checkpoint notturno. Ricrescita ~70 MB/h.
- `cache.db.sqlite-wal` = 11 MB su un DB di 12 MB (quasi 1:1).
- `jobs.db.sqlite-wal` 4,8 MB su 169 MB (sano).
- `internal/platform/sqlite/pragmas.go:22-27`: il set canonico è `journal_mode=WAL`, `busy_timeout=5000`, `synchronous=NORMAL`, `foreign_keys=ON`. **Mancano** `wal_autocheckpoint` e `journal_size_limit`.
- `internal/platform/sqlite/pool.go:137-150`: writer e reader hanno `SetConnMaxLifetime(0)` (connessioni eterne); reader `MaxIdleConns(numReaders)` con `numReaders = runtime.NumCPU()`.
- `ApplyRetentionPlan` (`retention.go`) fa `wal_checkpoint(TRUNCATE)` una volta al giorno (03:33) e `VACUUM` solo se `deletedTotal > 0`; per questo il WAL cresce per ~24 h prima di essere troncato.
- Il file media da 536 MB contiene ~510 MB di `resource_observations`/indici (vedi ticket 03): la pressione WAL è in gran parte causata da quel routing.

**Impatto:** 1 GB di WAL significa 1 GB di scritture non checkpointate; un crash/riavvio in quel momento rigioca il WAL, il disco si riempie (79% usato nel log retention), i backup `VACUUM INTO` sono più lenti e il rischio di `SQLITE_BUSY` aumenta.

---

## Causa radice

1. Nessun limite di dimensione/autocheckpoint sul WAL nel set di PRAGMA.
2. Possibili reader long-lived che trattengono uno snapshot WAL (connessioni mai riciclate, transazioni di lettura non chiuse): il checkpoint non può avanzare oltre il reader più vecchio.
3. Checkpoint `TRUNCATE` solo giornaliero; nessun checkpoint incrementale durante il giorno.
4. Volume di scrittura telemetria nel piano media (ticket 03).

---

## Soluzione completa, file per file

### 1. PRAGMA aggiuntivi nel set canonico

`internal/platform/sqlite/pragmas.go`:

```go
const (
    canonicalJournalMode   = "WAL"
    canonicalSynchronous   = "NORMAL"
    canonicalBusyTimeoutMS = 5000
    canonicalForeignKeys   = "ON"
    // WAL non deve superare ~64 MB: auto-checkpoint ogni 4000 pagine (~16 MB)
    // e troncamento del file WAL dopo il checkpoint.
    canonicalWALAutoCheckpoint = 4000
    canonicalJournalSizeLimit  = 67108864 // 64 MiB
)

var canonicalPragmas = []sqlitePragma{
    {name: "journal_mode", value: canonicalJournalMode, uriValue: "journal_mode(WAL)"},
    {name: "busy_timeout", value: fmt.Sprint(canonicalBusyTimeoutMS), uriValue: "busy_timeout(5000)"},
    {name: "synchronous", value: canonicalSynchronous, uriValue: "synchronous(NORMAL)"},
    {name: "foreign_keys", value: canonicalForeignKeys, uriValue: "foreign_keys(1)"},
    {name: "wal_autocheckpoint", value: fmt.Sprint(canonicalWALAutoCheckpoint), uriValue: "wal_autocheckpoint(4000)"},
    {name: "journal_size_limit", value: fmt.Sprint(canonicalJournalSizeLimit), uriValue: "journal_size_limit(67108864)"},
}
```

`applyCanonicalPragmas` già esegue `PRAGMA <name> = <value>` via `ExecContext` per ogni voce (solo `journal_mode` usa `QueryRow`): `wal_autocheckpoint` e `journal_size_limit` funzionano senza altre modifiche. Anche `sqliteDSN` (usato da `NewSQLiteDB`) aggiunge automaticamente `_foreign_keys=on`; per il driver URI (`DualPool`) i nuovi `_pragma` arrivano da `pragmaURIParams()`.

### 2. Riciclare le connessioni reader

`internal/platform/sqlite/pool.go:137-150`:

```go
writer.SetMaxOpenConns(1)
writer.SetMaxIdleConns(1)
writer.SetConnMaxLifetime(0) // il writer è unico e serializza; ok

reader.SetMaxOpenConns(numReaders)
reader.SetMaxIdleConns(numReaders)
// Un reader idle non deve restare per sempre: se ha aperto una transazione
// di lettura lo snapshot blocca il checkpoint WAL. 15 minuti di inattività
// riciclano la connessione e rilasciano lo snapshot.
reader.SetConnMaxIdleTime(15 * time.Minute)
reader.SetConnMaxLifetime(30 * time.Minute)
```

### 3. Checkpoint periodico leggero e diagnostica

Aggiungere in `internal/platform/sqlite/retention.go` (o in un nuovo `internal/platform/sqlite/wal.go`) una funzione riusabile:

```go
// CheckpointWAL esegue un PASSIVE checkpoint (non blocca i writer) e
// riporta busy/log/checkpointed frames. TRUNCATE è riservato alla retention
// notturna perché richiede tutti i reader fuori.
func CheckpointWAL(ctx context.Context, db *sql.DB, truncate bool) (busy, logFrames, done int64, err error) {
    sqlStmt := "PRAGMA wal_checkpoint(PASSIVE)"
    if truncate { sqlStmt = "PRAGMA wal_checkpoint(TRUNCATE)" }
    err = db.QueryRowContext(ctx, sqlStmt).Scan(&busy, &logFrames, &done)
    return
}
```

E sporcare questo valore in `/health` o `admin db status` (`cmd/admin/internal/database/db_status.go`) aggiungendo `wal_bytes` al JSON (esiste già `WALBytes` in `RetentionResult`, non in `db status`): allertare se `wal_bytes > 128 MB` per > 30 minuti.

Aggiungere al timer/loop operativo un checkpoint PASSIVE ogni 15 minuti (es. nel worker di manutenzione o come `ExecStartPre` di `pipelinegen-gc.service`, o job cron):

```bash
sqlite3 refactored/data/media/media.db.sqlite "PRAGMA wal_checkpoint(PASSIVE);"
sqlite3 refactored/data/cache/cache.db.sqlite "PRAGMA wal_checkpoint(PASSIVE);"
```

(preferibile in Go nel worker, così non serve la CLI `sqlite3` e si integra con le metriche).

### 4. Ridurre il volume di scrittura sul piano media

Applicare il ticket 03: sposta `resource_observations` e `api_requests` in observability. Dopo il move e `VACUUM`, il media DB scende da ~536 MB a ~20-30 MB e il WAL non avrà più 830k righe/5 giorni da scrivere.

### 5. VACUUM anche quando la retention non cancella

In `ApplyRetentionPlan` (`retention.go`), oggi `VACUUM` avviene solo se `deletedTotal > 0` (corretto per evitare rewrite inutili). Documentare pero' che dopo un `move-telemetry` (che droppa tabelle) va eseguito un `VACUUM` esplicito, e aggiungere a `admin db doctor` un check `freelist_pct > 20% && deleted_ok -> suggerisci VACUUM`.

### 6. Verifica dei reader long-lived

Con SQLite non c'è una view dei lettori; strumenti pratici:
- `admin db status` riporta `wal_bytes`; se resta > 64 MB nonostante `journal_size_limit`, un reader tiene lo snapshot.
- `lsof -p $(pidof pipelinegen) | grep media.db.sqlite-wal` per confermare il processo.
- Cercare `rows.Close()` mancanti nei percorsi che aprono `QueryContext` su media DB: usare `golangci-lint`/`rowserrcheck` (aggiungere al lint) e un test `go vet`. In particolare i path che fanno scan lunghi (export/backfill) devono usare `context` con deadline.

---

## Verifica

```bash
# dopo il deploy (in ordine): WAL limitato e checkpoint funzionante
sqlite3 refactored/data/media/media.db.sqlite "PRAGMA wal_autocheckpoint; PRAGMA journal_size_limit; PRAGMA wal_checkpoint(PASSIVE);"
ls -l refactored/data/media/media.db.sqlite-wal
# attendersi: wal_autocheckpoint=4000, journal_size_limit=67108864, WAL << 128 MB
# integrità
sqlite3 refactored/data/media/media.db.sqlite "PRAGMA integrity_check;"
```

Test: `go test ./internal/platform/sqlite/...` (inclusi i test pool/pragma), più un test che scrive 100 MB di righe e verifica che il WAL resti sotto il limite.

## Rollback

Revert dei PRAGMA aggiunti e delle connessioni reader; il WAL torna a crescere fino al checkpoint notturno. Non eseguire `VACUUM` online sul DB vivo senza `wal_checkpoint(TRUNCATE)` preventivo e senza backup (ticket 01).

## Esito implementazione (2026-12-23)

PRAGMA `wal_autocheckpoint=4000` e `journal_size_limit=64MiB` nel set canonico e verificati via `admin db status`; reader pool con ConnMaxIdleTime 15m/Lifetime 30m; helper `CheckpointWAL`; WAL media da 523 MB a ~2,7 MB dopo move-telemetry/vacuum. Controllo freelist in doctor non aggiunto.
