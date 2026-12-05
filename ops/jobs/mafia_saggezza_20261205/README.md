# Mafia / Saggezza — ingest clip YouTube (2026-12-05)

**Destinazione:** `Clips/Saggezza/Mafia`
**Folder ID:** `1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99`
**Link:** https://drive.google.com/drive/folders/1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99

Ingest degli 8 video editoriali forniti (primo e secondo batch, interviste
mafia/Cosa Nostra), con hook da 15s e clip principali. Un video = un job
`youtube_clip.extract`, in sequenza, con verifica terminale prima del video
successivo.

## Risultato

| Video | Canale | Segmenti | Job | Esito |
|---|---|---:|---|---|
| `0hQRF2jXjOA` — Antonio Patti / Pink Floyd | Roberto Saviano Official | 13 (5 hook + 8 clip) | `job_1796455885418604919_0b4c2e3b` | 13/13, 0 failed |
| `qzVsTXQveN8` — Giovanni Brusca | Roberto Saviano Official | 18 (5 hook + 13 clip) | `job_1796456139891452753_20e4450f` | 18/18, 0 failed |
| `w83j2bzCZ0Q` — Salvo Riina / Di Matteo | Fanpage.it | 15 (5 hook + 10 clip) | `job_1796456865252369275_5b719742` | 15/15, 0 failed |
| `zFwhy16WEDg` — Carlo Taormina | iMiTV Italia | 19 (5 hook + 14 clip) | `job_1796457531000891050_43dafb4e` | 19/19, 0 failed |
| `XUDruCUOIP0` — Alfonso Sabella | Domani | 21 (5 hook + 16 clip) | `job_1796459584642095965_0bb0ceba` | 21/21, 0 failed |
| `xqUHX9QWUeI` — Roberto Scarpinato | ANTIMAFIADuemila TV | 19 (5 hook + 14 clip) | `job_1796460715220682557_cb570629` | 19/19, 0 failed |
| `mItO0UrNnSM` — Riina / Mutolo / Marchese | Gianfrancesco Coppo - Scena Criminis | 17 (5 hook + 12 clip) | `job_1796461530516346622_92b69284` | 17/17, 0 failed |
| `FL_tFDGVETE` — Mutolo / Di Matteo | Fanpage.it | 20 (5 hook + 15 clip) | `job_1796461973761945403_278c28b2` | 20/20, 0 failed |

**Totale:** 142 clip (40 hook + 102 principali), **1216.8 MiB** su Drive.
Tutti i 142 asset hanno `index_state=INDEXED`, `drive_file_id` e `drive_link`
valorizzati, nessun duplicato e nessun asset atteso mancante. Embedding:
`intfloat/multilingual-e5-base` (`media_embeddings`).

## Inventario Drive

Snapshot `ops/drive_inventory/latest/` aggiornato manualmente il
**2026-12-05T09:39:33Z** (durata 186s, `ok=true`, 0 errori di gruppo):

| Root | Cartelle | File | Dimensione |
|---|---:|---:|---:|
| Stock | 326 | 6081 | 17.5 GB |
| Clips | 974 | 4722 | 81.5 GB |

`Clips/Saggezza/Mafia` risulta con **142 file, 1.2 GB, 0 sottocartelle**.
Rispetto allo snapshot precedente: **+1 cartella, +142 file**, 0 rimossi,
0 file con dimensione cambiata. La voce è in `MAP.md` e i 142 file sono in
`clips.json` con ID e link Drive.

## File

| File | Ruolo |
|---|---|
| `build_payloads.py` | Primo batch: sorgente editoriale + generazione `spec.*` / `payload.*`; valida durate e timestamp |
| `build_payloads_batch2.py` | Secondo batch (4 video, 77 segmenti), stesso writer/destinazione |
| `payload.<video>.json` | Body canonico `POST /api/clips/process` |
| `spec.<video>.json` | Vista editoriale del payload (audit) |
| `run_queue.sh` | Probe `exists`, submit, poll `/api/jobs/{id}/full`, verifica, marker `verified.*` |
| `queue.log` | Poll e verifiche |
| `verified.<video>` | Job ID verificato (riavvio idempotente) |
| `drive-links.tsv` | 142 righe: asset ID, video, kind, intervallo, titolo, sintesi, Drive ID/link, `index_state` |

## Note operative

- **Cartella corretta prima dell'upload.** La prima creazione era finita in
  `Stock/Saggezza/Mafia` perché `12G4b051…` è la `Saggezza` dello Stock; la
  `Saggezza` sotto Clips è `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`. La folder vuota
  è stata spostata con `admin drive-mv` prima di inviare i job. In
  `Stock/Saggezza` non resta nessuna `Mafia`.
- Destinazione **piatta**: `destination.folder_id` esplicito e
  `create_subfolder=false`, quindi i 142 file stanno direttamente in `Mafia`,
  senza sottocartelle per video.
- `require_transcript_ready=false` e
  `require_all_languages_before_video=false`: le clip committano e si indicizzano
  anche se una trascrizione manca. In questo run nessun item è risultato
  `processed_but_text_missing`.
- Il gate durata del servizio è `jobs.youtube_max_segment_duration_seconds: 600`;
  il segmento più lungo è 99s (XUDruCUOIP0, 10:11-11:50).
- **Ricerca:** con query generiche il backend ibrido può far emergere clip
  Garlasco di altre categorie. Per il set Mafia usare
  `filters: {"source":"youtube","media_type":"video","category":"Saggezza"}`:
  con questo filtro i clip nuovi escono primi (Mazara, Aversa/Nuvoletta,
  Mutolo-Riina). L'indicizzazione è completa; è solo rumore cross-categoria.

## Verifica

```bash
cd refactored

# Job e conteggi
scripts/with-velox-auth bash -c '
  curl -sS "http://127.0.0.1:8000/api/jobs/job_1796457531000891050_43dafb4e/full" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq ".job.result.stats"
'

# Catalogo indicizzato (142 righe, tutte INDEXED; 0 missing/extra)
scripts/with-velox-auth bash -c '
  curl -sS "http://127.0.0.1:8000/api/media/clips/youtube/clips?limit=500" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
' | jq '[.clips[] | select(.id | test("^yt_(0hQRF2jXjOA|qzVsTXQveN8|w83j2bzCZ0Q|zFwhy16WEDg|XUDruCUOIP0|xqUHX9QWUeI|mItO0UrNnSM|FL_tFDGVETE)_"))] | {count:length, states:([.[].metadata.index_state] | unique)}'

# Drive
./bin/admin drive-ls --folder 1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99 --json | jq '.entries | length'
```

Riavvio: `ops/jobs/mafia_saggezza_20261205/run_queue.sh <video_id...>` riusa i
job ID e salta i video già marcati `verified.*`. Senza argomenti rifà il primo
batch (tutti già verificati, quindi non invia nulla).
