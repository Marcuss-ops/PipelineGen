# 05 — `admin` lanciato dalla job dir crea un `data/cas` nel posto sbagliato

**Data:** 2026-12-12
**Priorità:** P2 (spazio disco e file nel posto sbagliato, nessun dato corrotto)
**Osservato durante:** primi `index-drive-clip` lanciati da `ops/jobs/<job>/`
**Area:** `cmd/admin/`, `internal/platform/config`, `cmd/admin/internal/drive/index_drive_clip.go`
**Stato:** CHIUSO-CODICE (2026-12-13) — `resolveDefaultConfigPath` trova `config.yaml` anche fuori dalla cwd (bin/../config.yaml), `anchorDataDirToConfigFile` àncora un `data_dir` relativo alla directory del config, `guardCASPath` rifiuta comunque CAS relativo o dentro `ops/jobs`. Test: `data_dir_anchor_test.go`, `cas_guard_test.go`; suite `internal/platform/config` verde.

---

## 1. Cosa è successo

`bin/admin index-drive-clip --manifest ...` lanciato con la working directory sulla job dir
ha creato:

```text
refactored/ops/jobs/<job>/data/cas/sha256/<...>   ← CAS "ombra"
```

Il catalogo puntava a quel `local_path`, non a `refactored/data/cas/sha256/...`: due copie
degli stessi byte, e la seconda dentro `ops/jobs/` (una cartella che il ticket 01 mostra
non essere stabile).

## 2. Causa

La config risolve `storage.data_dir` **rispetto alla working directory**
(`internal/platform/config/types_storage.go:109-120`: il commento dice «is then resolved
via `filepath.Abs` against the current working directory», e la riga 120 è
`abs, err := filepath.Abs(raw)`; il test `path_resolution_test.go` pinna esattamente
questo contratto). Ogni sotto-comando del CLI ricostruisce la composition root partendo da
quel percorso, e `index_drive_clip.go` calcola il CAS così:

```go
casDir := cfg.Storage.FullPath(filepath.Join("cas", "sha256"))
```

Con `cwd` = job dir il risultato cambia, e nessun controllo lo rileva. Lo stesso effetto
colpisce qualunque comando che scriva sotto `data/` (CAS, sqlite operativo, outbox mirror).

## 3. Impatto

- Doppio CAS: byte duplicati, spazio sprecato, `local_path` non canonico nel catalogo.
- Se il ticket 01 è vero (qualcosa pulisce `ops/jobs/`), il `local_path` del catalogo
  diventa un file che non esiste più.
- Il comportamento è **dipendente dalla cwd**: due invocazioni identiche producono stati
  diversi. È la classe di bug più costosa da diagnosticare.

## 4. Fix

### 4.1 Il DataDir si risolve rispetto al file di config, non alla cwd

In `internal/platform/config`, al load: se `storage.data_dir` è relativo, risolverlo
rispetto alla **directory del file di configurazione** (che è nota e stabile), non a
`os.Getwd()`. Se non c'è file di config e il valore è relativo → errore esplicito:

```text
storage.data_dir is relative ("data") and no config file is available to anchor it:
start admin from the repository root or pass an absolute --data-dir
```

### 4.2 Guardia sul percorso del CAS

Dove si costruisce `casDir` (e in generale dove si apre un writer sotto `data/`):

```go
if strings.Contains(filepath.ToSlash(casDir), "/ops/jobs/") {
    return nil, fmt.Errorf("refusing to write the CAS inside ops/jobs (%s): storage.data_dir resolved against the working directory — pass an absolute --data-dir", casDir)
}
```

Meglio fallire che duplicare 377 MB.

### 4.3 Messaggio unico per tutti i comandi admin

Il wrapper unico del ticket 06 (`scripts/admin-service-env`) imposta anche
`cd "$REPO_ROOT"` prima di `exec`, così ogni chiamata ha la stessa base. Con 4.1 è una
cintura in più, non la difesa principale.

### 4.4 Pulizia

Il CAS ombra va rimosso a mano dopo aver verificato che il catalogo punti al path canonico:

```bash
# quali righe puntano a un path non canonico
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -c \
 "SELECT id, (NULLIF(metadata_json,'')::jsonb)->>'local_path' AS p
    FROM media_assets
   WHERE (NULLIF(metadata_json,'')::jsonb)->>'local_path' LIKE '%/ops/jobs/%';"

# se vuoto, i CAS ombra sono orfani
find ops/jobs -type d -name cas -path '*/ops/jobs/*'
```

## 5. Verifica / criteri di accettazione

- [ ] Test: `config.Load` con `storage.data_dir: "data"` e cwd = una temp dir → il valore
      risolto è quello del file di config, non `<cwd>/data`. Il test esistente
      (`internal/platform/config/path_resolution_test.go`) pinna il comportamento vecchio:
      va aggiornato, non cancellato.
- [ ] Test: `indexDriveClip` con un DataDir che punta sotto `ops/jobs` → errore, nessun file
      creato (`filepath.WalkDir` della job dir prima/dopo).
- [ ] Live: `cd ops/jobs/<job> && ../../bin/admin index-drive-clip --manifest ...` scrive il
      CAS in `refactored/data/cas/sha256/` o fallisce; non crea nulla nella job dir.
- [ ] `find ops/jobs -name cas -type d` → vuoto.

## 6. Esito (2026-12-13)

**Stato:** CHIUSO-CODICE in `f6900628d`, antenato di `HEAD` (`61fdbe67a`).

I due test richiesti esistono e passano (percorsi corretti):

```bash
cd refactored
go test ./internal/platform/config/ -run 'DataDir|ResolveDefaultConfigPath' -count=1
go test ./cmd/admin/internal/drive/ -run TestGuardCASPath -count=1
```

- `internal/platform/config/data_dir_anchor_test.go`:
  `TestGetFromPathAnchorsRelativeDataDir`, `TestGetFromPathKeepsAbsoluteDataDir`,
  `TestResolveDefaultConfigPathPrefersCwd`;
- `cmd/admin/internal/drive/cas_guard_test.go`:
  `TestGuardCASPathRejectsOpsJobs`, `TestGuardCASPathRejectsRelative`,
  `TestGuardCASPathAcceptsCanonical`.

Nota: il ticket indicava `cas_guard_test.go` senza percorso; il file sta in
`cmd/admin/internal/drive`, accanto a `guardCASPath`.

Restano non fatte le due voci live della lista sopra (`find ops/jobs -name cas`
su una run nuova): sono misure sull'host, non un blocco per il codice.
