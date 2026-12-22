# CP-06 · Patch bulk strutturata con controllo SHA e reindicizzazione selettiva

**Stato:** APERTO · P0 · proposto il 2026-12-22
**Area:** `cmd/admin/internal/maintenance/apply_asset_metadata_batch.go`, `internal/platform/postgres/media/writer.go`, `internal/capabilities/assets/persistence/mutator.go`
**Evidenza:** `apply_asset_metadata_batch.go:89` usa `clip.SetMetadataString`; il report Malanga spiega che `bin/admin` non vede gli asset presenti solo in `media_assets`.

[Indice della wave](00-INDEX.md) · Correlati: [CP-01](01-P0-upsert-preservazione-certificazioni.md), [CP-05](05-P0-bootstrap-media-postgres-admin.md), [CP-07](07-P0-finalizzatore-automatico.md)

## Problema

Il comando attuale ha tre difetti indipendenti:

1. **Lettura legacy:** `root.GetMediaClip` non vede gli asset di `media_assets`.
2. **Formato rotto:** un valore JSON viene passato a `SetMetadataString` come
   stringa. Il verifier si aspetta un oggetto:

   ```json
   {"copyright_receipt": {"profile_revision": "copyright.v1", "mirror": true}}
   ```

   non:

   ```json
   {"copyright_receipt": "{\"profile_revision\":\"copyright.v1\"}"}
   ```

3. **Reindicizzazione completa:** `EnqueueAndIndex` viene chiamato per ogni
   patch tecnica anche quando il documento ricercabile non cambia.

## Causa radice

Il comando è stato scritto per la via “clip” del vecchio store, non per il
canonical writer PostgreSQL. Non esiste un manifest con versione, SHA atteso e
intenzione di spostamento.

## Soluzione passo per passo

### 1. Nuovo comando mantenuto

Creare `cmd/admin/internal/maintenance/patch_asset_metadata_batch.go` con:

```text
bin/admin patch-asset-metadata-batch \
  --manifest repair.json \
  [--dry-run] \
  [--apply] \
  [--chunk 50]
```

Regola: **`--dry-run` è il default**. Senza `--apply` il comando non scrive
nulla e stampa le differenze.

### 2. Schema del manifest versionato

```json
{
  "schema_version": 1,
  "batch_id": "malanga-interviste-20261222",
  "reason": "copyright receipt reconstruction from job result",
  "items": [
    {
      "asset_id": "yt_LIz2GaZOkgs_12_24_v1",
      "expected_sha256": "57bae077...",
      "metadata_patch": {
        "copyright_receipt": {
          "profile_revision": "copyright.v1",
          "zoom_percent": 5,
          "mirror": true,
          "old_tv_audio": true,
          "video_filter_applied": true,
          "audio_filter_applied": true,
          "audio_status": "applied",
          "output_sha256": "57bae077..."
        }
      },
      "folder_move": null,
      "evidence": "job_result:job_1797930562465752317_092e6c85"
    }
  ]
}
```

Validatori obbligatori prima di ogni scrittura:

- `schema_version == 1`;
- `asset_id` non vuoto;
- `expected_sha256` non vuoto e conforme a `output_sha256` della ricevuta;
- `metadata_patch` è un **oggetto JSON**, mai una stringa;
- almeno una chiave nota; nessuna chiave `null`;
- `folder_move` solo se la destinazione è dimostrabile dal job result;
- `evidence` obbligatoria per audit.

### 3. Usare `PatchAssetTx` del canonical writer

Seguire il pattern già usato in
`ops/jobs/malanga_interviste_20261222/apply_copyright_receipts.go`, ma con
transazioni a blocchi:

```go
mutator, ok := root.CanonicalAssetWriter.(persistence.AssetMutator)
...
err := mutator.PatchAssetTx(ctx, tx, persistence.AssetPatch{
    AssetID:           item.AssetID,
    MetadataPatchJSON: &patchJSON,
    ExpectedSHA256:    item.ExpectedSHA256, // aggiungere al tipo se manca
    FolderMove:        item.FolderMove,
})
```

Se `persistence.AssetPatch` non ha ancora `ExpectedSHA256`, aggiungerlo in
CP-01/CP-06 come campo opzionale e farlo rispettare da `PatchAssetTx`: è il
controllo che impedisce di attaccare una ricevuta ai byte sbagliati.

### 4. Transazione e report per elemento

- Un blocco di 50 item per transazione.
- Se un item fallisce, rollback del blocco e report per item; non “continua e
  spera”.
- Report finale con `applied`, `skipped_idempotent`, `conflict`, `sha_mismatch`,
  `invalid_shape`.

### 5. Reindicizzare solo se cambia la proiezione

Calcolare l'hash del sottoinsieme indicizzabile prima e dopo la patch. Se non
cambia, non emettere `asset.index.requested`. Se cambia, emetterlo con
`IndexEventKeySuffix` deterministico derivato dall'hash della proiezione, non
con un timestamp.

Le patch di `copyright_receipt` e `folder_*` non dovrebbero cambiare il documento
semantico: devono quindi essere **no-index** nel 99% dei casi.

### 6. Spostamento di cartella esplicito

`folder_move` usa il campo introdotto in CP-01. Non è lecito cambiare cartella
“perché era vuota nel commit”: serve una destinazione dichiarata nel manifest e
un'evidenza.

### 7. Retrocompatibilità

Mantenere `apply-asset-metadata-batch` come comando legacy deprecato, con un
avviso che rimanda al nuovo comando. Non rimuoverlo mentre esistono runbook che
lo citano.

## Test obbligatori

`patch_asset_metadata_batch_test.go`:

1. Manifest con ricevuta come stringa → rifiuto `invalid_shape`.
2. `expected_sha256` diverso dall'asset → rifiuto `sha_mismatch`, zero scritture.
3. Ricevuta valida → patch applicata, zero eventi di indice.
4. Patch che cambia `search_text` → un evento di indice con suffisso stabile.
5. Ripetizione dello stesso manifest → `skipped_idempotent`, zero modifiche.
6. Blocco con un errore → rollback completo del blocco.

```bash
go test ./cmd/admin/internal/maintenance -run 'PatchAssetMetadata' -count=1
go test ./internal/platform/postgres/media -run 'PatchAssetTx|ExpectedSHA' -count=1
make verify-main
```

## Criteri di chiusura

- [ ] Default `--dry-run`; `--apply` esplicito.
- [ ] Ricevute sempre oggetti strutturati.
- [ ] Nessuna patch tecnica reindicizza senza necessità.
- [ ] Nessun fallback a `GetMediaClip`.
- [ ] Seconda esecuzione idempotente con zero modifiche.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve la prova operativa con un
manifest reale.

- `ExpectedSHA256` aggiunto a `persistence.AssetPatch` / `PatchAssetTx`.
- Nuovo comando `patch-asset-metadata-batch` con manifest versionato,
  validazione SHA, ricevute come oggetti strutturati, dry-run di default e
  `--apply` esplicito.
- Reindicizzazione selettiva solo quando la proiezione cambia; nessun
  fallback a `GetMediaClip`.
- Verifica: `go test ./cmd/admin/internal/maintenance -count=1` → **OK**.

**Rimane da fare:** dry-run su un manifest reale, seconda esecuzione con zero
modifiche e verifica che nessuna patch tecnica cancelli cartelle o ricevute.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve la prova operativa con un manifest reale.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
