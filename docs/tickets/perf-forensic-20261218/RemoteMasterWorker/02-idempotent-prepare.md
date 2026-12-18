# 02 — [P0] PREPARE idempotente transazionale con Idempotency-Key

**Server:** Master 51 (+ Producer 77 per l'header). **Priorità:** P0. **Data:** 2026-12-18. **Correlati:** PipelineGen #144 punto 2, #24 (classificazione errori).

**Stato 2026-12-18:** lato Producer IMPLEMENTATO — il body PREPARE/FINALIZE porta già `idempotency_key` stabile per attempt (`FinalJobAttemptIdempotencyKey`); il client ora lo inoltra come header `Idempotency-Key` (`idempotencyHeaders` in `remotejob/client.go`) e considera replay-safe il POST con chiave (`retryableRemoteRequest(..., replaySafe)`). Test: `client_idempotency_test.go` (header forward, nessun header senza chiave, retry dopo risposta persa → stesso job, stessa chiave su ogni tentativo). Resta lato Master: UNIQUE DB + transazione.

## Problema

`POST /api/v1/jobs/pre` è dichiarato non-idempotente lato client (`internal/platform/remotejob/client.go:808`: *"PREPARE is a non-idempotent POST"*): nessun `Idempotency-Key` viaggia sul filo e il retry è permesso solo per fallimenti pre-dial. Un timeout HTTP **dopo** che il Master ha creato il job produce un secondo job remoto con lo stesso piano a ogni retry. Il replay "idempotente" esistente (stato in-flight → `ErrFinalJobPending`) funziona solo se il Producer conosce già il job id: nel caso timeout-senza-risposta non lo conosce.

## Chiave di idempotenza

```
Idempotency-Key: <producer_id> + ":" + <parent_job_id> + ":" + <plan_sha256>
```

- Stabile attraverso i retry dello stesso attempt; ruota solo quando il piano cambia davvero (stale rotation legittima).
- Vincolo UNIQUE persistente nel database Master su questa chiave.

## Implementazione per filo e per segno

1. **Master — endpoint:** `POST /api/v1/jobs/pre` accetta `Idempotency-Key` (header). Se la chiave esiste: restituire **lo stesso** `remote_job_id` e lo stato corrente, con header `Idempotency-Replayed: true`. Nessuna nuova creazione.
2. **Master — creazione transazionale:** in un'unica transazione: `INSERT ... ON CONFLICT (idempotency_key) DO NOTHING` → se conflitto, `SELECT` del job esistente e risposta replay. Due richieste concorrenti con la stessa chiave devono produrre **un solo** job (il vincolo DB è l'arbitro, non un lock applicativo).
3. **Master — TTL della chiave:** la mappa chiave→job vive quanto il job (archivio); nessuna garbage collection che possa far ricreare un job vivo. In caso di chiave riciclata con `plan_sha256` diverso: 409 esplicito, mai replay sbagliato.
4. **Producer — client:** `requestOnce` inoltra l'header quando presente nel contesto della chiamata; la classificazione "PREPARE non idempotente" si restringe ai soli fallimenti in cui la richiesta non ha raggiunto il Master (dial/TLS). Con key sulla linea, un timeout di risposta diventa retry-safe: il secondo POST recupera il job esistente invece di crearne uno.
5. **Producer — recovery:** `AttachFinalJob` (già esistente) resta il percorso di resume; con l'idempotency key il passo "timeout dopo create" si riconduce al resume invece che alla rotazione.
6. **Coerenza con stale rotation:** quando l'attempt ruota per lease scaduta (#144), la chiave cambia (nuovo attempt id nella chiave o `plan_sha256` invariato + nonce attempt): definire esplicitamente quale componente ruota, e documentarlo nel payload. Default proposto: chiave = `producer_id:parent_job_id:plan_sha256`, la rotazione stale passa per un endpoint di riconciliazione, non per un nuovo POST.

## Test obbligatori

- Interrompere la connessione dopo la creazione del job ma **prima** che il Producer riceva la risposta (proxy che chiude dopo aver inoltrato): il retry con la stessa chiave restituisce lo stesso `remote_job_id`, zero job duplicati.
- Cinque POST identici concorrenti (stessa chiave, stessa linearizzazione forzata lato server): un solo job.
- Due chiavi con stesso `parent_job_id` ma `plan_sha256` diverso: due job (piano cambiato = job nuovo, corretto).
- Stessa chiave dopo terminal del primo job: replay dello stesso esito archiviato, mai ricreazione.

## Accettazione

- Zero job remoti duplicati per parent job su 12+ episodi canary con injection di timeout.
- Il report #144 "submission intent prima del POST" si chiude con questo meccanismo come implementazione.
- Rollback: il Master ignora l'header se assente (compatibilità bidirezionale); il Producer lo invia da subito, il Master lo adotta dopo.

## Tracciamento

Ticket locale; da aprire sul repo del Master. Lato Producer la modifica tocca solo `internal/platform/remotejob/client.go` (+ test `client_test.go`).
