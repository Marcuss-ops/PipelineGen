# 13 · P2 · Istanze zombie, file SQLite morti e backup manuali senza retention

**Stato:** CHIUSO · 2026-12-23
**Area:** workspace `/home/pierone/src/go-master/projects/Pyt/VeloxEditing/data/`, `refactored/data/`, `refactored/cmd/admin/internal/audit/data/`, `.gitignore`, `internal/platform/sqlite/doctor.go`
**Evidenza:**
- **`VeloxEditing/data/` (root workspace, non `refactored/data/`)**: 4 DB SQLite modificati il 2026-12-23 ma con **0 righe di business**:
  - `data/cache/cache.db.sqlite` 3,5 MB → solo 10 righe `schema_migrations`;
  - `data/media/media.db.sqlite` 3,4 MB → solo 5 `schema_migrations` + 1 `control_plane_meta`;
  - `data/observability/api_requests.db.sqlite` 3,4 MB → solo 7 `schema_migrations`;
  - `data/jobs/jobs.db.sqlite` 307 KB → solo 11 `schema_migrations`;
  - `data/pipelinegen.db.sqlite` 0 B.
  - Nessun riferimento in systemd (`WorkingDirectory=.../refactored`, `config.yaml storage.data_dir: ./data`) né in script/ops (grep).
- **File 0 byte in `refactored/data/`** (residui di glob non espansi): `data/pipelinegen.db`, `data/jobs.db`, `data/*.sqlite`, `data/jobs.db.sqlite`, `data/media.db.sqlite`, `data/*.db`, `data/pipelinegen.db.sqlite`.
- `refactored/data/backups/cleanup-20261205/empty-db-files/{media,jobs}.db.sqlite` (0 B).
- `refactored/cmd/admin/internal/audit/data/{media,cache,jobs,observability}/*.sqlite`: 4 file da 4 KB vuoti, creati il 2026-10-28 (output di un `audit` eseguito con `--data-dir` relativo).
- `refactored/data/jobs/backups/jobs-20261221-{canary-cleanup,rapina-dedupe}.db.sqlite`: **167 MB** di backup manuali dentro `data/`, nessuna retention (non coperti dal GC).
- Tabelle cross-plane residue in `media.db.sqlite`: `run_observability` (0 righe), `render_attempt_analytics` (3 righe) — trattate dal ticket 03.
- `ChrononTemplate/catalog/geographic_catalog.v1.sqlite` (82 MB): catalogo statico, non operativo — da documentare come tale (non è uno zombie).

**Impatto:** superficie d'attacco e confusione operativa (più `data/` con nomi identici a quelli veri), backup/GC che pescano file inutili, rischio che un comando lanciato dalla directory sbagliata legga/scrivа l'istanza sbagliata (nel root `data/` c'è un DB `pipelinegen_media`? no, ma gli stessi nomi di piano), 167 MB non governati.

---

## Causa radice

Esecuzioni storiche di comandi con `--data-dir` relativo dalla root del workspace hanno creato un secondo set di DB; file glob (`*.sqlite`, `*.db`) sono stati creati letteralmente; i backup manuali sono rimasti in `data/`; i fixture di audit sono stati committati/leftover nel repo.

---

## Soluzione completa, file per file

### 1. Verificare e archiviare `VeloxEditing/data/`

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing
# conferma che nessun processo tiene aperti questi file
lsof +D "$PWD/data" 2>/dev/null | grep -E '\.sqlite' || true
# conferma che il servizio usa refactored/data
systemctl show pipelinegen.service -p WorkingDirectory
# archivio + rimozione (irreversibile solo dopo il tar)
tar -czf /var/backups/pipelinegen/retired-workspace-data-20261223.tar.gz data
# rimuovi solo i DB/shell identificati (non la directory archive con i report)
rm -f data/cache/cache.db.sqlite data/media/media.db.sqlite \
      data/observability/api_requests.db.sqlite data/jobs/jobs.db.sqlite \
      data/pipelinegen.db.sqlite
# verifica
find data -maxdepth 3 -name "*.sqlite*" -o -name "*.db"
```

Aggiungere in `.gitignore` (root e `refactored/.gitignore`) le regole per evitare ricadute:
`data/**/*.sqlite*`, `data/**/*.db`, `*.db.sqlite-shm`, `*.db.sqlite-wal`.

### 2. Rimuovere i file 0 byte e quelli con nome glob letterale

```bash
cd refactored
find data -maxdepth 2 -type f \( -name "*.db" -o -name "*.sqlite" -o -name "*.sqlite3" \) -size 0 -print -delete
# rimuove anche i file letterali '* .sqlite' / '* .db' creati per errore
rm -f 'data/*.sqlite' 'data/*.db'
rm -rf data/backups/cleanup-20261205/empty-db-files
```

Aggiungere un check in `admin db doctor` / `internal/platform/sqlite/doctor.go`: se sotto `<data_dir>` esistono file DB di dimensione 0 o con nome contenente `*`, riportare finding `empty-or-glob-db-file` (errore con `--strict`). Il check usa `filepath.Glob` e `filepath.WalkDir`.

### 3. Fixture di audit fuori dal repo

`refactored/cmd/admin/internal/audit/*` scrive in `data/` relativo: cambiare i test/comandi perché usino `t.TempDir()` o un `--data-dir` esplicito. Rimuovere i 4 file da 4 KB (`cmd/admin/internal/audit/data/`) e aggiungere `cmd/admin/internal/audit/data/` a `.gitignore`. Verificare con:

```bash
grep -rn "internal/audit/data\|\"data\"" cmd/admin/internal/audit/*.go
go test ./cmd/admin/internal/audit/...
```

### 4. Backup manuali: spostare e mettere retention

```bash
mkdir -p /var/backups/pipelinegen/sqlite/manual
mv refactored/data/jobs/backups/jobs-20261221-*.db.sqlite /var/backups/pipelinegen/sqlite/manual/
rmdir refactored/data/jobs/backups 2>/dev/null || true
# retention 14 giorni (coerente con il ticket 01)
find /var/backups/pipelinegen/sqlite/manual -type f -name '*.sqlite' -mtime +14 -delete
```

Aggiungere `data/**/backups/` al file di esclusione del GC (`velox gc`) e alla lista di ciò che non deve stare in `data/`.

### 5. Tabelle vuote nel DB media: verifica, non drop cieco

Le tabelle PG `clip_render_cache` (0 righe), `clip_render_chunk_cache` (0 righe), `asset_renditions` (0), `media_asset_features` (0), `media_embedding_families` (0) sono referenziate dal codice:
- `asset_renditions` ← `internal/platform/postgres/media/media_repository.go:619`;
- `media_asset_features` ← `internal/platform/postgres/media/vector_surfaces.go:195`;
- `media_embedding_families` ← `migrations/postgres/002` (validazione famiglie);
- `clip_render_cache`/`clip_render_chunk_cache` ← `internal/app/wiring/registry_internal_modules_render.go:379` (log) e cliprender.

Non sono zombie da droppare: sono feature con writer ma senza traffico. Aggiungere in `docs/operations/database-inventory.md` la nota "vuote per design, owner <file>" e un check di crescita; rivalutare il drop solo se la feature viene dismessa.

### 6. Catalogo statico

Documentare `ChrononTemplate/catalog/geographic_catalog.v1.sqlite` (82 MB) in `docs/operations/database-inventory.md` come asset statico di Chronon, non soggetto a backup/retention DB.

---

## Verifica

```bash
# nessun DB operativo fuori da refactored/data
find /home/pierone/src/go-master/projects/Pyt/VeloxEditing/data -name '*.sqlite*' -o -name '*.db'
# nessun file 0 byte / glob in refactored/data
find refactored/data -maxdepth 2 -type f \( -name '*.db' -o -name '*.sqlite' \) -size 0 -o -name '*\**'
# il servizio continua a usare solo refactored/data
systemctl status pipelinegen.service --no-pager | head -5
```

## Rollback

I file rimossi sono nell'archivio `retired-workspace-data-20261223.tar.gz` e i backup in `/var/backups/pipelinegen/sqlite/manual/`. Ripristinare estraendo l'archivio; non ricreare directory `data/` alternative.

## Esito implementazione (2026-12-23)

root `VeloxEditing/data` archiviato in /var/backups/pipelinegen/retired-workspace-data-20261223.tar.gz e rimosso; file 0-byte/glob eliminati; fixture cmd/admin/internal/audit/data rimosse e .gitignore aggiornato; backup manuali spostati in /var/backups/pipelinegen/sqlite/manual (retention 14g). Controllo doctor non aggiunto.
