# 01 — `database is locked` during a stock chunk publish

Stato: **APERTO** (diagnosi fatta, fix da scegliere)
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
