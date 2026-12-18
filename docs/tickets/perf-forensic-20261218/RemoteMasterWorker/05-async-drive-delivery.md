# 05 — [P1] Delivery asincrona su Google Drive separata dall'assembly

**Server:** Master 51 + Worker 57. **Priorità:** P1. **Data:** 2026-12-18. **Correlati:** PipelineGen #135 (outbox lato estrazione), #144 punto 4 (receipt persistente), #17 ESCLUSO (assembly locale, non implementare).

## Problema

Oggi la consegna Drive è in linea con il job di assembly: il Producer attende anche l'upload (`attachFinalJob` con `WaitsForDriveDelivery()`), e lo slot del Worker 57 resta occupato durante il trasferimento (25,8 s di consegna media nel report; PUBLISHING_DOCUMENTS_FAILED 10.039 s in #144).

## Macchina a stati target

```
ACCEPTED    → job registrato
PREPARING   → verifica e recupero asset
READY       → tutti gli asset disponibili
ASSEMBLING  → Worker 57 esegue FFmpeg
ASSEMBLED   → output persistito e verificato; Worker 57 torna disponibile
DELIVERING  → upload asincrono verso Drive (outbox)
DELIVERED   → consegna verificata; solo ora il job è SUCCEEDED
```

## Implementazione per filo e per segno

1. **Worker 57 a fine FFmpeg:** verifica che l'output sia valido (probe), lo rende disponibile via storage persistente, registra checksum+dimensione, notifica il Master, **libera lo slot di assembly**. Lo slot non aspetta la Drive.
2. **Delivery outbox persistente sul Master:** tabella con `artifact_id, sha256, size_bytes, destination, attempt, next_retry_at, state`. Upload, retry con backoff e riconciliazione indipendenti dal worker di assembly e dal ciclo di vita del job.
3. **Upload riprendibile:** Drive resumable upload con session URI persistita; un crash tra chunk riprende dalla sessione, non da zero. Retry sulla sola fase fallita.
4. **Verifica integrità:** dopo l'upload, verifica esistenza+dimensione (+ checksum dove Drive lo espone) prima di marcare `DELIVERED`. Solo allora il job diventa `SUCCEEDED`.
5. **Producer:** sotto `required` il Producer riceve la ricevuta della consegna (Drive file id + checksum) **senza riscaricare il video**: `materializeFinalReceipt` già evita il download sotto master-owns — estendere la ricevuta verificata anche ai contratti `required` quando il Producer non legge i byte.
6. **Fase successiva (stessa natura, iterazione separata):** upload diretto **Worker 57 → Drive** con coda di consegna separata sul worker, credenziali a privilegi minimi (solo scope Drive della cartella target), coordinamento tramite Master 51 (claim della consegna, non del file). Elimina il doppio trasferimento del file finale senza perdere le garanzie.
7. **Idempotenza:** ripetere la consegna dello stesso `artifact_id` non duplica file Drive (stessa destinazione deterministica, verificata per checksum).

## Test obbligatori

- Kill del processo di upload a metà trasferimento: la sessione riprende, zero byte rispediti oltre il necessario, `DELIVERED` verificato.
- Drive 429/503: backoff con `Retry-After`, nessuna perdita, nessun doppio file.
- Assembly concorrente durante consegna lunga: lo slot si libera alla `ASSEMBLED`, il throughput degli assembly non scende.
- Output persistito e verificato sopravvive al riavvio del worker prima della consegna.

## Accettazione

- Consegna media fuori dal percorso critico dell'assembly; tempo medio complessivo in calo insieme ai ticket 01/03.
- Zero `PUBLISHING_DOCUMENTS_FAILED` residui non riconciliati su canary 12+ episodi.
- Rollback: flag per tornare alla consegna in linea; l'outbox può restare attivo in shadow (registra ma non esegue).

## Tracciamento

Ticket locale; da aprire sul repo del Master. Producer-side: #144 punto 4 (receipt persistente) e nota su `materializeFinalReceipt` in `remote_final_job.go`.
