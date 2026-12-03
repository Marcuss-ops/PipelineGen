# Salvo Riina — Lo Sperone Podcast EP.17 (2026-12-03)

Estrazione clip da:

- **Video**: [Totò Riina, La Sua “Verità”, La Storia Del Capo Dei Capi con SALVO RIINA | Lo Sperone Podcast EP.17](https://www.youtube.com/watch?v=M-_6kuwXKZ4)
- **Video ID**: `M-_6kuwXKZ4` — durata 4686 s (78:06), upload 2025-09-18, canale Gioacchino Gargano / Lo Sperone Podcast.
- **Destinazione Drive**: `Salvo Riina` — folder `1IkHIBXh5sQIFF1z4SQs1_37-_v23xnCZ`, creata il 2026-12-03 sotto `Saggezza` (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`), accanto a `De Gennaro`.
- **Endpoint**: `POST /api/clips/process` (flusso canonico estrazione + upload + indicizzazione).

## Payload

Costruito da `run.py` (`--build-only` scrive `payload.json`):

- `strategy: verify`, `concurrency: 3`, `force_keyframes: true`, `keep_audio: true`,
  `write_summary: true`, `require_transcript_ready: true`.
- `destination: {folder_id: "1IkHIBXh5sQIFF1z4SQs1_37-_v23xnCZ", create_subfolder: false}`
  → tutti i clip atterrano direttamente nella cartella `Salvo Riina` (nessuna sottocartella per video).
- **23 segmenti**: 10 `hook` (15 s circa) + 13 `podcast` (45–60 s), tempi `MM:SS` come forniti
  dall'operatore, massimo `72:19` (4339 s) entro la durata del video.
- Ogni segmento porta `source_title`, `source_channel: "Lo Sperone Podcast"`,
  `summary` e `topics` (topic + keyword della `vector_description`, deduplicate).

## Esecuzione

```bash
cd refactored
scripts/with-velox-auth python3 ops/jobs/salvo_riina_20261203/run.py --build-only
scripts/with-velox-auth python3 ops/jobs/salvo_riina_20261203/run.py   # submit + poll + results
```

Job: `job_1796299728912675809_aeea856b` — idempotency key
`salvo-riina-20261203-M-_6kuwXKZ4-v1`.

## Esito

**23 richiesti, 23 processati, 0 falliti, 23 con file Drive.** 170.6 MB totali.

- File locali: `data/media/clips/general/yt_M-_6kuwXKZ4/` (23 MP4).
- Drive `Salvo Riina`: 23 file MP4 (verificato con `./bin/admin drive-ls --folder 1IkHIBXh5sQIFF1z4SQs1_37-_v23xnCZ`).
- Catalogo PostgreSQL `pipelinegen_media`: 23 asset `media_type='video'`, `lifecycle_state='ACTIVE'`,
  `index_state='INDEXED'`, `source='youtube'`, tutti creati il 2026-12-03.
- Ricerca ANN (`POST /api/media/search`, query "Salvo Riina valori paterni Ninetta Bagarella"):
  i nuovi clip compaiono nei primi risultati.

## Verifica

```bash
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -P pager=off -c \
"SELECT count(*) FILTER (WHERE index_state='INDEXED') AS indexed, count(*) AS total
   FROM media_assets
  WHERE media_type='video'
    AND (source_video_id='M-_6kuwXKZ4' OR source_url ILIKE '%M-_6kuwXKZ4%');"
```

Clip ID deterministici (`yt_<videoID>_<startSec>_<endSec>_v1`): rilanciare lo stesso payload
UPSERTa gli stessi asset invece di duplicarli.
