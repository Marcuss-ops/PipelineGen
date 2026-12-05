# De Gennaro — nuove clip Saviano / Carofiglio / "verità incompiute" (2026-12-04)

Tre fonti YouTube nuove (nessun asset in catalogo prima del job), estratte con
`POST /api/clips/process` e pubblicate nella folder Drive De Gennaro
`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`.

## Fonti e segmenti

| Video | Titolo | Hook ≤15 s | Clip ≤60 s | Totale |
|---|---|---:|---:|---:|
| `xZBdMoRjtKs` | Che ruolo ha avuto De Gennaro nel Ponte sullo Stretto secondo le carte? (parte 3) | 7 | 14 | 21 |
| `-poVLlkTLZk` | Carofiglio sul caso De Gennaro: "Emergono zone di opacità. Non sappiamo cosa nascondessero" | 5 | 8 | 13 |
| `YoeiECE9uxA` | Gianni De Gennaro: le verità incompiute della Repubblica | 7 | 12 | 19 |
| **Totale** | | **19** | **34** | **53** |

Gli hook sono volutamente sovrapposti all'inizio delle clip lunghe: sono asset
distinti (finestra più corta, ID deterministico diverso) pensati per l'apertura
dei video. Nel catalogo il campo `name` mostra la `summary` (comportamento
esistente della pipeline di estrazione): gli hook si riconoscono dalla durata
14-15 s e dal fatto che la loro finestra è contenuta in una clip più lunga.

## Esito verificato

| Video | Job | Richieste | Processate | Fallite | Drive |
|---|---|---:|---:|---:|---:|
| `xZBdMoRjtKs` | `job_1796411585570447537_3ac980a9` | 21 | 21 | 0 | 21 |
| `-poVLlkTLZk` | `job_1796411585591950113_0f432da6` | 13 | 13 | 0 | 13 |
| `YoeiECE9uxA` | `job_1796411585605423087_6625b2ea` | 19 | 19 | 0 | 19 |
| **Totale** | | **53** | **53** | **0** | **53** |

Verifica sul catalogo (`GET /api/assets/operator/assets?search=<videoId>`):
53 asset, tutti `asset_state=READY`, `index_state=INDEXED`, `has_drive_file=true`,
`has_speech=true`. Nessun asset preesistente per le tre fonti, nessun duplicato.

## Adattamenti alla specifica

Due segmenti superavano il tetto dichiarato e sono stati accorciati di pochi
secondi, senza cambiare l'inizio:

- hook Carofiglio "Le zone di opacità evidenziate dal GIP": `01:49-02:05` (16 s)
  → `01:49-02:04` (15 s);
- clip Carofiglio "Le luci dell'antimafia e le ombre del G8 di Genova":
  `04:32-05:35` (63 s) → `04:32-05:32` (60 s).

## Traduzioni

`config.yaml` ha `media.multilingual.materialize_languages: [it, en]`: all'ingest
vengono materializzate solo queste due lingue, le altre si creano on demand per
un render localizzato. Verifica finale: **53/53 con track `it` e `en` READY**
(i job `asset.text.materialize` hanno finito di drenare alle 19:57). Le altre
lingue non sono mancanti: sono fuori dal fan-out di ingest per configurazione.

## File

- `build_payloads.py` — specifica compatta, validazione durate, build payload,
  submit con idempotency key e poll.
- `poll_jobs.py` — poll round-robin dei tre job, scrive `job.*.latest.json`,
  `results.*.json`, `poll.log` e `manifest.json`.
- `payload.<videoId>.json` — payload `POST /api/clips/process`.
- `submission.<videoId>.json` — ACK con il job ID.
- `job.<videoId>.latest.json` — snapshot finale del job.
- `results.<videoId>.json` — asset ID, path locale, SHA-256, riferimenti Drive.
- `manifest.json` — riepilogo aggregato.

## Riproduzione

```bash
cd refactored
scripts/with-velox-auth python3 ops/jobs/de_gennaro_ponte_20261204/build_payloads.py --build-only
scripts/with-velox-auth python3 ops/jobs/de_gennaro_ponte_20261204/build_payloads.py
```

Un rerun con le stesse idempotency key (`de-gennaro-ponte3-20261204-<videoId>-v1`)
salta i job già `SUCCEEDED` e non duplica gli asset.
