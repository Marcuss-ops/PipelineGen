# 02 — I `video_*` facts spariscono dal catalogo dopo il finalize stock

## Sintomo

Il job stock `job_1796983281291822737_4addc807` pubblica 90 clip. In catalogo
ogni asset ha i metadati di pubblicazione (`chunk_*`, `run_fingerprint`,
`timestamp_*`) ma **nessun** campo `video_*`:

```json
{
  "id": "planner:3030316537663739:3",
  "assembly_ready": false,
  "index_state": "INDEXED",
  "metadata": {
    "chunk_filename": "clip_070__0YQ9CHAxiO8.mp4",
    "chunk_drive_file_id": "1...",
    "run_fingerprint": "...",
    "source_provider": "youtube",
    "source_video_id": "0YQ9CHAxiO8"
    // mancano: video_extradata_sha256, video_first_packet_pts_time,
    //          video_first_packet_pts_known, video_gop_aligned, ...
  }
}
```

La conseguenza diretta è il preflight stock:

```
extradata_sha256 assente in catalogo
```

che diventa errore bloccante quando il clip è usato da `final_job`.

## Evidenza

1. Dopo il job, i 90 asset `planner:*` hanno `assembly_ready=false` e
   `index_health=STALE`.
2. Un `admin index-drive-clip --asset-id planner:...` scrive i facts
   (`video_first_packet_pts_time=0.021`, `_known=true`, extradata) e
   `assembly_ready` cambia in base al PTS.
3. Il metadata ricostruito dal solo reindex contiene i `video_*`, quindi il
   problema non è il probe: è **chi scrive la riga finale**.

## Causa radice

Ci sono due scrittori sulla stessa riga `media_assets`:

### Scrittore 1 — extract (con i facts)

`extract/step_extract_clips_assets.go:129` `applyStockAssetMetadata`:

```go
if certified {
    for key, value := range facts.Metadata() {
        a.Metadata[key] = value
    }
}
```

Questo asset viene committato da `commitPendingGroup` dopo l'upload
(`extract/step_extract_clips_publish.go:321`).

### Scrittore 2 — finalize (senza i facts)

`finalize/gates.go:158-176` costruisce il `chunkMeta` della spine write:

```go
chunkMeta := map[string]any{
    "asset_kind":          core.StockAssetKind,
    "semantic_role":       core.StockSemanticRole,
    "chunk_filename":      c.Filename,
    "chunk_drive_file_id": c.RemoteFileID,
    "run_fingerprint":     runFingerprint,
    // ... nessun campo video_*
}
```

Il `finalization.PublishedArtifact.ArtifactMetadata` porta solo questi campi.
Il commit finale usa l'upsert:

`internal/platform/postgres/media/committer.go:250`

```sql
metadata_json = excluded.metadata_json,
```

cioè **sostituisce** il JSON, non lo fonde. Il finalize gira dopo l'extract,
quindi i `video_*` del primo commit vengono cancellati dal secondo.

Il commento in `gates.go` dice che "i due commit devono concordare": oggi
concordano su tassonomia e folder, non sui facts.

## Impatto

- `assembly_ready` calcolato dal catalogo è sempre `false` (manca l'extradata),
  anche quando i byte sono perfetti.
- Preflight stock: errore `extradata_sha256 assente in catalogo` per ogni clip.
- Il repair via reindex è fragile: viene cancellato al successivo finalize/commit
  che non porta i facts.

## Fix completo

### Passo 1 — Trasportare i facts fino al finalize

1. In `core/finalizer_gates.go`, aggiungere a `ChunkState`:

   ```go
   // VideoFacts are the measured assembly-ready facts for the clip bytes
   // (video_extradata_sha256, video_first_packet_pts_*, ...). They travel
   // ClipPlan → extract commit → ChunkState → finalize spine write so the
   // second writer cannot erase what the first measured.
   VideoFacts map[string]string
   ```

2. In `extract/step_extract_clips_assets.go`, esporre i facts già calcolati:

   ```go
   func stockVideoFacts(a *asset.Asset) map[string]string {
       out := map[string]string{}
       for k, v := range a.Metadata {
           if strings.HasPrefix(k, "video_") {
               if s, ok := v.(string); ok { out[k] = s }
           }
       }
       return out
   }
   ```

   (I facts sono già in `a.Metadata` dopo `applyStockAssetMetadata`.)

3. In `extract/step_extract_clips_upload.go:163` `stockChunkState`, accettare
   `facts map[string]string` e impostare `VideoFacts: facts`; il chiamante ha
   l'asset (`task.clip`) e può passare `stockVideoFacts(task.clip)`.

4. In `finalize/gates.go`, prima di creare il `PublishedArtifact`:

   ```go
   for k, v := range c.VideoFacts {
       if strings.HasPrefix(k, "video_") {
           chunkMeta[k] = v
       }
   }
   ```

   Filtrare il prefisso evita che un campo arbitrario sovrascriva la tassonomia.

### Passo 2 — Difesa sull'upsert (opzionale ma raccomandata)

Sostituire il replace secco con un merge che preserva le chiavi non presenti:

```sql
metadata_json = (
  COALESCE(NULLIF(media_assets.metadata_json, ''), '{}')::jsonb
  || excluded.metadata_json::jsonb
)::text,
```

Attenzione: il merge conserva anche chiavi obsolete. Se si adotta, va aggiunta
una whitelist/cleanup delle chiavi (`indexed_content_hash`, `indexed_at`,
`embedding_*` restano legittime). La propagazione del passo 1 resta la fix
primaria; il merge è solo una cintura.

### Passo 3 — Test di regressione

Test di integrazione extract→finalize (o unit su `BuildFinalizationRequest`):

1. `ChunkState` con `VideoFacts{"video_extradata_sha256":"abc",
   "video_first_packet_pts_time":"0"}`.
2. Asserire che `PublishedArtifact.ArtifactMetadata` contenga entrambe le
   chiavi.
3. Committare extract e poi finalize sullo stesso asset e asserire che il
   metadata finale le contenga ancora e che `assembly_ready==true`.
4. Caso negativo: facts vuoti → il finalize non deve inventare chiavi.

## Backfill operativo (90 clip)

Il reindex in place ricostruisce i facts dai byte su Drive:

```bash
scripts/with-velox-media-env ./bin/admin index-drive-clip \
  --asset-id planner:<...>:<idx>
```

Questo va eseguito **dopo** l'eventuale normalizzazione (ticket 01) e va
ripetuto se un finalize successivo riscrive la riga senza facts.

Verifica per asset:

```bash
curl -sS -G "$BASE/api/assets/operator/assets/<id>" \
  -H "X-Velox-Admin-Token: $TOKEN" | jq \
  '.assembly_ready, .metadata.video_extradata_sha256'
```

## Rollback

Nessun dato distruttivo: il reindex sovrascrive solo i facts misurati. Per
tornare indietro basta rilanciare il commit precedente o ripristinare il
`metadata_json` dal backup (`ops/jobs/.../metadata_before.csv` se esiste).

## Prevenzione

- Il finalize non deve mai essere l'unico scrittore dei facts: o li trasporta,
  o l'upsert li preserva.
- Aggiungere al preflight stock un controllo esplicito su `video_extradata_sha256`
  e `assembly_ready` (oggi dipende dal solo metadata).
- Nel job result, includere i facts per clip così l'operatore può verificarli
  senza interrogare il catalogo.

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`. Il passaggio `ChunkState.VideoFacts` → finalize è implementato e coperto dai test. Completamento: (1) dopo push e deploy pulito, verificare che tutti i facts `video_*` sopravvivano nell'upsert finale; (2) interrogare catalogo sui 90 asset e contare `video_extradata_sha256`/PTS/duration presenti; (3) eseguire preflight con un clip stock e archiviare la risposta senza errori di facts mancanti. Se un campo manca, correggere il merge nel writer finale, non aggiungere un terzo writer né fare backfill alla cieca. Il deploy è attualmente bloccato dal gate globale, descritto in [RUN-20261211](RUN-20261211.md).
