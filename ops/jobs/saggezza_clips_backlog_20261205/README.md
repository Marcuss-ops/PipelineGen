# Saggezza Clips — backlog storico (pre 2026-12-05)

**Cartella sorgente:** `Clips/Saggezza` — `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`
**Categoria asset:** `clips` · **Gruppo:** cartella di primo livello sotto `Saggezza`

## Cosa è stato indicizzato

I **368 video** presenti in `Clips/Saggezza` che non erano nel catalogo
(`media_assets` / `asset_locations`) e non facevano parte del batch del
2026-12-05 (630 clip). Sono i file caricati prima di oggi e mai registrati:

| Gruppo | Clip | Di cui hook | Indicizzate |
|---|---:|---:|---:|
| `de-gennaro` | 112 | 42 | 112 |
| `vannacci` | 93 | 31 | 93 |
| `paolux` | 88 | 0 | 88 |
| `garlasco` (Fabrizio Corona) | 40 | 13 | 40 |
| `gratteri` (clip De Gennaro, IT) | 35 | 0 | 35 |
| **Totale** | **368** | **86** | **368** |

- 368 file indicizzati con 0 fallimenti; dopo la deduplica: **355 asset
  `ACTIVE` + `INDEXED`** e 13 copie duplicate ritirate (`DELETED`).
  0 mancanti, 0 senza embedding, 0 senza location Drive, 0 durate nulle.
- 19,6 GB scaricati in `data/media/clips/saggezza/<gruppo>/<soggetto>/`.
- 9 file erano presenti in 2-3 cartelle (22 copie, 13 in più): vedi
  “Deduplica Drive” sotto.

## Provenienza dei metadati

Nessun titolo o riassunto è inventato. `build_backlog.py` usa, in ordine:

| Fonte | Clip | Come |
|---|---:|---|
| Catalogo | 76 | Il filename contiene l'asset id (`yt_<video>_<start>_<end>_v1` per Garlasco/Gratteri, `<video>_main_NN_partNN` per De Gennaro): nome e finestra vengono dall'asset esistente. |
| Slug del filename | 180 | Il clipfinder ha già salvato un titolo descrittivo nel nome (`..._v1_peggy-guggenheim-il-nonno-pittore...`); viene umanizzato. |
| Finestra + titolo YouTube | 112 | Solo De Gennaro: nessuno slug e nessun asset in catalogo. Titolo = titolo reale del video sorgente (oEmbed) + `Hook/Clip NN (mm:ss–mm:ss)`; descrizione = fonte e finestra. |

- Il titolo YouTube è recuperato via oEmbed e messo in cache in `oembed.json`.
- `metadata.metadata_source` su ogni asset dice quale fonte è stata usata
  (`catalog`, `filename_slug`, `filename_window`).
- **Limite noto:** per i 112 De Gennaro il titolo descrive la posizione nella
  fonte, non il contenuto editoriale. Se serve una sintesi vera, va aggiunta
  una trascrizione/descrizione (Whisper) o un indice editoriale come quello
  delle 630 clip.

## Risultato e verifica

```bash
cd refactored
python3 ops/jobs/saggezza_clips_backlog_20261205/verify_batch.py
# planned=368 active_planned=355 trashed_duplicates=13 found=368 missing=0
# not_active=0 not_indexed=0 no_embedding=0 no_drive_location=0 zero_duration=0
# index_states: {'INDEXED': 355, 'DELETED': 13}
```

`verify_batch.py` legge `trash-duplicates.tsv`: i 13 asset ritirati sono
conteggiati a parte e non entrano nei problemi.

Ricerca ANN di controllo (query «Peggy Guggenheim nonno pittore Modigliani»,
filtri `source=youtube, media_type=video, category=clips`) restituisce le clip
Paolux nuove ai primi posti: 0.869, 0.823, 0.809.

## Deduplica Drive (2026-12-05)

Le stesse clip localizzate erano state copiate in tre cartelle di compilazione
Gratteri. Per ogni file è stata tenuta **una sola copia**, quella in
`Gratteri/de_gennaro_esperti_reagiscono_20261128/it/` (cartella della fonte
`Jt2DzyqVTw0`, la più rappresentata).

- **13 copie cestinate** dal Drive con `admin delete-clip-by-drive-file`
  (cestino recuperabile, mai `--permanently`), che ritira anche l'asset dal
  catalogo e rimuove l'embedding: 13 `DELETED/DELETED`.
- Copie rimosse: 8 da `gianni_de_gennaro_morte_fatti_20261128/it`, 5 da
  `gratteri_nuove_clip_de_gennaro_20261128/it` (0 da quella tenuta).
- Verifica: nei tre `it/` **0 ID cestinati ancora listati**; le 9 copie tenute
  restano `ACTIVE/INDEXED`.
- Piano completo in `duplicates.tsv` (22 copie, ruolo keep/trash) e
  `trash-duplicates.tsv` (13 righe); log in `trash-duplicates.log`.

## File

| File | Ruolo |
|---|---|
| `build_backlog.py` | Confronto snapshot Drive ↔ catalogo, metadati, generazione manifest |
| `backlog.tsv` | 368 righe: Drive ID, path, gruppo, kind, finestra, titolo, fonte metadati, byte |
| `manifests/*.json` | 368 manifest `index-drive-clip` |
| `manifest-index.json` | Piano completo + conteggi + fonti metadati |
| `oembed.json` | Cache dei titoli YouTube usati per De Gennaro |
| `run_index.sh` | Runner idempotente, `JOBS=3` worker, marker `indexed/*.ok`, `fail.log` |
| `index.log`, `run-progress.log` | Log del run |
| `verify_batch.py` / `verify.json` | Verifica read-only su PostgreSQL |
| `build_drive_links.py` / `drive-links.tsv` | 368 righe con titolo, descrizione, link Drive, stato (`INDEXED` 355 / `DELETED` 13) |
| `plan_duplicates.py` / `duplicates.tsv` | Piano deduplica: 22 copie con ruolo keep/trash |
| `trash-duplicates.tsv` / `trash-duplicates.log` | 13 copie cestinate e log delle operazioni |
| `indexed/` | 368 marker di successo |

## Riavvio

```bash
cd refactored
set -a; . ./.env; set +a
JOBS=3 bash ops/jobs/saggezza_clips_backlog_20261205/run_index.sh   # salta i marker esistenti
python3 ops/jobs/saggezza_clips_backlog_20261205/verify_batch.py
python3 ops/jobs/saggezza_clips_backlog_20261205/build_drive_links.py
```

Per rigenerare i manifest dopo nuove clip: `build_backlog.py` (ricalcola il
backlog dallo snapshot `ops/drive_inventory/latest/clips.json`; va rigenerato
prima lo snapshot se il Drive è cambiato).
