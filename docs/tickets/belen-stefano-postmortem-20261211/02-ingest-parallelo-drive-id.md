# 02 — Basename duplicati nell'ingest parallelo e clip troncate

**Data:** 2026-12-11
**Priorità:** P0 (corrompe i byte pubblicati su Drive)
**Area:** `cmd/admin/internal/drive/ingest_stock_folder.go`,
`stockpipeline/publish`
**Stato:** isolamento per Drive ID committato in `d177b02c1`; riparazione delle
3 clip troncate e prova live ancora aperte.

## 1. Sintomo

Belén e Stefano avevano entrambi `clip_001.mp4 … clip_120.mp4` nella stessa
cartella Drive. Con `--parallel`, due download finivano sullo stesso path
locale e si sovrascrivevano/troncavano a vicenda. Sul Drive sono comparse:

- `clip_012.mp4` da **3.333 s** (80 frame) invece di 4.021 s;
- due `clip_001.mp4` da **1.167 s**;
- il job chiedeva 91 frame (3.792 s) e il Master li rifiutava.

## 2. Evidenza verificata

- `ingest_stock_folder.go:558-563`: `localPath` ora include
  `file.info.ID` prima del `relPath`, quindi due basename uguali non
  collidono più.
- Il fix è in `d177b02c1`; il Producer live è ancora `73329a0e0`.
- DB: 4 job falliti con `source_range_out_of_bounds` su 3.333 s
  (`expected … <= 3333334, observed 0 + 3791666`).
- La cartella Drive contiene ancora i file troncati: il fix del codice non
  ripara i byte già pubblicati.

## 3. Causa

1. Il path locale era costruito dal solo basename (`relPath`), non dall'ID
   Drive.
2. Il download scriveva direttamente sul path finale: un errore o una
   sovrascrittura concorrente lasciava un file parziale che sembrava valido.
3. Il publish non verificava che size/SHA del file locale corrispondessero a
   quelli letti da Drive prima dell'upload.
4. Il metadata del clip veniva scritto dal container, non dallo stream video
   (ticket 04), quindi il troncamento non veniva rilevato.

## 4. Procedura completa

### Passo 1 — Path isolato e atomico

File: `cmd/admin/internal/drive/ingest_stock_folder.go`.

- Mantenere `file.info.ID` nel path (già fatto).
- Scaricare su `localPath + ".part-<random>"` nella **stessa directory**.
- Verificare size e SHA del file temporaneo; poi `os.Rename` sul path finale.
- In caso di errore, rimuovere il `.part-*`, mai il file finale.
- Aggiungere un lock per Drive ID (keyed mutex) contro lo stesso file
  richiesto due volte nello stesso processo.

Schema:

```go
tmp := localPath + ".part-" + randomSuffix()
defer os.Remove(tmp)
if err := ing.download(ctx, file.info.ID, tmp); err != nil { return err }
if err := verifySizeSHA(tmp, file.info.Size, file.info.SHA256); err != nil { return err }
if err := os.Rename(tmp, localPath); err != nil { return err }
```

### Passo 2 — Verifica prima del publish

Prima di `replaceInPlace`/upload:

- rileggere `GetFileMeta(id)` e confrontare `Size`;
- verificare `assemblyready.ProbeVideo` sul file locale;
- rifiutare il publish se il file è più corto del dichiarato o se PTS ≠ 0
  (ticket 01).

### Passo 3 — Riparare le 3 clip troncate

1. Inventario:

```bash
cd refactored
go run ./cmd/admin ingest-stock-folder --folder-id 1hqb3MCsWJxkm_HbWg6S7RKmsbtWtYCBQ --dry-run
```

2. Per ogni file troncato, riscaricare la sezione dalla sorgente originale
   (non ri-tagliare il file troncato).
3. Pubblicare con un **nuovo** SHA e un nuovo `drive_file_id` se il file
   esistente non può essere sostituito in modo atomico.
4. Marcare la riga vecchia come superseded:

```bash
go run ./cmd/admin reconcile-drive-identities --dry-run
go run ./cmd/admin reconcile-drive-identities --apply
```

5. Aggiornare i payload che citano il vecchio asset ID e rifare il preflight.

### Passo 4 — Test di regressione

- Due file con lo stesso basename, cartelle Drive diverse, ingest in
  parallelo → due path locali distinti e due SHA corretti.
- Download interrotto a metà → il file finale non esiste; il `.part` viene
  rimosso; il job fallisce con un errore tipizzato.
- File locale troncato → `verifySizeSHA` fallisce prima dell'upload.

## 5. Verifica

```bash
cd refactored
go test ./cmd/admin/internal/drive/ -run 'Ingest|LocalPath|Parallel' -count=1
go test ./internal/capabilities/assets/providers/stock/stockpipeline/... -count=1
```

Live:

```bash
go run ./cmd/admin ingest-stock-folder --folder-id <folder> --dry-run
# atteso: 0 collisioni, size/SHA coerenti per ogni file
```

## 6. Criteri di accettazione

- [ ] Due run parallele nella stessa cartella non producono collisioni.
- [ ] Nessun upload pubblica un file più corto del dichiarato.
- [ ] Le 3 clip troncate sono ripristinate e i job che le usano passano.
- [ ] Il dry-run non segnala size/SHA incoerenti.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Non cancellare i file Drive troncati prima di aver pubblicato il
  sostituto: servono come provenienza.
- Il rename atomico funziona solo sulla stessa filesystem: non usare
  `/tmp` diverso da `storage.temp_dir`.
- Un lock per Drive ID non copre due processi diversi: per il batch usare
  `VELOX_SERIALIZE_LONGFORM=1` o un lock esterno (ticket 09).
