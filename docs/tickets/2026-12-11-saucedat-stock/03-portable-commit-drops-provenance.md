# 03 — Il commit portabile azzera `source_provider` / `source_video_id` / `start_ms` / `end_ms`

## Sintomo

Dopo un reindex in place (`admin index-drive-clip --asset-id ...`) o un commit
che passa dal dispatcher outbox, gli asset YouTube/stock perdono le colonne di
provenienza:

- `media_assets.source_provider` → vuoto
- `media_assets.source_video_id` → vuoto
- `media_assets.start_ms` / `end_ms` → `0`
- `source_url` resta nel `metadata_json`, ma non nella colonna omonima

Nel repair del 2026-12-11 sono state ripristinate 108 righe con un UPDATE
mirato; il problema si è ripresentato sui clip riparati con
`index-drive-clip`.

## Evidenza

Prima del reindex:

```
source_provider=youtube  source_video_id=0YQ9CHAxiO8  start_ms=... end_ms=...
```

Dopo `index-drive-clip --asset-id planner:3030316537663739:3`:

```
source_provider=""  source_video_id=""  start_ms=0  end_ms=0
```

Il `metadata_json` conserva `source_provider`/`source_video_id` perché sono in
`Metadata.Extra`, ma le colonne no.

## Causa radice

`internal/platform/sqlite/outbox/dispatcher_index.go:133`

```go
return persistence.CommitRequest{
    AssetID: clip.ID, Source: string(clip.Source), Name: name, Filename: filename,
    // ...
    SourceURL: clip.SourceURL, Title: name,
    Metadata: persistence.TypedMetadata{Extra: clip.Metadata}, Locations: locations,
    Taxonomy: taxonomy, IndexPriority: indexPriority,
    EmitIndexEvent: emitIndexEvent,
}
```

`CommitRequest` ha campi tipizzati separati per la provenienza
(`persistence/committer.go:100-125`):

```go
SourceProvider string // → media_assets.source_provider
SourceVideoID  string // → media_assets.source_video_id
PolicyVersion  string // → media_assets.policy_version
StartMs        int64  // → media_assets.start_ms
EndMs          int64  // → media_assets.end_ms
```

Qui restano a zero. `Metadata.Extra` viene serializzato nel JSON, ma il
committer popola le colonne dai campi tipizzati: quindi l'upsert scrive
`NULL`/`0` e cancella i valori precedenti.

Nota: `Source` (la famiglia `youtube`/`stock`) è impostato, ma è un campo
diverso da `source_provider`; non basta.

## Impatto

- Ricerche e preflight che filtrano per `source_id`/`source_provider`
  restituiscono 0 risultati o classificano il clip come "senza provenienza".
- `start_ms`/`end_ms` a zero rompono i controlli di sovrapposizione e la
  ricostruzione della finestra sorgente.
- Audit: non si può più risalire al video YouTube dal catalogo.
- Il bug colpisce **qualsiasi** reindex/repair, non solo lo stock: è nel
  dispatcher condiviso.

## Fix completo

### Passo 1 — Popolare i campi tipizzati nel builder

In `buildPortableCommitRequest`, prima del `return`:

```go
sourceProvider := clip.GetMetadataString("source_provider")
if sourceProvider == "" && clip.Source != "" {
    sourceProvider = string(clip.Source)
}
sourceVideoID := clip.GetMetadataString("source_video_id")
policyVersion := clip.GetMetadataString("policy_version")

var startMs, endMs int64
if v, ok := clip.Metadata["start_sec"]; ok {
    if f, ok := toFloat64(v); ok { startMs = int64(math.Round(f * 1000)) }
}
if v, ok := clip.Metadata["end_sec"]; ok {
    if f, ok := toFloat64(v); ok { endMs = int64(math.Round(f * 1000)) }
}
sourceURL := clip.SourceURL
if sourceURL == "" {
    sourceURL = clip.GetMetadataString("source_url")
}
```

e nel literal:

```go
SourceProvider: sourceProvider,
SourceVideoID:  sourceVideoID,
PolicyVersion:  policyVersion,
StartMs:        startMs,
EndMs:          endMs,
SourceURL:      sourceURL,
```

`toFloat64` deve accettare `float64`, `int`, `json.Number` e stringa numerica:
il metadata arriva da JSON, quindi i tipi non sono garantiti.

### Passo 2 — Allineare `index-drive-clip`

Verificare che il percorso admin costruisca l'asset con `clip.Source`,
`clip.Metadata["source_provider"]`, `source_video_id`, `start_sec`, `end_sec`
prima di chiamare `WriteAndEnqueue`. Se il reindex legge la riga esistente e
copia solo hash/facts, i campi ci sono già; se li ricostruisce da zero, vanno
ripristinati dal metadata letto.

### Passo 3 — Test di round-trip

In `dispatcher_index_test.go`:

1. Asset con `Source="youtube"`,
   `Metadata{"source_provider":"youtube","source_video_id":"abc",
   "start_sec":float64(12.5),"end_sec":float64(17.5)}`.
2. `buildPortableCommitRequest` → asserire `SourceProvider`, `SourceVideoID`,
   `StartMs=12500`, `EndMs=17500`.
3. Commit su un DB di test → rileggere le colonne e verificare che non siano
   state azzerate.
4. Caso senza metadata → i campi restano zero (nessuna invenzione).

## Backfill dati

```sql
UPDATE media_assets
SET source_provider = NULLIF(metadata_json::jsonb->>'source_provider', ''),
    source_video_id = NULLIF(metadata_json::jsonb->>'source_video_id', ''),
    source_url      = COALESCE(NULLIF(source_url, ''),
                               NULLIF(metadata_json::jsonb->>'source_url', '')),
    start_ms = COALESCE(round((NULLIF(metadata_json::jsonb->>'start_sec',''))::numeric * 1000)::bigint, start_ms),
    end_ms   = COALESCE(round((NULLIF(metadata_json::jsonb->>'end_sec',''))::numeric * 1000)::bigint, end_ms)
WHERE metadata_json IS NOT NULL
  AND metadata_json LIKE '%"source_video_id"%';
```

`metadata_json` è `TEXT`: il cast `::jsonb` è obbligatorio. Eseguire prima una
`SELECT` di conteggio e un backup della tabella.

## Verifica

```sql
SELECT id, source_provider, source_video_id, start_ms, end_ms
FROM media_assets
WHERE id LIKE 'planner:%'
ORDER BY id
LIMIT 10;
```

Tutti i 90 clip stock devono avere `source_provider='youtube'`,
`source_video_id` valorizzato e `end_ms - start_ms = 5000` (salvo clip
dell'ultimo segmento).

## Prevenzione

- Il builder portabile è l'unico punto che traduce `asset.Asset` → `CommitRequest`:
  ogni campo tipizzato nuovo va aggiunto qui e coperto da test.
- Aggiungere un test di contratto che confronti le colonne attese con
  `TypedMetadata` per un asset di esempio (source + timing).

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`; round-trip dei campi tipizzati coperto. Dopo push/deploy pulito: (1) leggere i 90 record stock nel catalogo canonico e verificare `source_provider=youtube`, `source_video_id`, URL e intervallo `start_ms/end_ms`; (2) eseguire un reindex in-place su un asset campione; (3) confrontare i campi prima/dopo e accertare che l'ID canonico non duplichi il record. Backfill solo per record che falliscono la verifica. Il gate impedisce per ora push e rollout; dettagli in [RUN-20261211](RUN-20261211.md).
