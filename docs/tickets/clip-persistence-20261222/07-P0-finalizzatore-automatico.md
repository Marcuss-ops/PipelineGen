# CP-07 · Finalizzatore automatico dei batch con recupero delle prove originali

**Stato:** APERTO · P0 · proposto il 2026-12-22
**Area:** `ops/tools/clips_finalize.py` (nuovo), `ops/tools/clips_verify.py`, `ops/jobs/malanga_interviste_20261222/apply_copyright_receipts.go`
**Evidenza:** 1.613 manifest di riparazione su 1.614 clip; Malanga 428 ricevute ricostruite a mano.

[Indice della wave](00-INDEX.md) · Correlati: [CP-01](01-P0-upsert-preservazione-certificazioni.md), [CP-03](03-P0-deduplicazione-risultati.md), [CP-04](04-P0-certificazione-prima-di-succeded.md), [CP-06](06-P0-patch-bulk-strutturato.md), [CP-10](10-P1-inventario-scope-verifiche.md)

## Problema

Oggi la sequenza operativa è: job `SUCCEEDED` → `clips_verify.py` trova centinaia
di issue → operatore crea un manifest → helper Go one-off → nuova verifica.
Questo lavoro va automatizzato, ma **non può limitarsi a confrontare SHA**.

Uno SHA dimostra quali byte stiamo identificando. Non dimostra che siano stati
applicati zoom, mirror, filtro audio o uno specifico profilo. La prova autentica
è `TransformReceipt` (`internal/kernel/media/exec_types.go:186`) generato
dall'esecutore e propagato fino al job result.

## Causa radice

Non esiste un passaggio di finalizzazione che legga payload, result, catalogo e
checkpoint, deduplichi le identità, distingua prove originali da ricevute
ricostruite e ripeta la verifica con lo stesso contratto del verifier esterno.

## Comportamento target

```bash
scripts/with-velox-auth \
  scripts/with-velox-media-env \
  python3 ops/tools/clips_finalize.py \
  --job-dir ops/jobs/malanga_interviste_20261222 \
  [--dry-run] [--apply]
```

Default `--dry-run`, come CP-06.

## Soluzione passo per passo

### 1. Definire le fonti di verità

Il finalizzatore legge, in ordine:

1. `jobs.json` o equivalente nel job dir → job IDs attesi;
2. `/api/jobs/<id>/full` o checkpoint di CP-02 → result terminali;
3. `result.items` deduplicati con la chiave canonica di CP-03;
4. catalogo canonicale PostgreSQL → asset reali;
5. ricevute originali dal checkpoint, se presenti;
6. `metadata-before.json` e i manifest storici solo come prova, non come fonte
   di verità.

Non usare mai `--allow-missing-copyright-receipt`.

### 2. Sequenza delle operazioni

1. **Leggi job attesi** e verifica che siano terminali; se non lo sono, fermati
   e rimanda a `clips_wait.py`, non applicare patch a metà batch.
2. **Recupera i risultati terminali** con gli SHA e le ricevute.
3. **Deduplica** per identità canonica; se due voci hanno SHA diverso, fermati.
4. **Confronta** payload ↔ result ↔ catalogo: identità mancanti, extra, SHA,
   cartelle, stato Drive/indice.
5. **Classifica le anomalie** secondo la tabella qui sotto.
6. **Recupera le ricevute originali** dal checkpoint. Se non ci sono, marca
   l'azione come `reconstructed` e richiedi `--allow-reconstructed` esplicito.
7. **Applica solo patch dimostrabili** tramite `bin/admin patch-asset-metadata-batch`
   di CP-06, con `expected_sha256`.
8. **Riesegui `clips_verify.py`** con `--inventory-scope batch_subset`;
   `full_folder` resta un audit separato (CP-10).
9. **Scrivi `finalize-result.json`** con conteggi, provenance e comandi eseguiti.

### 3. Politica delle riparazioni

| Anomalia | Azione automatica | Notes |
|---|---|---|
| Ricevuta mancante, originale disponibile, SHA coincidente | Sì | `provenance=original` |
| Ricevuta serializzata come stringa, originale valida | Sì | Riscrivi come oggetto |
| Folder mancante, destinazione dimostrabile | Sì | `folder_move` esplicito |
| Result duplicato con identità e SHA uguali | Sì | Solo nel report/result futuro, non riscrivere job chiusi senza approvazione |
| SHA discordante | **No** | Errore `SHA_CONFLICT` |
| Ricevuta originale irreperibile | **No** | Richiede `--allow-reconstructed` e revisione umana |
| Policy incompatibile | **No** | Errore `POLICY_MISMATCH` |
| File Drive mancante | Riconciliazione consegna | Non toccare l'asset; usare outbox dedicato |
| Asset non indicizzato | Recupero mirato | Solo se il documento semantico è invariato |

### 4. Provenance esplicita

Ogni riparazione registro:

```json
{
  "asset_id": "...",
  "action": "receipt_restored",
  "provenance": "original_checkpoint",
  "evidence": "job_result:...",
  "sha256": "...",
  "changed_fields": ["copyright_receipt"]
}
```

Per i batch storici, dove le ricevute furono ricostruite dagli SHA dei job result,
usare `provenance=reconstructed_from_job_result`. Le verifiche sono verdi, ma non
possiamo attestare retroattivamente che i filtri siano stati applicati solo da
quegli hash.

### 5. Idempotenza

La seconda esecuzione sullo stesso job dir deve produrre:

```text
finalize: assets=428 changed=0 skipped=428 issues=0
```

Se `changed > 0`, il ticket non è chiuso.

### 6. Nessuna modifica ai job chiusi

Il finalizzatore non cambia stati job, result_hash o payload dei sei batch.
Può solo produrre un manifest destinato a una maintenance window approvata.
Questo rispetta la richiesta esplicita di non toccare i job già chiusi.

## Test obbligatori

`ops/tools/tests/test_clips_finalize.py` con fixture sintetiche:

1. Ricevuta mancante + originale → patch proposta, provenance original.
2. Ricevuta come stringa → patch proposta e oggetto corretto.
3. SHA diverso tra result e catalogo → `SHA_CONFLICT`, zero patch.
4. Ricevuta irreperibile → blocco senza `--allow-reconstructed`.
5. Duplicati → dedupe nel report, zero scritture storiche.
6. Seconda esecuzione → `changed=0`.
7. Job non terminale → stop prima di ogni patch.

```bash
python3 -m pytest ops/tools/tests/test_clips_finalize.py -q
scripts/with-velox-auth python3 ops/tools/clips_finalize.py --job-dir ops/jobs/malanga_interviste_20261222 --dry-run
```

## Criteri di chiusura

- [ ] Finalizzatore con `--dry-run` default e `--apply` esplicito.
- [ ] Nessun uso di flag permissivi.
- [ ] Provenance distinta fra originale e ricostruita.
- [ ] Seconda esecuzione con `changed=0`.
- [ ] Batch storici intatti.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve la prova operativa sul canary.

- `ops/tools/clips_finalize.py`: dry-run di default, `--apply` esplicito,
  dedupe di `result.items`, manifest compatibile CP-06, verify
  `batch_subset`, provenance separata originale/ricostruita.
- Nessun uso di `--allow-missing-copyright-receipt` nel percorso automatico.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_finalize.py -q` →
  **4 passed**.

### Correzioni 22/12 (secondo passo)

- `write_manifest()` escludeva le azioni `receipt_reconstructed`: il `--apply`
  non scriveva nulla quando la ricevuta mancava del tutto. Ora include sia
  `receipt_restored` sia `receipt_reconstructed`, con `evidence` esplicita.
- `_rebuild_receipt()` usava una policy fissa (zoom 5, mirror, old TV audio):
  ora legge il blocco `copyright` dei payload del batch, quindi la ricevuta
  ricostruita passa `clips_verify.py` anche per politiche diverse.
- Test: `python3 -m pytest ops/tools/tests/test_clips_finalize.py -q` →
  **6 passed** (aggiunti casi policy da payload e manifest ricostruito).
- **Prova reale:** `bugalalla_garlasco_latest2_20261222`, 40 clip nuove con
  ricevute già riparate: `finalize: jobs=1 checked=40 changed=0 anomalies=0`
  dry-run, cioè idempotente sullo stato consegnato.

**Rimane da fare:** prova di apply con ricevute mancanti su un batch canary,
se si vuole validare il percorso `VELOX_FINALIZE_EXEC_APPLY=1` end-to-end.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve la prova operativa sul canary.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
