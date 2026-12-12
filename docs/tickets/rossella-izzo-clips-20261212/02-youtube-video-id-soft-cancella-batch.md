# 02 — `youtube_video_id` nel manifest fa soft-cancellare il batch dal dedupe sweeper

**Data:** 2026-12-12
**Priorità:** P0 (33 clip su 43 soft-cancellate dopo un index riuscito)
**Osservato durante:** primo index delle 43 clip editoriali (`0pcjzDyJ42s`, `bQWMeFg_LU8`, `-P9WAvksMig`)
**Area:** `internal/platform/postgres/media/youtube_clip_lister.go`,
`internal/app/modules/lifecycle/lifecycle_sweepers.go`,
`cmd/admin/internal/drive/index_drive_clip.go`, `cmd/admin/internal/drive/rehydrate_clip.go`
**Stato:** FIXED nel codice (2026-12-12) — predicato finestra in `duplicateYouTubeIDGroupsQuery` + guardia in `DuplicateAssetIDsByYouTubeID`; test in `folder_path_update_test.go`. Prova live `soft_deleted=0` da raccogliere al prossimo sweep.

---

## 1. Cosa è successo

Il primo index ha scritto 43 righe `ACTIVE` + `INDEXED`. Pochi minuti dopo, il log del
servizio riportava:

```text
clip dedup sweep completed  soft_deleted=33
```

Sul catalogo restavano 10 clip, tutte le altre `DELETED`. Il run successivo, con lo stesso
payload, falliva con:

```text
duplicate key value violates unique constraint "ux_media_assets_youtube_clip_identity"
```

## 2. Causa

Il sweeper raggruppa per **identità di clip** `(youtube_video_id, start_ms, end_ms)`
(`lifecycle_sweepers.go`, `runDedupSweep`; commento in testa alla funzione) e tiene la riga
più recente di ogni gruppo (`DuplicateAssetIDsByYouTubeID`, ordinamento newest-first).

Il punto debole è cosa finisce nel gruppo quando la finestra **non è nota**. La query
(`youtube_clip_lister.go`, `DuplicateYouTubeIDGroups`):

```sql
SELECT (NULLIF(metadata_json,'')::jsonb)->>'youtube_video_id' AS vid,
       COALESCE(start_ms, 0), COALESCE(end_ms, 0), COUNT(*) AS n
FROM media_assets
WHERE lifecycle_state <> 'DELETED'
  AND (NULLIF(metadata_json,'')::jsonb)->>'youtube_video_id' IS NOT NULL
  AND (NULLIF(metadata_json,'')::jsonb)->>'youtube_video_id' <> ''
GROUP BY 1, 2, 3
HAVING COUNT(*) > 1
```

Le righe create da `index-drive-clip` hanno `start_ms = 0` e `end_ms = 0`: la finestra è
dichiarata **solo** nei metadati editoriali (`clip_start`/`clip_end` in `mm:ss`), non nelle
colonne. Con `COALESCE(...,0)` **tutte le clip dello stesso video collassano in un unico
gruppo** `(vid, 0, 0)`: il sweeper ne tiene una e ritira le altre. Da qui 33 cancellazioni
(le 43 clip appartengono a 3 video).

Contribuisce il fatto che `rehydrate_clip.go` scrive `youtube_video_id` **e**
`start_ms`/`end_ms` (`buildRehydrateCommitRequest`), mentre `index-drive-clip` scrive
`youtube_video_id` (dal manifest) ma non le colonne della finestra: due percorsi, due
contratti diversi per la stessa identità.

Verificato sul catalogo live il 2026-12-12 (le 66 righe del batch, filtrate per
`metadata.drive_folder`):

```text
n   zero_start   has_ytid
66      66           0
```

Tutte le righe hanno la finestra a zero; nessuna porta più `youtube_video_id` nei metadati
(i manifest ricostruiti usano `source_video_ref`), ed è per questo che il run successivo
non ha più subito cancellazioni. Il difetto resta nel codice: chi rimette quel campo nei
metadati perde il batch.

## 3. Impatto

- Cancellazione silenziosa di asset appena indicizzati, con embedding e `folder_path` già
  pagati (tempo + chiamate al servizio di embedding).
- Il re-index successivo va in errore di vincolo unico, perché il soft-delete non libera
  l'indice `ux_media_assets_youtube_clip_identity`.
- Chiunque indicizzi «molte clip di un video» con quel campo nei metadati perde il batch.

## 4. Fix

### 4.1 Regola d'identità: nessuna finestra ⇒ nessun duplicato

In `internal/platform/postgres/media/youtube_clip_lister.go`, in **entrambe** le query
(`DuplicateYouTubeIDGroups` e `DuplicateAssetIDsByYouTubeID`) aggiungere il predicato:

```sql
AND COALESCE(start_ms, 0) > 0
AND COALESCE(end_ms, 0) > COALESCE(start_ms, 0)
```

Motivazione da scrivere nel commento: una clip **senza finestra** non è dimostrabile
duplicata — due asset dello stesso video senza `start_ms`/`end_ms` possono essere due
tagli diversi. Meglio non ritirare nulla che ritirare il batch.

### 4.2 `index-drive-clip` scrive la finestra nelle colonne

In `cmd/admin/internal/drive/index_drive_clip.go`, dopo il caricamento di `clip`, se il
manifest dichiara una finestra (`metadata.clip_start`/`clip_end` in `mm:ss`, oppure
`start_s`/`end_s`) valorizzare le colonne:

```go
if start, end, ok := manifestWindow(manifest); ok {
    clip.SetWindow(start, end) // start_ms/end_ms: colonne, non metadati
}
```

(`asset.Asset` ha già `StartMs()`/`EndMs()`; il punto è scriverle nella riga, non solo in
`metadata_json`.) In questo modo i duplicati veri — stessa clip ri-tagliata — continuano a
essere scoperti dal sweeper.

### 4.3 Il manifest editoriale non porta l'identità YouTube

`index-drive-clip` deve **rifiutare** `metadata.youtube_video_id` quando
`category == "clips"` e la finestra non è dichiarata, con un errore che nomina
l'alternativa:

```text
manifest metadata must not carry youtube_video_id: use source_video_ref (youtube:<id>)
unless clip_start/clip_end are declared, because the dedup sweeper groups on
(youtube_video_id, start_ms, end_ms)
```

Aggiornare `refactored/docs/operations/import-external-clip-manifest.md` con la regola.

### 4.4 Ripristino dei 33 asset cancellati

Non serve ri-tagliare: i file sono nel CAS e su Drive.

```bash
IDS=$(cut -f2 refactored/ops/jobs/rossella_izzo_clips_20261212/uploaded.tsv | paste -sd, -)
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -c \
  "UPDATE media_assets SET lifecycle_state='ACTIVE' WHERE id = ANY(string_to_array('$IDS',',')) AND lifecycle_state='DELETED';"
```

poi `folder-path-backfill` sullo stesso set e verifica degli embedding (i 43 li hanno già).
Se il fix 4.1 è in HEAD prima del ripristino, il sweeper non li ricancella.

## 5. Verifica / criteri di accettazione

- [ ] Test unitario su `DuplicateYouTubeIDGroups` (pin live-PG già esistente,
      `TestMediaDuplicateGroupReader_MatchesLegacySQLiteSemantics`): 3 asset con stesso
      `youtube_video_id` e `start_ms=0` → **0 gruppi**; 2 asset con stessa finestra
      `12000..30000` → **1 gruppo**.
- [ ] `index-drive-clip` su un manifest con `source_video_ref` e `clip_start`/`clip_end`
      produce una riga con `start_ms`/`end_ms` valorizzati.
- [ ] Sweep dopo un index di 10 clip dello stesso video: `soft_deleted=0`.
- [ ] `ux_media_assets_youtube_clip_identity` non viene più violato su un batch nuovo.
