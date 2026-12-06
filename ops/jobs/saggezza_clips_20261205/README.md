# Saggezza Clips — ingest nuove clip Drive (2026-12-05)

**Cartella sorgente:** `Clips/Saggezza` — `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`
**Link:** https://drive.google.com/drive/u/1/folders/1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4
**Categoria asset:** `clips` (gruppo = cartella di primo livello, es. `gigi-d-alessio-e-anna-tatangelo`)

## Analisi

Il confronto è stato fatto tra la scansione live del Drive
(`admin drive-ls --recursive`, 173 cartelle / 2341 file) e il catalogo
PostgreSQL `media_assets`:

- file video già registrati (per `drive_file_id` o `asset_locations` Drive): esclusi;
- file video **non** nel catalogo, con `createdTime` odierno: **630**, tutti
  `clip_NN.mp4` in 31 cartelle soggetto;
- restano 368 video non registrati ma **precedenti** a oggi (28/11: 35,
  25/11: 112, 17/10: 40, 14/10: 93, 11/10: 88): backlog storico, fuori da
  questo batch.

Ogni cartella soggetto contiene un `indice_clip.txt` con i metadati editoriali
reali (TITOLO, ARGOMENTO, VECTOR DESCRIPTION, SINTESI e finestra della clip).
`build_manifests.py` li scarica una volta in `indice/` e genera un manifest
`index-drive-clip` per clip: **nessun titolo o riassunto è inventato**
(630 manifest, 0 senza metadati).

## Risultato

| Gruppo | Clip | Indicizzate |
|---|---:|---:|
| `gigi-d-alessio-e-anna-tatangelo` (21 soggetti) | 447 | 447 |
| `belen-rodriguez-e-stefano-de-martino` | 35 | 35 |
| `albano-romina-power` | 30 | 30 |
| `flavia-vento` | 21 | 21 |
| `sonia-bruganelli` | 19 | 19 |
| `christian-vieri-ed-elisabetta-canalis` | 16 | 16 |
| `mara-venier` | 16 | 16 |
| `raoul-bova-e-rocio-munoz-morales` | 16 | 16 |
| `ilary-blasi` | 15 | 15 |
| `clerici` | 15 | 15 |
| **Totale** | **630** | **630** |

- 630/630 `ACTIVE` + `INDEXED`, 0 fallimenti, 0 clip mancanti,
  0 senza embedding, 0 senza location Drive (`verify.json`).
- Embedding `text` `intfloat/multilingual-e5-base` (768 dim) su tutte.
- 10.28 GB scaricati in `data/media/clips/saggezza/<gruppo>/<soggetto>/`.
- Ricerca ANN verificata: query «Stefania Nobile scorpione» con
  `filters: {source: youtube, media_type: video, category: "clips"}` restituisce
  le clip nuove ai primi posti (0.859). Senza il filtro `category`, clip di
  altre categorie possono scavalcarle: è rumore cross-categoria, non un
  problema di indicizzazione.

## Pulizia cartella Drive

Su richiesta, le trascrizioni e i JSON della cartella sono stati spostati nel
**cestino Drive** (recuperabili), non cancellati definitivamente:

- **100 file**: 79 `.json` (`trascrizione.json`, `hook_index.json`,
  `hook_picks.json`, `clips.json`, report/audit) + 21 `.srt`.
- Elenco esatto in `trashed-sidecars.tsv`, log in `trash-sidecars.log`
  (`Drive cleanup complete: trashed=100`).
- I `clip_NN.mp4` e gli `indice_clip.txt` sono rimasti al loro posto.

## File

| File | Ruolo |
|---|---|
| `drive-listing-20261205.json` | Snapshot live `drive-ls --recursive --json` della cartella Saggezza |
| `new-clips-20261205.tsv` | 630 clip nuove: Drive ID, path, byte, `createdTime` |
| `build_manifests.py` | Genera i manifest dai `indice_clip.txt` |
| `manifests/*.json` | 630 manifest `index-drive-clip` |
| `manifest-index.json` | Piano per clip + conteggi + eventuali metadati mancanti |
| `run_index.sh` | Loop sequenziale idempotente (marker `indexed/*.ok`, `fail.log`) |
| `index.log`, `run-progress.log` | Log del run |
| `verify_batch.py` / `verify.json` | Verifica read-only su PostgreSQL |
| `build_drive_links.py` / `drive-links.tsv` | 630 righe: asset, soggetto, finestra, titolo, sintesi, Drive ID/link, `index_state` |
| `trashed-sidecars.tsv` / `trash-sidecars.log` | File spostati nel cestino |
| `indice/` | Cache locale degli `indice_clip.txt` usati per i manifest |

## Riavvio e verifica

```bash
cd refactored
set -a; . ./.env; set +a

# Riavvio (riusa i marker: salta le clip già indicizzate)
bash ops/jobs/saggezza_clips_20261205/run_index.sh

# Verifica catalogo (read-only)
python3 ops/jobs/saggezza_clips_20261205/verify_batch.py
python3 ops/jobs/saggezza_clips_20261205/build_drive_links.py
```

I file in `indexed/` sono marker di successo: per rifare una clip basta
rimuovere il marker corrispondente. `index-drive-clip` è idempotente su
`asset_id = drive_file_id`.

## Chiusura

**Stato: CHIUSO** — 2026-12-05T17:48:35Z (`done.marker`: `done 630/630`).

- 630 marker in `indexed/`, `fail.log` vuoto, nessun processo residuo.
- Verifica finale (`verify.json`): 630/630 `ACTIVE` + `INDEXED`, 0 mancanti,
  0 senza embedding, 0 senza location Drive.
- Pulizia Drive completata: 100 file secondari nel cestino, clip e
  `indice_clip.txt` intatti.
- Non richiesto e non fatto: commit git (la cartella del job è untracked),
  trascrizioni Whisper.
- Backlog storico di 368 video: completato a parte in
  `ops/jobs/saggezza_clips_backlog_20261205/` (368/368 `INDEXED`).
- Snapshot `ops/drive_inventory/latest/` rigenerato dopo le pulizie:
  **2026-12-05T19:56:06Z**, `ok=true`, 119s. Clips 1031 cartelle / 5343 file /
  91.1 GB (−13 copie duplicate cestinate dal backlog); `Clips/Saggezza`
  contiene solo `.mp4`, `.txt` e 1 `.py` (0 JSON/SRT). Le 630 clip + le 355
  attive del backlog sono in `clips.json`.

Per riaprire il job: rimuovere `done.marker`, eventualmente i marker delle
clip da rifare, e rilanciare `run_index.sh`; poi `verify_batch.py`.
