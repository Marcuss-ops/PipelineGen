# 01 · P0 · Nessun backup automatico di PostgreSQL (né timer per i piani SQLite)

**Stato:** CHIUSO · 2026-12-23
**Area:** `ops/systemd/`, `scripts/`, `cmd/admin/internal/database/`, `internal/platform/postgres/mediaops/`, `docs/operations/`
**Evidenza:**
- `systemctl list-timers --all` non contiene alcun timer di backup. Cron utente: solo `drive_inventory` e `retention_ops_jobs.sh`.
- Nessun riferimento a `pg_dump`/`pg_basebackup`/`pgBackRest`/`wal-g` nel repo (grep su `refactored/`).
- `cmd/admin/internal/database/db_backup.go` esegue `storage.Backup` su **una sola** SQLite (`PrimaryDBFullPath()`); `internal/platform/sqlite/backup.go:72` espone `DatabaseSet.BackupSet` per i tre piani, ma nessun comando/timer lo invoca.
- Unici backup presenti: `data/jobs/backups/jobs-20261221-{canary-cleanup,rapina-dedupe}.db.sqlite` (manuali, 167 MB, nessuna retention).
- `pipelinegen_media` = 2.394 MB, 27 tabelle, unico esemplare, container con volume `postgres-test-data`.

**Impatto:** perdita del container/volume, corruzione logica (es. `DROP`/`DELETE` errato), ransomware o errore umano = perdita definitiva del catalogo media e della coda render. RPO non definito (di fatto infinito), RTO non testato.

---

## Causa radice

1. Esiste il codice di backup SQLite ma **non è schedulato** e non copre PostgreSQL.
2. Non esiste un comando canonico di backup PostgreSQL né una verifica di ripristino automatica.
3. Non esiste retention dei backup né copia off-host.

---

## Soluzione completa, file per file

### 1. Comando canonico `admin db backup` per PostgreSQL

Aggiungere `--plane` a `cmd/admin/internal/database/db_backup.go`:

```go
// cmd/admin/internal/database/db_backup.go
fs := flag.NewFlagSet("db backup", flag.ExitOnError)
dataDir := fs.String("data-dir", "./data", "root data directory")
out := fs.String("out", "", "output backup path (required)")
plane := fs.String("plane", "media", "sqlite plane: media|jobs|observability|cache|all")
```

Per `plane == "all"` usare il percorso già esistente `DatabaseSet.BackupSet`:

```go
// cmd/admin/internal/database/db_backup.go (nuovo branch)
if *plane == "all" {
    ds, err := storage.OpenSet(storage.StorageConfig{ /* stessi campi di db_status.go */ })
    if err != nil { return fmt.Errorf("open set: %w", err) }
    defer ds.Close()
    manifest, err := ds.BackupSet(ctx, *out)
    if err != nil { return err }
    return json.NewEncoder(os.Stdout).Encode(manifest)
}
```

Per PostgreSQL aggiungere un comando dedicato (più sicuro di shellare `pg_dump` dentro il binario Go):

`cmd/admin/internal/database/db_backup_postgres.go`

```go
package database

import (
    "context"
    "encoding/json"
    "flag"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "time"
)

// RunDBBackupPostgres produces a custom-format dump, verifies it with
// pg_restore --list, then renames the temp file into place.
func RunDBBackupPostgres(ctx context.Context, args []string) error {
    fs := flag.NewFlagSet("db backup-postgres", flag.ExitOnError)
    container := fs.String("container", "pipelinegen-postgres-test", "postgres container")
    user := fs.String("user", "pipelinegen", "postgres role")
    db := fs.String("db", "pipelinegen_media", "database")
    dir := fs.String("dir", "/var/backups/pipelinegen/postgres", "backup directory")
    keep := fs.Int("keep", 14, "number of daily dumps to keep")
    if err := fs.Parse(args); err != nil { return err }
    if err := os.MkdirAll(*dir, 0o750); err != nil { return err }

    ts := time.Now().UTC().Format("20060102T150405Z")
    tmp := filepath.Join(*dir, fmt.Sprintf("%s-%s.dump.tmp", *db, ts))
    final := filepath.Join(*dir, fmt.Sprintf("%s-%s.dump", *db, ts))

    // pg_dump dentro il container: nessuna password sulla riga di comando,
    // il container la legge da POSTGRES_PASSWORD/ambiente.
    dump := exec.CommandContext(ctx, "docker", "exec", *container,
        "pg_dump", "-U", *user, "-d", *db, "-Fc", "-Z", "6", "-f", "/tmp/backup.dump")
    if out, err := dump.CombinedOutput(); err != nil {
        return fmt.Errorf("pg_dump: %w: %s", err, out)
    }
    cp := exec.CommandContext(ctx, "docker", "cp",
        *container+":/tmp/backup.dump", tmp)
    if out, err := cp.CombinedOutput(); err != nil {
        return fmt.Errorf("docker cp: %w: %s", err, out)
    }
    _ = exec.CommandContext(ctx, "docker", "exec", *container, "rm", "-f", "/tmp/backup.dump").Run()

    // Verifica strutturale: il dump deve essere leggibile e contenere le tabelle chiave.
    list := exec.CommandContext(ctx, "docker", "exec", "-i", *container,
        "pg_restore", "--list")
    list.Stdin, _ = os.Open(tmp)
    listing, err := list.CombinedOutput()
    if err != nil {
        return fmt.Errorf("pg_restore --list failed (dump non valido): %w: %s", err, listing)
    }
    for _, want := range []string{"media_assets", "asset_locations", "outbox_events", "render_jobs"} {
        if !containsLine(listing, want) {
            return fmt.Errorf("dump verification: missing table %q", want)
        }
    }
    if err := os.Rename(tmp, final); err != nil { return err }

    // Retention locale (le copie off-host sono gestite dal passo 3).
    pruneOldDumps(*dir, *db, *keep)

    return json.NewEncoder(os.Stdout).Encode(map[string]any{
        "path": final, "size_bytes": fileSize(final), "verified": true,
        "completed_at": time.Now().UTC().Format(time.RFC3339),
    })
}
```

Registrare il sottocomando in `cmd/admin/internal/database/db.go`:

```go
case "backup-postgres":
    return RunDBBackupPostgres(ctx, rest)
```

Aggiornare l'usage (`db.go:32`) e i test in `cmd/admin/internal/database/` con un test che verifica `containsLine`.

### 2. Schedulazione SQLite + PostgreSQL

Nuovo script `scripts/db-backup-all.sh`:

```bash
#!/usr/bin/env bash
set -Eeuo pipefail
REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"
source scripts/lib/dotenv.sh
load_dotenv_missing "$REPO_DIR/.env"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
SQLITE_DIR="/var/backups/pipelinegen/sqlite/$STAMP"
mkdir -p "$SQLITE_DIR"

# 1) SQLite: snapshot coerente dei tre piani durevoli + manifest
./bin/admin db backup --plane all --data-dir ./data --out "$SQLITE_DIR"

# 2) PostgreSQL: dump custom + verify
./bin/admin db backup-postgres --dir /var/backups/pipelinegen/postgres

# 3) Copia off-host (object store già presente sul host, porta 9000)
#    Usa la CLI/API dello store già configurato; non cancellare il locale
#    finché la copia remota non è stata verificata.
velox backup upload-if-configured /var/backups/pipelinegen

# 4) Retention locale: 14 giorni (lo script rimuove solo directory più vecchie)
find /var/backups/pipelinegen/sqlite -mindepth 1 -maxdepth 1 -type d \
  -mtime +14 -exec rm -rf {} +
```

Unità systemd (in `ops/systemd/`, da installare in `/etc/systemd/system/`):

```ini
# ops/systemd/pipelinegen-db-backup.service
[Unit]
Description=PipelineGen database backup (SQLite + PostgreSQL)
After=pipelinegen.service docker.service
Requires=docker.service

[Service]
Type=oneshot
User=pierone
Group=pipelinegen-agents
WorkingDirectory=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
EnvironmentFile=/etc/pipelinegen/retention.env
ExecStart=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/scripts/db-backup-all.sh
Nice=10
IOSchedulingClass=idle
TimeoutStartSec=60min
```

```ini
# ops/systemd/pipelinegen-db-backup.timer
[Unit]
Description=Daily PipelineGen database backup

[Timer]
OnCalendar=*-*-* 02:15:00 UTC
Persistent=true
RandomizedDelaySec=5m

[Install]
WantedBy=timers.target
```

Installazione: `sudo cp ops/systemd/pipelinegen-db-backup.{service,timer} /etc/systemd/system/ && sudo systemctl daemon-reload && sudo systemctl enable --now pipelinegen-db-backup.timer`.

### 3. Copia off-host e ripristino verificato

- Aggiungere in `docs/operations/database-backup-restore.md` la procedura:
  1. `docker exec pipelinegen-postgres-test createdb -U pipelinegen restore_check`
  2. `docker exec -i pipelinegen-postgres-test pg_restore -U pipelinegen -d restore_check --clean --if-exists < /var/backups/pipelinegen/postgres/pipelinegen_media-<ts>.dump`
  3. `psql -d restore_check -c "SELECT count(*) FROM media_assets; SELECT count(*) FROM media_assets WHERE NOT EXISTS(...orphan...)";`
  4. `docker exec pipelinegen-postgres-test dropdb -U pipelinegen restore_check`
- Aggiungere un test di restore mensile schedulato (`pipelinegen-db-backup-restore-check.timer`, `OnCalendar=*-*-01 03:00:00`) che esegue i passi 1–4 e fallisce se `media_assets` è vuota o compaiono orfani.
- Definisci in `docs/operations/database-inventory.md` (ticket 15): **RPO ≤ 24 h**, **RTO ≤ 4 h** (dipende dalla dimensione: 2,4 GB si restorano in pochi minuti + verifica).

### 4. Retention dei backup manuali esistenti

- Spostare `data/jobs/backups/jobs-20261221-*.db.sqlite` (167 MB) nell'archivio di backup con retention 14 giorni; non devono restare dentro `data/` (vengono inclusi in copie/GC e non sono tracciati).

---

## Verifica

```bash
# esegue subito un backup completo
refactored/bin/admin db backup --plane all --data-dir refactored/data --out /tmp/sqlite-bak
refactored/bin/admin db backup-postgres --dir /tmp/pg-bak
ls -l /tmp/pg-bak
docker exec pipelinegen-postgres-test pg_restore --list < /tmp/pg-bak/pipelinegen_media-*.dump | grep -E "media_assets|render_jobs"
systemctl list-timers | grep pipelinegen-db-backup
```

Criterio di accettazione: dump verificabile, timer attivo, restore drill eseguito con successo e documento con RPO/RTO.

## Rollback

Rimuovere le unità con `systemctl disable --now pipelinegen-db-backup.timer`, ripristinare `db.go` senza il nuovo case. I file di backup prodotti non vanno cancellati.

## Esito implementazione (2026-12-23)

`admin db backup --plane all` e `db backup-postgres` implementati; timer `pipelinegen-db-backup.timer` + restore-check mensile attivi; backup 20261223T112216Z/112311Z creati e restore drill riuscito (media_assets=56285, orfani=0, ~3 min).
