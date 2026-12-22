# Igor Sibaldi — saggezza, chiusura batch `clips.process` (21/12)

## Scope

10 video YouTube del canale Igor Sibaldi processati il 21/12 con
`clips.process`. Job e payload in `jobs.json` / `payloads/`; **137 segmenti
unici** consegnati (263 `result.items` totali, perché i retry hanno ripetuto
alcuni item; il verifier lavora sulle identità canonicali
`yt_<video>_<start>_<end>_v1`).

| Video | Clip | Video | Clip | Video | Clip |
|---|---:|---|---:|---|---:|
| `cNzh3m_h5qA` | 11 | `-Iq5-75IHP0` | 14 | `3L4UtQaU1M0` | 14 |
| `73B63qWUjTw` | 14 | `EqG4CpQoUks` | 14 | `Lk6G0cbSPzE` | 14 |
| `NeYZq59V8sI` | 14 | `eaN5sraOQZI` | 14 | `h4dianIsP6Q` | 14 |
| `oW1EkLxzNu0` | 14 | | | | |

## Verifica e riparazione

Il primo `clips_verify.py --job-dir ... --drive` (scope `full_folder`) dava
**267 issue**: 137 ricevute copyright mancanti e 130 falsi "segmento inatteso"
dipendenti dalla `folder_id` padre condivisa
(`1-ye-D1J-Lxu7gXwMySGNb6B6b6s7oL5Z`) e `subfolder_name` diversi. La ricerca
ricorsiva dalla padre restituisce tutti i 137 asset per ogni sotto-cartella
attesa.

Verifica canonica con `--inventory-scope batch_subset`:

```
scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/sibaldi_saggezza_20261221 --drive \
  --inventory-scope batch_subset \
  --output-json ops/jobs/sibaldi_saggezza_20261221/verify-result.json
```

Riparazioni applicate prima della verifica finale:

- `copyright-receipt-repair.json`: 137 ricevute `copyright.v1` scritte come
  **oggetti strutturati** via `PatchAssetTx` (`output_sha256` = `content_sha256`
  letto dai job result; zoom 5, mirror, old TV audio). Stato prima conservato in
  `metadata-before.json`.
- `folder-restore.json`: 137 `folder_id`/`folder_path` patched dall'identità
  Drive reale dei job result. Il video `cNzh3m_h5qA` non ha una leaf folder
  dedicata: i suoi 11 clip restano nella cartella padre, coerentemente con il
  job result.
- `bin/folderhierarchy -jobs-dir ops/jobs -apply`: 1.897 edge ricostruiti su
  tutto il catalogo (183 job expectations), 360 ID storici non risolubili e 6
  in Cestino già noti.

## Esito finale

`verify-result.json`: **10/10 job, 137 segmenti unici, 0 issue**.

- Drive: 14 file per ciascuna delle 9 leaf folder, 11 nella cartella padre;
- Indice: `INDEXED` e `assembly_ready` per tutti i 137 asset;
- Copyright: **137/137 `verified`** senza
  `--allow-missing-copyright-receipt`;
- Inventario operatore: 137/137 segmenti attesi ritrovati.

`verify-result-full-folder.json` conserva il verdetto pre-riparazione come
prova dell'aggregazione `full_folder`; `verify-result-batch-subset.json` è il
report intermedio dopo lo scope corretto.
