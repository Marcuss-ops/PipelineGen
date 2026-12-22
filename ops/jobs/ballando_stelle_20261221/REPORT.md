# Ballando con le stelle — chiusura batch `clips.process` (21/12)

## Scope

15 video YouTube (`@rai`/RaiNews, tema Ballando con le stelle) processati il
21/12 con `clips.process`. Job e payload in `jobs.json` / `payloads/`;
**122 segmenti unici** consegnati (237 `result.items` totali,
perché i retry hanno ripetuto qualche item; il verifier lavora sulle identità
canonicali `yt_<video>_<start>_<end>_v1`).

| Video | Clip | Video | Clip | Video | Clip |
|---|---:|---|---:|---|---:|
| `VP0PNnmaYJ8` | 9 | `6dYg8Pn-Nzw` | 9 | `CH_RBGTPIfk` | 7 |
| `Lr_ID1Xbf_Y` | 7 | `MSG27cUFsOA` | 11 | `PfGIcRDodVc` | 9 |
| `WG-r-aCGTMw` | 9 | `Y2vB6PFMOes` | 7 | `ZmlaMktxfws` | 9 |
| `aC-vL01QO8Y` | 6 | `aC_2yahoU5A` | 9 | `axi4rsMfBEI` | 9 |
| `dKt-CfRqahk` | 7 | `f1R1GZ8qoTM` | 7 | `Z7UmtQerlKI` | 7 |

## Verifica e riparazione

Il primo `clips_verify.py --job-dir ... --drive` (scope `full_folder`) dava
**258 issue**: 122 ricevute copyright mancanti e 136 falsi "segmento inatteso"
dipendenti dal fatto che i 15 job condividono la `folder_id` padre
(`10AyqXm6tJ_orBhsXdg3AF21u-2B-4VE9`) con `subfolder_name` diversi. La ricerca
ricorsiva dalla padre restituisce quindi tutti i 123 asset del batch per ogni
sotto-cartella attesa.

Verifica canonica con `--inventory-scope batch_subset`, che separa gli asset
contigui nella stessa cartella condivisa:

```
scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/ballando_stelle_20261221 --drive \
  --inventory-scope batch_subset \
  --output-json ops/jobs/ballando_stelle_20261221/verify-result.json
```

Riparazioni applicate prima della verifica finale:

- `copyright-receipt-repair.json`: 122 ricevute `copyright.v1` scritte come
  **oggetti strutturati** via `PatchAssetTx` (`output_sha256` = `content_sha256`
  letto dai job result; zoom 5, mirror, old TV audio). Stato prima conservato in
  `metadata-before.json`.
- `folder-restore.json`: 122 `folder_id`/`folder_path` patched dall'identità
  Drive reale dei job result. Il video `VP0PNnmaYJ8` non ha una leaf folder
  dedicata: i suoi 9 clip restano nella cartella padre, coerentemente con il
  job result.
- `bin/folderhierarchy -jobs-dir ops/jobs -apply`: 1.897 edge ricostruiti su
  tutto il catalogo (183 job expectations), 360 ID storici non risolubili e 6
  in Cestino già noti.

## Esito finale

`verify-result.json`: **15/15 job, 122 segmenti unici, 0 issue**.

- Drive: 9/9, 7/7, 11/11, 6/6 ecc. — conteggi per leaf folder tutti coerenti;
- Indice: `INDEXED` e `assembly_ready` per tutti i 122 asset;
- Copyright: **122/122 `verified`** senza
  `--allow-missing-copyright-receipt`;
- Inventario operatore: 122/122 segmenti attesi ritrovati.

`verify-result-full-folder.json` conserva il verdetto pre-riparazione come
prova dell'aggregazione `full_folder`; `verify-result-batch-subset.json` è il
report intermedio dopo lo scope corretto.
