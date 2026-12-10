# 13 — Final job: `LEASE_EXPIRED` sul task lease del Master e renew

**Data:** 2026-12-10
**Priorità:** **P0** — blocca ogni final job più lungo di 30 minuti
**Area:** `VeloxEditiingg/DataServer` (claim, preparation gate, reaper) e
`refactored/internal/platform/remotejob` (classificazione e heartbeat)
**Stato:** **APERTO — richiede modifica e deploy del Master**

---

## 1. Perché questo ticket esiste

Il ticket 09 ha osservato:

```text
remote job job_234921ee2c890ebb is stale (status=RUNNING):
master preparation failed while runtime assets remain pending:
master-side lease TTL exceeded
```

La stringa `master-side lease TTL exceeded` non viene dal prepare TTL dei
runtime asset. Viene da un solo punto del Master:

```go
// DataServer/internal/store/sqlite_task_lease_expire.go
"LEASE_EXPIRED", "master-side lease TTL exceeded"
```

cioè `ExpireTaskLeaseAtomic`, il reaper della **lease del task**. La lease è
scritta da `ClaimNextReadyTask` con:

```go
// DataServer/internal/store/sqlite_task_lease_claim.go
const defaultTaskLeaseTTL = 30 * time.Minute
```

Il prepare TTL è un altro clock:

```go
// DataServer/internal/taskgraph/lifecycle.go
const DefaultRuntimeAssetsPrepareTTL = 45 * time.Minute
```

Quest'ultimo è già a 45 minuti in `origin/main` del Master (commit
`bfa794c5`, `fix(taskgraph): allow long worker preparation graphs`). Non
protegge però un task già `LEASED`/`RUNNING`: quando `lease_expires_at` passa,
il reaper chiude l'attempt con `LEASE_EXPIRED` anche se il job è ancora
`RUNNING` con `runtime_assets_pending=true`.

Il producer, dal canto suo, non ha nessun modo di rinnovare quella lease:
`internal/platform/remotejob/client.go` espone `PrepareJob` (`POST
/api/v1/jobs/pre`), `Finalize` (`POST /api/v1/jobs/{id}/finalize`), `Poll`
(`GET /api/v1/jobs/{id}`), `Attach`, `Cancel` (`DELETE /api/v1/jobs/{id}`), ma
nessun `Touch`/`Renew`.

## 2. Diagnosi da fare sul Master (prima di scegliere il fix)

Il Master live non gira su questo host e non è stato interrogato. Eseguire
queste query sul DB SQLite del Master (`DataServer/data/...`, percorso indicato
dal servizio) per rispondere a una domanda sola: **chi teneva la lease quando è
scaduta?**

```sql
-- 1. Task e lease del job fallito
SELECT task_id, status, attempt_number, worker_id, lease_id,
       lease_expires_at, created_at, updated_at
FROM tasks
WHERE job_id = 'job_234921ee2c890ebb'
ORDER BY created_at;

-- 2. Attempt chiusi dal reaper
SELECT task_id, attempt_number, worker_id, lease_id, status,
       error_code, error_message, completed_at
FROM task_attempts
WHERE task_id IN (SELECT task_id FROM tasks WHERE job_id = 'job_234921ee2c890ebb')
ORDER BY attempt_number, completed_at;

-- 3. Il worker era vivo e stava rinnovando?
SELECT worker_id, status, last_heartbeat, session_id
FROM workers
WHERE worker_id IN (
  SELECT DISTINCT worker_id FROM tasks
  WHERE job_id = 'job_234921ee2c890ebb'
);

-- 4. Il job aveva ancora asset pendenti al momento della scadenza?
SELECT job_id, status, dispatch_status, finalization_status,
       runtime_assets_pending, error, updated_at
FROM jobs
WHERE job_id = 'job_234921ee2c890ebb';
```

Esiti possibili e conseguenza:

| Esito | Significato | Fix |
|---|---|---|
| task `RUNNING`, worker con heartbeat fresco, `lease_renew_count=0` | il worker non rinnova la lease gRPC | fix del worker/RenderingGen, non del producer |
| task `LEASED`, nessun worker con heartbeat, asset pending | il task è stato reclamato troppo presto e lasciato in attesa | preparation gate: non reclamare finché gli asset non sono `PREPARED` |
| task `LEASED`, worker con heartbeat vecchio | worker morto/disconnesso | il reaper deve fallire subito il job, non lasciarlo `RUNNING` per 30m |
| `lease_expires_at` già nel passato al claim | orologio/DB incoerente | correggere il clock o il valore scritto al claim |

## 3. Fix raccomandato (in quest'ordine)

### Passo 1 — Non reclamare un task con asset runtime pendenti

Il gate in `DataServer/internal/grpcserver/preparation_gate.go` deve impedire
che un task con `runtime_assets_pending=true` entri in `LEASED`. Il claim
(`ClaimNextReadyTask` / query in `sqlite_task_lease_claim.go`) deve escludere
esplicitamente i task in attesa:

```sql
AND COALESCE(json_extract(ts.payload_json, '$.runtime_assets_pending'), 0) = 0
```

La stessa condizione è già usata dal dispatchable in
`shared/dispatchable/dispatchable.go`: va applicata anche al claim, non solo
alla selezione del dispatch. Se il task è già `LEASED` quando arriva il
FINALIZE, il gate deve rilasciare la lease e riportarlo `READY` invece di
lasciarla scadere.

Test da aggiungere in `DataServer/internal/store` (o nel package del claim):

- task con `runtime_assets_pending=true` → `ClaimNextReadyTask` non lo
  restituisce;
- task con asset `PREPARED` → viene restituito;
- task `LEASED` con asset pending e poi `PREPARED` → passa a `READY` e viene
  reclamato al tick successivo.

### Passo 2 — Rendere il task lease TTL configurabile (difesa in profondità)

Anche con il gate corretto, un render può durare più di 30 minuti. Sostituire
la costante con una configurazione validata:

```go
// config: task_lease_ttl, default 30m, minimo 15m, massimo 2h
// SQLiteTaskRepository.Options.TaskLeaseTTL
```

Punti da toccare:

- `DataServer/internal/config/config_types.go` e `config_defaults.go`;
- `DataServer/cmd/server/bootstrap*.go` (wiring del repository);
- `sqlite_task_lease_claim.go` e `sqlite_task_atomic.go` (le due scritture di
  `lease_expires_at`);
- `repository.go` (documentazione del campo).

Valore di produzione consigliato: **60 minuti**, con allarme se un task supera
`2 × TTL` senza renew. Il solo aumento del TTL non è una soluzione: un job da
90 minuti tornerebbe a fallire.

### Passo 3 — Renew esplicito, solo se il producer possiede la lease

Se la diagnosi della sezione 2 mostra che la lease è del **producer** (nessun worker
attivo), aggiungere un endpoint sul Master:

```http
POST /api/v1/jobs/{job_id}/lease/touch
Authorization: Bearer <stessa auth di FINALIZE>
Content-Type: application/json

{"expected_lease_id": "lease_...", "ttl_seconds": 1800}
```

Semantica vincolante:

- rinnova solo task non terminali (`LEASED` o `RUNNING`) del job;
- non resuscita una lease già scaduta: se `lease_expires_at <= now`, risponde
  `409 {"error":"lease_expired"}` e non scrive nulla;
- è idempotente: due touch ravvicinati restituiscono la stessa nuova scadenza;
- se il job è terminale risponde `409 {"error":"job_terminal"}`, che il
  producer **non** deve classificare come stale;
- restituisce `{"renewed":N,"lease_expires_at":"..."}`.

Registrare la route in `DataServer/internal/handlers/server/pipeline/routes.go`
sotto lo stesso gruppo M2M di `/finalize`, con handler in un nuovo
`job_lease_touch.go`; il metodo store deve essere transazionale e usare
`lease_id` come fencing token.

Nel producer:

- `remotejob.Client.Touch(ctx, jobID, leaseID)` verso il nuovo endpoint;
- ticker ogni `TTL/3` (20 minuti con TTL 60m) durante `AttachFinalJob`;
- stop immediato al terminale;
- `404`/`409 lease_expired` → `StaleJobError`; `409 job_terminal` → lettura
  dello stato, nessuna rotazione di identità;
- test con fake Master: scade dopo 3 tick, il touch la tiene viva; un touch su
  job terminale non ruota l'identità.

**Se la lease è del worker**, non aggiungere il touch del producer: il renew
corretto è il `TaskLeaseRenewal` gRPC già previsto dal worker. In quel caso il
fix è nel worker RenderingGen (heartbeat ogni TTL/3) e il producer deve solo
fallire velocemente quando il Master dichiara la lease persa.

### Passo 4 — Fail-fast al FINALIZE

Se il Master riceve FINALIZE per un job la cui lease è già scaduta, deve
rispondere subito con un codice distinto, non lasciare il job `RUNNING` con
`runtime_assets_pending=true`:

```json
{"error":"preparation_lease_expired","job_id":"...","expired_at":"..."}
```

Il producer lo mappa su `REMOTE_JOB_STALE` **senza** attendere il poll
successivo e archivia l'identità remota; il retry conserva gli artefatti
localizzati e riparte da `PUBLISHING_DOCUMENTS`.

### Passo 5 — Reap della vecchia identità

Solo dopo aver verificato che non c'è un worker attivo:

```bash
curl -sS -X POST "$MASTER/api/v1/jobs/job_234921ee2c890ebb/cancel" \
  -H "Authorization: Bearer $MASTER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"reason":"lease expired; superseded"}'
```

Verificare `status=CANCELED` (o `FAILED`) e che non resti `RUNNING` con asset
pendenti. Se il cancel non è disponibile, usare lo script di reaping del Master
e annotare qui il comando esatto.

## 4. Criteri di accettazione

- [ ] La query del passo 2 identifica la causa tra le quattro possibilità.
- [ ] Un task con `runtime_assets_pending=true` non viene reclamato.
- [ ] `task_lease_ttl` è configurabile e il valore di produzione è ≥ 60m.
- [ ] Esiste un renew (endpoint producer o gRPC worker) ogni `TTL/3`, con test
  che dimostra che il job non scade durante un render lungo.
- [ ] Un touch dopo la scadenza risponde `409 lease_expired` e non estende la
  lease.
- [ ] FINALIZE su lease scaduta risponde subito `preparation_lease_expired`.
- [ ] `job_234921ee2c890ebb` non è più `RUNNING`.
- [ ] Un final job da 67 render (>30m) arriva a `SUCCEEDED` senza
  `REMOTE_JOB_STALE`.

## 5. Deploy e rollback

Il fix richiede rebuild e deploy del Master (`DataServer`) e, se si aggiunge il
touch, del producer `refactored`. Il deploy del Master non è eseguibile da
questo workspace: il servizio non gira su questo host.

Rollback: riportare `task_lease_ttl` al valore precedente e disattivare il
ticker di touch con un flag; il fail-fast e il gate restano attivi perché sono
correttezza, non performance. Il vecchio job va comunque cancellato a mano.
