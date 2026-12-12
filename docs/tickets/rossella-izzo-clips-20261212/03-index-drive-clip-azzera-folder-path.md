# 03 — `index-drive-clip` azzera `folder_path` a ogni re-index

**Data:** 2026-12-12
**Priorità:** P1 (la cartella editoriale sparisce dal catalogo a ogni re-index)
**Osservato durante:** re-index delle clip dopo un fix di metadati
**Area:** `cmd/admin/internal/drive/index_drive_clip.go`,
`internal/platform/postgres/media/mutations.go`,
`cmd/admin/internal/backfill/backfill_clip_folder_path.go`
**Stato:** FIXED nel codice (2026-12-12) — update conservativo `COALESCE(NULLIF(...))` + `ClearMediaAssetFolderPath` esplicito; test in `folder_path_update_test.go`. Re-index live di 1 clip da verificare.

---

## 1. Cosa è successo

Dopo `index-drive-clip` su 43 clip già indicizzate con
`folder_path = "Clips/Saggezza/Rossella Izzo"`, la query:

```sql
SELECT count(*) FROM media_assets WHERE folder_path = 'Clips/Saggezza/Rossella Izzo';
-- 0
```

Tutte le righe avevano `folder_path = ''` e `folder_id = ''`. Il valore tornava solo
rilanciando `admin folder-path-backfill --asset-ids ... --folder-path ...` dopo ogni
re-index. Con 66 clip il backfill è un passaggio obbligato a mano: dimenticarlo svuota la
vista per cartella.

## 2. Causa

Due fatti che si sommano:

1. **Il manifest non può scrivere `folder_path`.** In `index_drive_clip.go` la lista
   `reservedAssetMetadataKeys` contiene `folder_id`, `folder_path`, `parent_folder_id`:
   i metadati del manifest su queste chiavi vengono scartati con un warning
   («manifest metadata key is reserved by the ingest»). Corretto come principio — la
   cartella è un fatto misurato, non editoriale — ma significa che l'index non ha **alcuna**
   sorgente per quella colonna.
2. **L'update sovrascrive con il valore della struttura in memoria.** Il commit passa da
   `internal/platform/postgres/media/mutations.go` (`folder path update`,
   `UPDATE media_assets SET folder_id = $1, folder_path = $2 ...`). Se l'asset caricato
   dal percorso dell'indexer non ha `folder_path` popolato (proiezione del reader che non
   la seleziona), il valore scritto è `''`: non è un "non toccare", è un azzeramento.

## 3. Impatto

- Perdita della dimensione `folder_path`, che per `category=clips` è l'**unica** vista di
  gruppo: `group_name` resta vuoto per le clip (verificato in DB), quindi la cartella è
  l'unico modo di elencare un batch.
- Ogni re-index (fix di titolo, tag, descrizione) richiede un backfill manuale: due comandi
  invece di uno, e il secondo è facile da dimenticare.

## 4. Fix

### 4.1 L'update non azzera per omissione

In `internal/platform/postgres/media/mutations.go`, la query `folder path update` diventa
conservativa:

```sql
UPDATE media_assets
   SET folder_id   = COALESCE(NULLIF($1, ''), folder_id),
       folder_path = COALESCE(NULLIF($2, ''), folder_path),
       updated_at  = $3,
       updated_at_ts = NULLIF($3, '')::timestamptz
 WHERE id = $4
```

Con un flag esplicito (`ClearFolder bool` nel patch) per l'unico caso in cui svuotare è
voluto — la cancellazione della cartella su Drive: lì passerà `""` **e** il flag, e la
query userà i parametri così come sono.

### 4.2 L'indexer conserva la cartella letta

In `index_drive_clip.go`, prima di riscrivere l'asset:

```go
folderID, folderPath := clip.FolderID(), clip.FolderPath()
// ... commit ...
if folderID == "" && folderPath == "" && manifest.DriveFolder != "" {
    // riga nuova: la cartella dichiarata dal manifest è l'unica sorgente
    clip.SetFolder("", manifest.DriveFolder)
}
```

`manifest.DriveFolder` (campo già presente nei manifest del batch come
`metadata.drive_folder`) resta **editoriale** e non riservato: è la dichiarazione
«questo file vive in questa cartella», che l'ingest verifica con `drive-ls` prima di
scriverla (se la cartella non esiste, warning e nessuna scrittura).

### 4.3 Alternativa minima (se 4.1 è troppo invasivo)

Chiamare il backfill **dentro** `index-drive-clip`, subito dopo `EnqueueAndIndex`, quando
il manifest dichiara `drive_folder`: un solo comando, stesso effetto. Meno pulito (due
scritture), ma chiude il buco operativo in poche righe.

## 5. Verifica / criteri di accettazione

- [ ] Test in `cmd/admin/internal/drive` che indicizza, imposta `folder_path` via backfill,
      **re-indicizza** lo stesso manifest e verifica che `folder_path` sia invariato
      (estendere `list_drive_folder_test.go`, che già asserisce righe per `folder_path`).
- [ ] Test in `internal/platform/postgres/media` sul patch senza `ClearFolder`: valore
      vuoto in ingresso → colonna invariata; `ClearFolder=true` → colonna svuotata.
- [ ] Live: re-index di 1 clip di `rossella-izzo` senza backfill →
      `SELECT folder_path ...` restituisce ancora `Clips/Saggezza/Rossella Izzo`.
- [ ] `folder-path-backfill` resta disponibile per i batch storici, ma il README della job
      non lo elenca più come passaggio obbligatorio.
