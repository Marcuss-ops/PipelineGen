# Garlasco — prima onda nuovi video (21/12, 19:25–19:55Z)

## Scope

Dopo la chiusura dei canary, la discovery con
`youtube_search_videos.py --query garlasco --sort date --limit 40
--candidate-limit 160 --exclude-known` ha trovato 40 video non presenti nei
manifest né nel catalogo (12 noti da manifest, 2 dal catalogo, 3 duplicati,
2 scartati per metadati). L'utente ha scelto la **prima onda: 20 video con
durata ≤ 1200 s**; i 12 video >1h e gli altri 8 restano per la seconda onda.
Manifest completo in `sources-all-40.json`, selezione in `sources.json`.

## Pipeline

- Trascrizioni: 20/20 originali, 0 tradotte, 0 falliti (19 `it`, 1 `en`
  originale per `Mbc4ll5FZoQ`). Audit `audit_transcripts.py` pulito.
- Editorial: `gen.py` (stessa regola del batch precedente: clip/hook/micro ≤14 s,
  ancoraggio alle cue reali, coppie start/end distinte).
- Payload: 20 file, **158 segmenti**. 15 con copertura OK; 5 con
  `--allow-low-coverage --override-reason` perché video <120 s con un solo
  bucket (`8frlyAVNQoY`, `CJdZAsdxTVo`, `Ux1GMIsF-Fo`, `_KE11xuGyiA`,
  `i7JuMHA7Gvs`). `clips_payload_builder.py --validate-job`: 0 violazioni.
- Gate destinazione: `validate-clips-destination.sh --root
  1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp` → OK (catena Rap A).
- Submit: 20× HTTP 200 con prefisso idempotenza
  `garlasco-wave1-20261221-*`; job IDs in `jobs.json`.
- Wait: `clips_wait.py` → **20/20 SUCCEEDED** in 828 s, 0 fail/cancel.

## Riparazione post-consegna

Il primo `clips_verify` aveva 157/158 receipt copyright mancanti e, dopo la
prima riparazione, 20 cartelle non più cercabili. Cause:

1. doppio commit degli stessi clip durante i deferral di delivery: il secondo
   commit ha sovrascritto `copyright_receipt` e i campi cartella;
2. `apply-asset-metadata-batch` scrive il ricevuta come **stringa JSON**, non
   come oggetto, e lascia vuoti `folder_id`/`folder_path`.

Riparazione canonica:

- `copyright-receipt-repair.json` + patch strutturata via
  `PostgresMediaCommitter.PatchAssetTx` (157 receipt come oggetto, con
  `output_sha256 = content_hash`);
- `folder-restore.json` con i leaf folder ID reali letti dai job result,
  sempre via `PatchAssetTx`;
- `bin/folderhierarchy -apply` con i 20 job expectations → 1.877 edge,
  subtree Garlasco 66 folder.

## Verifica finale

`clips_verify.py --job-dir ops/jobs/garlasco_new_20261221_late --drive`:

- **20/20 job, 158 segmenti, 0 issue**;
- Drive: upload terminali per ogni clip, cartella per video;
- Indice: `INDEXED` per tutti, `assembly_ready` certificato;
- Copyright: 158/158 `verified` (`copyright.v1`, zoom 5, mirror, old TV audio,
  SHA allineato al content hash).

`verify-result.json` contiene il report completo.
