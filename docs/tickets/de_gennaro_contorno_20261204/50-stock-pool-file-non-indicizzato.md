# Epilogo stock pool: il Master sceglie un file Drive non indicizzato e fallisce

**Status:** OPEN — mitigato nel payload con binding concreti; filtro del resolver da fare
**Priority:** P1 (blocca la pubblicazione del final job)
**Area:** Final job / stock pool / master asset bridge
**Observed:** 2026-12-04T20:30Z
**Job:** `job_1796415375126587576_d1e0a41e`
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`

## Errore

Il job ha completato script, voiceover e render (85%) ed è fallito in
`PUBLISHING_DOCUMENTS`:

```text
remote final job: remote job job_c602904879fe386d ended FAILED:
preparation task ...-source-discovery-... ended FAILED:
compiled_plan_asset_resolution_failed video.source.certify.v1:
resolve source: common asset resolver: assets[0].uri:
failed to download velox asset 1xQU-B3REu_iv8hQ8OzwsER4PiqvEO9CJ:
failed to download velox asset stockpool:1xQU-B3REu_iv8hQ8OzwsER4PiqvEO9CJ:
asset not found (source=master_asset_bridge)
```

Il file selezionato è
`yUlPGkr8NiE_main_02_part01_05m45-06m41.mp4`, presente nella cartella stock
De Gennaro `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` (492 entry) ma **senza una riga
asset nel catalogo**. Il `PlanStockPool` contratto con `selection: shuffle`
non ha un filtro "solo asset indicizzati": il Master ha scelto un file Drive
grezzo e `master_asset_bridge` non ha potuto risolverlo.

## Impatto

Il final job non può pubblicare. Lo stesso rischio vale per ogni cartella stock
che contenga file non ancora importati nel catalogo (archivi vecchi, copie
manuali, sottocartelle). La cartella De Gennaro contiene 492 entry; il file
scelto non aveva una riga asset nel catalogo.

## Perché non è stato intercettato prima

Il preflight controlla la lista clip e i riferimenti stock dichiarati, non
risolve i candidati del pool: il Master espande `stock_pool` solo al momento
del piano final job e fallisce in `PUBLISHING_DOCUMENTS` dopo l'85% del
render. Ticket 54.

## Correzione proposta

1. Nel resolver stock pool, filtrare i file Drive a quelli con un asset
   catalogo `ACTIVE/READY` (per `drive_file_id` o `asset_id`), oppure
   risolvere il Drive file direttamente via Drive API invece di passare da
   `master_asset_bridge`.
2. In alternativa, far fallire la selezione con un errore tipizzato prima
   dell'invio del final job, elencando i file non indicizzati, invece di
   scoprirlo in `PUBLISHING_DOCUMENTS` dopo il render.
3. Aggiungere un test del contratto: un pool con un file non indicizzato non
   deve entrare nel piano come `stockpool:<drive id>` non risolvibile.

## Mitigazione applicata

Il payload Saviano non usa più `stock_pool_slot`: le 18 parti dell'epilogo
sono legate a 18 clip **diverse e indicizzate** da 4 secondi della stessa
cartella De Gennaro (`stock-meta.json`), con `asset_id`, `name`,
`source: "drive"`, `start_ms: 0`, `end_ms: 4000`. Il binding usa **solo
`asset_id`**: il preflight rifiuta le fonti multiple (asset + `drive_link` +
`folder_id`); `stock-meta.json` conserva il `drive_link` per provenienza, ma
non entra nel binding. Il final job usa il percorso stock concreto, già
coperto da `final_job_stock_boundary_test.go`, e ogni parte ha un clip diverso
invece dell'unico loop precedente.

## Verifica

- Payload rigenerato con `python3 build_saviano.py`.
- `payloadlint -mode=compilation` → ok; preflight → `ok:true`, `clips:22`.
- Job v2 `job_1796416392025426393_5e7290f1`: SUCCEEDED, **36:02**,
  [Drive](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view).
  Le 18 scene epilogo mostrano 18 asset stock diversi (`yt_pR91...`,
  `yt_Qjvt...`, `yt_hgLY...`, `yt_h3DQ...`), tutti risolti dal catalogo.
  Il pool shuffle resta da correggere lato Master.
