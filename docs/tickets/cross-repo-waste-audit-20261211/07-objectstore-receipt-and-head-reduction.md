# 07 — Object Store: receipt autorevole al PUT e compattazione dei HEAD ridondanti

**Data:** 2026-12-11  
**Priorità:** **P1** (riduzione round-trip HTTP per ogni artifact pubblicato senza allentare fail-closed)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #11)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`) + servizio `RenderingGen/objectstore`  
**File esatti:**
- `refactored/internal/capabilities/scripts/finaljob/final_job_objectstore.go` (righe 140–235, 317–380)
- `refactored/internal/capabilities/cliprender/worker_sound_effect.go` (righe 196–243, `uploadObject`)
- `RenderingGen/objectstore/` (handler `PUT /objects/{sha}`)  
**Cross-reference:** estende [`waste-audit-2026-12-09/05-objectstore-head-receipt.md`](../waste-audit-2026-12-09/05-objectstore-head-receipt.md) (Fase D già chiusa in `0d21c73cf`)  
**Stato:** `CHIUSO-CODICE` (2026-12-11) — Fasi A–C in `HEAD` su entrambi i lati; resta la misura live e il deploy.

**Esito 2026-12-11:**
- **Server (`RenderingGen` `8d99658`):** `PUT /objects/{sha}` restituisce `objectstore.receipt.v1` con `sha256`, `size_bytes`, `committed_at`, `store_id`; i rifiuti (`422` mismatch, `409` conflitto) non portano receipt. Test `TestPutReturnsAuthoritativeReceipt`, `TestPutRejectionCarriesNoReceipt`.
- **Client (`refactored`):** `final_job_objectstore.go` decodifica il receipt (`objectStorePutReceiptVersion`), verifica `sha256`/`size_bytes` e **salta il `HEAD` post-PUT**; body vuoto o non-JSON (store legacy) ricade sul `HEAD` come prima. Receipt malformato o discordante = errore, non accettazione.
- **Test client verdi:** `TestPublishFinalJobVerifiedObjectSkipsPostPutHeadOnReceipt` (1 HEAD pre-PUT, 1 PUT, 0 HEAD post-PUT), `...FallsBackToPostPutHeadWithoutReceipt`, `...RejectsMismatchedReceipt`, `TestVerifyFinalJobRuntimeAssetAvailability*`.
- `VerifyFinalJobRuntimeAssetAvailability` (pre-FINALIZE, concorrenza 8) resta attivo e fail-closed: la retention non è ancora garantita dallo storage.
- **Residuo:** la metrica `objectstore_head_total{phase=...}` non è stata introdotta; la prova live (`post_put=0` su un run con Objectstore aggiornato) richiede il deploy congiunto store + Producer.

---

## 1. Sintomo & spreco misurato

Oggi la pubblicazione di un nuovo frammento/artifact verso l'Objectstore paga fino a **4 chiamate HTTP per oggetto**:
```text
HEAD /objects/<sha> (esiste già?)
  → PUT /objects/<sha> (upload byte)
    → HEAD /objects/<sha> (verifica post-PUT!)
      → HEAD /objects/<sha> (rivalidazione pre-FINALIZE, ora bounded concurrency=8)
```
La Fase D (`0d21c73cf`) ha già parallelizzato la rivalidazione pre-FINALIZE con semaforo a 8 (`VerifyFinalJobRuntimeAssetAvailability`), ma **il `HEAD` immediatamente successivo al `PUT`** in `publishFinalJobVerifiedObjectAfterMiss` (`final_job_objectstore.go:196`) continua a girare per ogni singolo oggetto caricato anche se il server ha appena verificato SHA-256 e size durante il `PUT`!

---

## 2. Evidenza verificata nel codice

File: `refactored/internal/capabilities/scripts/finaljob/final_job_objectstore.go:161-197`:

```go
func publishFinalJobVerifiedObject(ctx context.Context, path, sha string, sizeBytes int64) error {
	if err := ensureFinalJobObjectStored(ctx, strings.ToLower(sha), sizeBytes); err == nil { // HEAD #1 (advisory hit)
		return nil
	}
	return publishFinalJobVerifiedObjectAfterMiss(ctx, path, sha, sizeBytes)
}

func publishFinalJobVerifiedObjectAfterMiss(ctx context.Context, path, sha string, sizeBytes int64) error {
	...
	resp, err := finalJobObjectStoreUploadClient.Do(req)                                      // PUT
	...
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("objectstore rejected creator-local asset upload with status %d", resp.StatusCode)
	}
	return ensureFinalJobObjectStored(ctx, strings.ToLower(sha), sizeBytes)                   // HEAD #2 ridondante!
}
```

E in `refactored/internal/app/modules/script/remote_final_job.go:279`:
`VerifyFinalJobRuntimeAssetAvailability(ctx, envelope.Finalize.RuntimeAssets)` esegue il `HEAD` pre-FINALIZE (concorrenza 8, fail-closed).

---

## 3. Causa radice

Il `PUT /objects/<sha>` oggi restituisce solo `200`/`201` senza un payload/header **receipt autorevole** che attesti esplicitamente `(sha256, size_bytes, committed_at, store_id, retention_until)`. Senza quella garanzia esplicita del contratto storage, il client è stato costretto a rieseguire un `HEAD` post-PUT per confermare che i byte fossero visibili e della dimensione attesa.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Contratto PUT receipt nel servizio Objectstore (`RenderingGen/objectstore`)

1. Nel handler `PUT /objects/{sha}`:
   - Calcolare SHA-256 e `size_bytes` **durante lo streaming su file temporaneo** (single pass — zero rilettura dopo scrittura).
   - Se lo SHA calcolato differisce dal `{sha}` nel path → `422 Unprocessable Entity` (cancellare il temp file).
   - Se `{sha}` esiste già con dimensione/contenuto diversi → `409 Conflict` (mai sovrascrivere).
   - Eseguire commit atomico (`rename` nello storage content-addressed).
   - Restituire `201 Created` (o `200 OK` su dedupe identico) con `Content-Type: application/json` e body receipt:
     ```json
     {
       "version": "objectstore.receipt.v1",
       "sha256": "<64-hex-lowercase>",
       "size_bytes": 1234567,
       "committed_at": "2026-12-11T10:00:00Z",
       "store_id": "<instance-id>",
       "retention_until": "2026-12-12T10:00:00Z"
     }
     ```
   - Facoltativamente includere header `X-ObjectStore-Receipt-Version: v1` + firma HMAC `X-ObjectStore-Receipt-Sig` se lo store è esposto oltre loopback.

### Passo 2 — Consumare il receipt nel client Producer (`final_job_objectstore.go`)

In `refactored/internal/capabilities/scripts/finaljob/final_job_objectstore.go`:

1. Definire `type objectStorePutReceipt struct` con `Version`, `SHA256`, `SizeBytes`, `CommittedAt`, `StoreID`, `RetentionUntil` e metodo `matches(sha string, sizeBytes int64) bool`.
2. In `publishFinalJobVerifiedObjectAfterMiss` (righe 188–197):
   ```go
   receipt, hasReceipt, err := decodeObjectStoreReceipt(resp)
   if err != nil {
       return fmt.Errorf("decode objectstore put receipt: %w", err)
   }
   if hasReceipt {
       if !receipt.matches(strings.ToLower(sha), sizeBytes) {
           return fmt.Errorf("objectstore put receipt mismatch for %s (size=%d)", sha, sizeBytes)
       }
       // Receipt autorevole valido: salta il HEAD post-PUT ridondante.
       return nil
   }
   // Retrocompatibilità server precedente senza receipt: mantieni HEAD post-PUT.
   return ensureFinalJobObjectStored(ctx, strings.ToLower(sha), sizeBytes)
   ```
3. Aggiungere metrica/contatore `objectstore_head_total{phase="pre_put"|"post_put"|"pre_finalize"}` e `objectstore_put_receipt_accepted_total` per misurare il risparmio reale.

### Passo 3 — Contratto di retention/lease (condizione per qualsiasi riduzione del `HEAD` pre-FINALIZE)

- **Regola non negoziabile:** **NON** rimuovere `VerifyFinalJobRuntimeAssetAvailability` (`HEAD` pre-FINALIZE) finché lo storage non fornisce garanzie esplicite di retention/lease fino al consumo del Worker 57 (`retention_until > now + handoff_budget` e protezione dal GC/sweeper tramite lease esplicito `POST /objects/{sha}/lease`).
- Finché `retention_until` non è garantito dal contratto storage e verificato da fault-injection test (sweeper attivo durante il run), `VerifyFinalJobRuntimeAssetAvailability` (già a concorrenza 8) **deve restare attivo**.

### Passo 4 — Unificare `cliprender/worker_sound_effect.go:uploadObject`

Verificare che anche `uploadObject` (se sopravvive fino al completamento del [ticket 08](08-cliprender-sfx-separate-audio-track.md)) usi lo stesso client HTTP con pool + verifica receipt, invece di `http.DefaultClient` senza pooling.

### Passo 5 — Cosa NON fare

- **NON** rimuovere il primo `HEAD` pre-PUT (evita upload inutili di oggetti già presenti).
- **NON** disattivare `VerifyFinalJobRuntimeAssetAvailability` senza lease/retention garantiti server-side (violerebbe `AGENTS.md` §Fail-closed).
- **NON** accettare un `201 Created` con receipt malformato o con `sha256`/`size_bytes` diversi: fallire chiuso.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere test in `refactored/internal/capabilities/scripts/finaljob/final_job_objectstore_test.go` e in `RenderingGen/objectstore/`:

1. `TestPublishFinalJobVerifiedObject_SkipsPostPutHeadOnValidReceipt`: mock server risponde `201` con receipt valido → conta esattamente **1 HEAD** (pre-PUT) e **1 PUT**, **0 HEAD post-PUT**.
2. `TestPublishFinalJobVerifiedObject_FallsBackToPostPutHeadWithoutReceipt`: mock server risponde `201` con body vuoto (server legacy) → esegue HEAD post-PUT.
3. `TestPublishFinalJobVerifiedObject_FailsClosedOnReceiptSizeOrSHAMismatch`: receipt con `size_bytes` errato o `sha256` diverso → ritorna errore, non accetta l'upload.
4. `TestVerifyFinalJobRuntimeAssetAvailability_CatchesDeletedObjectAfterReceipt`: oggetto eliminato dopo PUT+receipt → `VerifyFinalJobRuntimeAssetAvailability` fallisce nominando l'asset esatto.
5. `RenderingGen/objectstore`: test che `PUT /objects/{sha}` calcola SHA in streaming, rifiuta `422` su mismatch, `409` su conflitto e restituisce `objectstore.receipt.v1` valido.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v ./internal/capabilities/scripts/finaljob/ -run 'Test.*Object|Test.*Publish|Test.*Availability'

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen/objectstore
go test -race -count=1 -v ./...
```

---

## 6. Criteri di accettazione

- [ ] `PUT /objects/{sha}` nell'Objectstore calcola SHA durante la scrittura (single pass) e restituisce `objectstore.receipt.v1`.
- [ ] `publishFinalJobVerifiedObjectAfterMiss` verifica il receipt e salta il `HEAD` post-PUT su server aggiornato, degradando al `HEAD` su server legacy.
- [ ] `VerifyFinalJobRuntimeAssetAvailability` (pre-FINALIZE, concurrency=8) resta attivo e fail-closed.
- [ ] Contatori `objectstore_head_total` misurano `post_put=0` su run live con Objectstore aggiornato.

---

## 7. Rischi e rollback

- **Rischio:** un proxy HTTP intermedio tronca il body JSON del `201 Created`.  
  **Mitigazione:** `decodeObjectStoreReceipt` controlla `Content-Type: application/json` e `version == "objectstore.receipt.v1"`; se il body è vuoto o non JSON su proxy legacy, ricade in modo trasparente su `ensureFinalJobObjectStored` (`HEAD`).
- **Rollback:** il client è 100% retrocompatibile; rimuovere l'emissione del receipt lato server riporta automaticamente tutti i client al `HEAD` post-PUT senza riavviare il Producer.
