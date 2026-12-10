# 16 — `active_key` dei job terminali blocca il replay del batch sottotitoli

**Data:** 2026-12-10
**Priorità:** **P0** — il job E2E resta al 95% e il batch non parte
**Area:** `internal/platform/sqlite/jobs`, `migrations/sqlite_jobs`,
`texttracks/fanout.go`
**Stato:** **RISOLTO nel codice**; richiede deploy e rerun E2E

---

## 1. Evidenza

Test E2E sul binario `64b69f24…` (fix 11 + 12):

```text
13:27:51  job_1796909271074282803_8f40a350 RUNNING
13:31:36  Extracting clips: 20/20 segments done (progress 95)
13:31:36  texttracks.fanout.enqueue_batch
          source_id=Q3FOSF662C0 chunk_index=0 item_count=10
13:31:36  texttracks.fanout.enqueue_batch.failed
          error="job: duplicate: failed to create job:
                 UNIQUE constraint failed: jobs.active_key"
13:31:36  texttracks.materialize batch fan-out failed
          (clips are committed; recover via backfill)
```

Il parent è rimasto `RUNNING` al 95% con `error=""`; nessun job
`asset.text.materialize` è stato creato. Il job è stato cancellato alle 13:44
per liberare la corsia.

La chiave in conflitto era già usata da un job **SUCCEEDED**:

```text
job_1796903144037872721_f078ee06  asset.text.materialize  SUCCEEDED
active_key=asset.text.materialize.batch:Q3FOSF662C0:0:fe51c1ee…
created_at=11:45:44  completed_at=11:51:44
```

## 2. Causa

Due definizioni di "attivo" non allineate:

- `FindActiveByKey` cerca solo `SCHEDULED, QUEUED, LEASED, RUNNING,
  FINALIZING`;
- l'indice `idx_jobs_active_key` è UNIQUE su **qualsiasi** `active_key != ''`,
  anche per `SUCCEEDED`, `FAILED` e `CANCELLED`.

Un job terminale trattiene quindi la chiave per sempre. Il replay dello stesso
batch (stessa sorgente, stesso chunk, stesso digest) non trova un job attivo,
prova a crearne uno nuovo e collide con l'indice. Il fan-out tratta l'errore
come warning perché le clip sono già committate, ma il parent aspetta un figlio
che non esiste e resta al 95% fino al timeout.

Lo stesso difetto colpisce ogni `active_key` content-addressed riusata dopo un
terminale: batch texttracks, enrich clip, provider sync.

## 3. Correzione

### 3.1 Indice coerente con la query

Nuova migrazione `migrations/sqlite_jobs/011_active_key_nonterminal.sql`:

```sql
DROP INDEX IF EXISTS idx_jobs_active_key;
CREATE UNIQUE INDEX idx_jobs_active_key
  ON jobs(active_key)
  WHERE active_key <> ''
    AND status NOT IN ('SUCCEEDED','PARTIALLY_SUCCEEDED','FAILED','CANCELLED');
```

Il job terminale conserva la chiave per audit, ma non partecipa più al fence:
due job **vivi** non possono condividere la chiave, un replay dopo la chiusura
sì.

### 3.2 Query allineata a `IsTerminal`

`FindActiveByKey` usa ora la stessa lista di stati terminali:

```sql
status NOT IN ('SUCCEEDED','PARTIALLY_SUCCEEDED','FAILED','CANCELLED')
```

Prima escludeva anche `WAITING_CHILDREN`, `RETRY_WAIT` e `INDEX_PENDING`, che
sono non terminali e possono ancora possedere la chiave: un secondo enqueue in
quelle finestre collideva con l'indice senza che la query lo trovasse.

### 3.3 Test

`internal/capabilities/jobs/active_key_terminal_test.go` applica le migrazioni
reali su un DB temporaneo e verifica:

- job `SUCCEEDED` con chiave `K` → un nuovo job con `K` viene creato;
- `FindActiveByKey(K)` restituisce il nuovo job, non il terminale;
- un secondo job vivo con `K` → violazione UNIQUE;
- il nuovo job passa a `SUCCEEDED` → `FindActiveByKey(K)` è `nil` e un terzo
  job con `K` viene creato.

Il fixture dell'indice in `internal/capabilities/jobs/service_test.go` è stato
allineato alla nuova definizione.

## 4. Verifica eseguita

```bash
go test ./internal/capabilities/jobs/ \
  -run TestActiveKeyReleasedWhenJobIsTerminal -count=1
# PASS
go test ./internal/capabilities/jobs/ ./internal/capabilities/jobs/queue/ \
  ./internal/platform/sqlite/jobs/ -count=1
# ok
go build ./...
# exit 0
```

`archcheck` sul working tree è rosso per una modifica concorrente di **una
riga** in `internal/platform/postgres/media/operator_inventory_queries.go`
(13.720 vs budget 13.719), non per questo fix. La verifica va ripetuta sul
commit pulito.

## 5. Criteri di accettazione

- [x] Un job terminale non blocca più l'enqueue con la stessa `active_key`.
- [x] Due job vivi non possono condividere la stessa `active_key`.
- [x] `FindActiveByKey` considera tutti gli stati non terminali.
- [ ] La migrazione `011` è applicata al jobs DB live al restart.
- [ ] Il rerun E2E `Q3FOSF662C0` crea il batch `asset.text.materialize` e
  arriva a `SUCCEEDED` senza restare al 95%.
- [ ] Il batch usa il pool da 4 worker del ticket 12 e il tail di delivery è
  misurato.

## 6. Rollback

Ripristinare l'indice precedente è possibile ma reintroduce il blocco: non è
un rollback sicuro. Se il nuovo indice causasse un conflitto imprevisto, la
migrazione inversa deve prima verificare che non esistano due job vivi con la
stessa chiave:

```sql
SELECT active_key, COUNT(*) FROM jobs
WHERE active_key <> ''
  AND status NOT IN ('SUCCEEDED','PARTIALLY_SUCCEEDED','FAILED','CANCELLED')
GROUP BY active_key HAVING COUNT(*) > 1;
```

Se la query è vuota, l'indice vecchio può essere ricreato senza perdita di dati.
