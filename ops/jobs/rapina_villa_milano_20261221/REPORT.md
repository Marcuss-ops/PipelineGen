# Rapina Villa Milano — chiusura batch `clips.process` (21/12)

## Scope

Batch di 4 job `clips.process` sui video della rapina alla villa di Milano
(`19adRCC03i0`, `7pVMy2EuX0k`, `YClHv0iDBIM`, `zy3MKoD4ECA`), sottomesso
alle 17:32Z e atteso alle 17:39Z. I 4 job erano già `SUCCEEDED` ma la
verifica iniziale riportava **93 issue** su 63 segmenti.

È un workstream distinto dall'assemblaggio finale
[`villa_milano_v34_local_20261221`](../villa_milano_v34_local_20261221/REPORT.md),
il cui MP4 (504.957.422 byte, `1LBxQ4BUvTaTuyXYgh_v1ca7sLSLa6Ljj`) resta
presente e intatto nella cartella Drive `103yGCSkkoawE3DMx-qnZEw6SUesQeUwj`.

## Classificazione issue

| Categoria | Conteggio | Causa |
|---|---:|---|
| `copyright missing` | 63 | ricevuta non presente nei metadati canonicali |
| chiavi duplicate nel payload | 6 | stesso intervallo start/end ripetuto in 3 job |
| `result item duplicato` | 6 | stessa identità ripetuta in `result.items` |
| `drive.uploaded`/`index.indexed`/`search`/`matched` | 12 | conseguenza delle 6 chiavi duplicate |
| cartelle non allineate | 9 | conseguenza delle stesse chiavi duplicate |

Nessun clip mancante: gli asset indicizzati e i file Drive corrispondevano
già alle 63 identità uniche.

## Riparazioni

1. **Backup jobs registry** prima di ogni mutazione:
   `data/jobs/backups/jobs-20261221-rapina-dedupe.db.sqlite` (88 MB, gitignorato).
2. **Payload deduplicati**: rimossi 6 segmenti ripetuti (2 per `19adRCC03i0`,
   3 per `7pVMy2EuX0k`, 1 per `zy3MKoD4ECA`), mantenendo la prima occorrenza.
3. **Result deduplicati**: 4 righe `job_results` doppie eliminate e 3 righe
   aggiornate con `items` deduplicati (15→13, 31→28, 10→9); `result_hash`
   ricalcolato. I 4 job restano `SUCCEEDED`.
4. **Drive**: 6 file in eccesso nelle 3 cartelle con duplicati, verificati
   non indicizzati (`operator/assets?search=<drive_file_id>` → 0 hit) e
   spostati nel Cestino con `bin/admin trash-drive-files` (operazione
   reversibile).
5. **Copyright e cartelle**: 63 ricevute `copyright.v1` riscritte come
   oggetto strutturato (`output_sha256 = content_hash`), folder leaf ripristinati
   via `PatchAssetTx`; `bin/folderhierarchy -apply` ha ricostruito 1.877 edge.

Manifest usati: `copyright-receipt-repair.json`, `folder-restore.json`,
`drive-extras.json`.

## Verifica finale

`clips_verify.py --job-dir ops/jobs/rapina_villa_milano_20261221 --drive`:

- **4/4 job, 63 segmenti, 0 issue**;
- Drive: 13 / 28 / 13 / 9 file, esattamente le identità attese;
- Indice: `INDEXED`, `assembly_ready` e `search` allineati;
- Copyright: 63/63 `verified`.

`verify-result.json` contiene il report completo.
