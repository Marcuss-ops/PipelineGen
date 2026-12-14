# 01 — `database is locked` during a stock chunk publish

Stato: **CHIUSO nel codice** (fix A+B, 2026-12-13; verifica su un job reale da fare)
Osservato: 2026-12-13 16:05:59 UTC
Job: `job_1797177606264359454_6901ba8c` (`media.stock`, batch con molti chunk)

## Sintomo

Il job finisce `FAILED` con:

```
Service.runOrchestratorResilient: orchestrator.RunResilient: stock.publish:
ArtifactPreparation failed: durable state save for chunk 7: database is locked
```

Il render e l'upload del chunk erano già riusciti: si perde solo la scrittura
dello stato durevole (`MarkArtifactPublished`), quindi il job intero fallisce e
il lavoro pagato (download + upload Drive) non viene registrato.

## Punto del codice

- `internal/capabilities/assets/providers/stock/stockpipeline/extract/step_extract_clips_upload.go:120-131`
  → `batchRepo.MarkArtifactPublished(...)`; l'errore è avvolto con
  `ErrStockPublishArtifactFailed`.
- `internal/platform/sqlite/stockbatches/repository.go` → implementazione.
- Il DB arriva da `internal/app/wiring/wire_stock_pipeline.go:248`
  (`resolved.DB = root.DB.DB`), cioè il DB principale dei job
  (`data/jobs/jobs.db.sqlite`, 1,0 GB al momento dell'errore).

## Cosa è già a posto

- `internal/platform/sqlite/sqlite.go:48`: DSN
  `?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate`.
- `sqlite.go:60`: `SetMaxOpenConns(1)`.
- Al momento dell'errore **un solo processo** aveva `jobs.db` aperto
  (verificato scandendo `/proc/*/fd`): pid del Producer.

## Ipotesi in ordine di costo

1. **Checkpoint WAL lungo.** DB da 1 GB con WAL; un checkpoint può tenere il
   lock di scrittura oltre i 5 s e la scrittura del chunk riceve `SQLITE_BUSY`.
   Misura: loggare la durata del checkpoint e la dimensione del WAL
   (`jobs.db.sqlite-wal` era 4,1 MB il 13/12 alle 16:05).
2. **Scrittura fuori dalla connessione singola.** Con `MaxOpenConns(1)` un
   secondo handle sullo stesso file (apertura diretta, non dal pool) produce
   esattamente `database is locked`. Cercare `sql.Open` fuori da
   `internal/platform/sqlite/**` (la regola è citata in
   `internal/app/wiring/composition_helpers.go:223`).
3. **Transazione lunga nel writer.** Una transazione che resta aperta mentre si
   fa rete (upload Drive) blocca gli altri writer: qui non sembra, perché la
   scrittura avviene dopo l'upload, ma va confermato.

## Fix proposto (scegliere uno)

- **A (minimo, sicuro):** retry con backoff su `SQLITE_BUSY` dentro
  `MarkArtifactPublished` (3 tentativi, 100/300/900 ms) e metrica
  `stock_artifact_publish_busy_retries`. Il chunk è idempotente
  (`StockArtifactID`), quindi il retry non crea duplicati.
- **B (rimuove la causa):** alzare `busy_timeout` a 15000 ms solo per il DB
  dei job e loggare un warning quando un'attesa supera 1 s.
- **C:** spostare lo stato durevole del batch su Postgres (già usato dal media
  catalog), se il volume dei chunk cresce.

## Criteri di accettazione

1. Test che forza `SQLITE_BUSY` (DB con lock esterno) e verifica che
   `MarkArtifactPublished` riesce al secondo tentativo, senza duplicare la riga.
2. Un job `media.stock` con ≥ 8 chunk completa senza `database is locked`.
3. `/ready` e `deploy-status` invariati dopo il fix.
4. Il ticket cita lo SHA del commit e il comando di verifica.

## Verifica

```bash
cd refactored
scripts/with-velox-auth bash -c \
  'curl -sS "http://127.0.0.1:8000/api/jobs/<id>" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'
# atteso: status SUCCEEDED e nessun "database is locked" in current_error
```

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

### Fatti verificati

- Il punto di scrittura è `uploadOneClip` in
  `internal/capabilities/assets/providers/stock/stockpipeline/extract/step_extract_clips_upload.go:120-131`;
  l'errore di `MarkArtifactPublished` è già avvolto in
  `core.ErrStockPublishArtifactFailed`.
- `internal/platform/sqlite/stockbatches/repository.go`, `MarkArtifactPublished`:
  `UPDATE ... WHERE id = ? AND status IN ('EXTRACTED','PUBLISHED')`. La chiamata è
  **idempotente**: un retry non duplica la riga e non richiede compensazioni.
- DSN: `internal/platform/sqlite/sqlite.go:48`
  (`_busy_timeout=5000&_txlock=immediate`), `SetMaxOpenConns(1)` alla riga 58.
- Un retry su busy esiste già: `internal/platform/sqlite/retention.go:282`
  (`execRetentionWithRetry`) con il predicato `isRetentionBusy` (riga 311).
  Conviene promuoverlo a helper condiviso, non scriverne un secondo.

### Passi (fix A + B insieme)

1. Nuovo file `internal/platform/sqlite/busy.go`:

   ```go
   // IsBusy reports whether the driver refused because another writer held the lock.
   func IsBusy(err error) bool

   // RetryOnBusy runs fn until it stops returning a busy error, the attempts are
   // spent, or the context ends.
   func RetryOnBusy(ctx context.Context, attempts int, backoff []time.Duration, fn func() error) error
   ```

   `execRetentionWithRetry` lo usa al posto del proprio loop, così il predicato
   resta uno solo.

2. `stockbatches/repository.go`, `MarkArtifactPublished`: avvolgere
   `r.db.ExecContext` in `sqlite.RetryOnBusy(ctx, 3,
   []time.Duration{100 * time.Millisecond, 300 * time.Millisecond, 900 * time.Millisecond}, ...)`.
3. Se anche l'ultimo tentativo è busy, restituire l'errore avvolto in
   `&retry.TransientInfrastructureError{Err: err}`: `runner_lifecycle.go:330`
   imposta `NextRetryAt` e il job va in `WAIT` invece di `FAILED`, senza perdere
   l'upload già fatto.
4. Metrica `stock_artifact_publish_busy_retries` (contatore, in
   `internal/platform/observability`), incrementata a ogni retry. Se resta a zero
   per giorni, l'ipotesi del lock era sbagliata.
5. Per confermare l'ipotesi 1 del ticket: loggare durata del checkpoint e
   dimensione del WAL (`jobs.db.sqlite-wal`) quando una scrittura attende più di 1 s.

### Test

In `internal/platform/sqlite/stockbatches/repository_test.go`:

1. Aprire un secondo handle sul file di test e tenere aperta una transazione
   `BEGIN IMMEDIATE`.
2. Chiamare `MarkArtifactPublished`: il primo tentativo prende `SQLITE_BUSY`, il
   retry riesce dopo il commit dell'altro handle.
3. Verificare che la riga sia una sola e che `status = 'PUBLISHED'`.

Più un test del predicato: `IsBusy(errors.New("database is locked")) == true`,
`IsBusy(errors.New("no such table")) == false`.

### Verifica

```bash
cd refactored
go test ./internal/platform/sqlite/... -run 'Busy|Publish' -count=1
go build ./...
```

Poi un job `media.stock` con almeno 8 chunk: `SUCCEEDED` e nessun
`database is locked` in `jobs.error`.

### Criterio di chiusura

Lo SHA del commit, il test del lock che riesce al secondo tentativo, e un job
reale con 8+ chunk `SUCCEEDED`. Se il retry non basta, la diagnosi passa
all'ipotesi 3 (transazione lunga) con i dati del log del passo 5.

### Esito (2026-12-13)

Aggiunti `internal/platform/sqlite/busy.go` (`IsBusy`, `RetryOnBusy`), usato da
`execRetentionWithRetry` e da `MarkArtifactPublished` (3 tentativi, 100/300/900
ms). Se resta busy, l'errore è `TransientInfrastructureError`, quindi il job va
in `WAIT` invece di `FAILED`. Contatore
`stock_artifact_publish_busy_retries_total` in `observability`. Test:
`TestRepository_MarkArtifactPublishedRetriesBusy` (secondo handle con lock,
publish riuscito al secondo tentativo, una sola riga `PUBLISHED`) e
`TestIsBusyPredicate`. Manca solo la prova su un job reale con 8+ chunk.
