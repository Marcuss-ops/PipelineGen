# 06 — [P1] Fix atomico race `Retry` (`QUEUED` + `RUNNING`), notifica `LongformLane`, stop bomba DB da 1,04 GB (`JOB_CLAIMED`) e retention `jobs.db` + `api_requests.db`

**Data:** 2026-12-16
**Stato:** DEPLOYATO (2026-12-16): nuovo `pipelinegen` commit `164648f30` attivo con `RequeueDueRetries` atomico, singolo sweeper, `LongformLane.SetOnRelease`/`RequeueDeferredLongform`, `script_longform_retry_seconds=60`, zero step su deferral, eventi `JOB_CLAIMED`/`JOB_COMPLETED` slim, retention ridotte (`retention_plans.go`) e tetto journald 500 MB. `VACUUM` offline eseguito su `jobs.db.sqlite` e `api_requests.db.sqlite` (`quick_check=ok`); la riduzione di dimensione si osserva dopo il prossimo job `system.cleanup` con il nuovo binario. **Aggiornamento 19:20Z:** `system.cleanup` 18:51–18:52 girato col nuovo binario; dimensioni a 19:15Z: `jobs.db.sqlite` 2,49 GB, `api_requests.db.sqlite` 741 MB (riduzione non ancora visibile). **`script_longform_max_concurrent` non è in `config.yaml`: resta il default 1**, quindi l'attesa lane resta (pre-deploy: 34–107 min per job, max 294 min, 547 min su 15 job riusciti; malanga 05 v2 ha avuto 342 deferral in 34 min con il codice vecchio). Prossimo passo: alzare a 2 in `config.yaml`.
**Priorità:** P1 — **primo fix da applicare (sicuro e rapido)**: azzera 255.477 warning/giorno, 17.500 claim inutili, 1,04 GB di payload duplicati in SQLite e il lock contention su `/cancel` e `/full`
**Area:** `refactored/internal/platform/sqlite/jobs/lifecycle_aggregation.go`, `refactored/internal/capabilities/jobs/worker.go`, `refactored/internal/capabilities/jobs/worker_metrics.go`, `refactored/internal/capabilities/jobs/worker_execution.go`, `refactored/internal/capabilities/scripts/jobs/longform_lane.go`, `refactored/internal/capabilities/scripts/jobs/generation_handler.go`, `refactored/internal/platform/sqlite/retention_plans.go`, `/etc/systemd/journald.conf.d/velox.conf`
**Verdetto rispetto a `perf-waste-20261216/03` e `08`:**
- **Ticket 03 è VERO nei sintomi, ma il fix proposto è INCOMPLETO:** propone di gestire solo `j.Status == QUEUED` e *non toccare `RUNNING`*, ma nei log live di oggi **`11.362` dei `255.477` warning erano esattamente `retry: invalid status "RUNNING"`**!
- **Ticket 08 ha SBAGLIATO la diagnosi del DB da 2,45 GB per il 73%:** dà la colpa a `job_steps` (276,8 MB) + `job_events` (169,6 MB) = solo 18%, ma il vero `dbstat` dimostra che **`job_registry_events` è 1.298,9 MB (53%!)** — di cui **1.036,8 MB causati da UNA SOLA RIGA (`worker_metrics.go:104`) che copia l'intero payload JSON (36–100 KB) in `JOB_CLAIMED` ad ogni deferral ogni 5 secondi!** — e **`job_results` è 498,8 MB (20%)**. Inoltre Ticket 08 ignora completamente **`api_requests.db.sqlite` (755 MB = 729 MB + 25 MB WAL)**.

---

## 1. Evidenza forense verificata (2026-12-16)

### 1.1 Log reali `failed to requeue retry-wait job`
```text
244.115  retry: invalid status "QUEUED"
 11.362  retry: invalid status "RUNNING"
-------
255.477  warning (59,28 MB = 53,1% dei 111,7 MB totali del journal pipelinegen di oggi!)
```
In aggiunta, i 17.496 `job_deferred` di oggi hanno generato:
- `17.807` righe `running job` (6,62 MB)
- `17.804` righe `worker: post-writer finalization complete` (6,11 MB)
- `17.501` righe `job deferred — handing the attempt back without spending a retry` (5,91 MB)
- `17.488` righe `script_longform_deferred` (3,29 MB)
- `17.800` righe in `job_steps` (`worker.execution`) + `17.784` (`post_writer_finalize`) = **342,8 s di CPU/IO DB** sprecati!
- Totale rumore da soli deferral+retry oggi: **81,2 MB su 111,7 MB (73% dell'intero log di `pipelinegen`!!)**.

### 1.2 Dimensione reale di entrambi i DB SQLite (`dbstat`)
**`refactored/data/jobs/jobs.db.sqlite` (2,45 GB + 72 MB WAL — dati dal 2026-12-04, solo 12 giorni!):**
| Tabella | Dimensione | % DB | Righe | Causa esatta |
|---|---:|---:|---:|---|
| **`job_registry_events`** | **1.298,9 MB** | **53,0%** | 84.446 | **`JOB_CLAIMED`: 29.298 righe × 36,2 KB = 1.036,8 MB** (`worker_metrics.go:104` scrive `"payload": json.RawMessage(payload)`!) + `JOB_COMPLETED`: 3.612 righe × 60,9 KB = **214,9 MB**! |
| **`job_results`** | **498,8 MB** | **20,4%** | 12.169 | Media 41,5 KB/risultato, retention 30 giorni |
| `job_steps` | 276,8 MB | 11,3% | 143.237 | Gonfiata da 17.800+17.784 step/giorno da deferral |
| `job_events` | 169,6 MB | 6,9% | 178.941 | Gonfiata da 17.496 `job_deferred`/giorno (`retention_plans.go:59` cancella solo `type='progress'`, MAI `job_deferred`!) |

**`refactored/data/observability/api_requests.db.sqlite` (729 MB + 25 MB WAL — dati dal 2026-12-09, solo 7 giorni!):**
| Tabella | Dimensione | % DB | Righe | Causa esatta |
|---|---:|---:|---:|---|
| **`run_observability`** | **434,8 MB** | **59,6%** | 26.342 | `report_json` completo conservato per 7 giorni |
| **`run_report_snapshots`** | **162,0 MB** | **22,2%** | 53.524 | 2+ snapshot completi per run conservati per 7 giorni |

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Passo 1 — Eliminare la race `requeueDueRetries` alla radice (zero `QUEUED` e zero `RUNNING` warning!)
1. **NON rattoppare solo `StatusQueued` in `Retry()`:** `Retry()` è un'API di retry manuale (che accetta anche `FAILED`/`CANCELLED`). Lo sweep automatico dei worker deve usare un metodo atomico dedicato nel repository SQLite (`refactored/internal/platform/sqlite/jobs/lifecycle_aggregation.go`):
   ```go
   // RequeueDueRetries atomically transitions due RETRY_WAIT jobs to QUEUED.
   // Concurrent callers are safe: WHERE status = 'RETRY_WAIT' makes any race a
   // clean 0-row no-op, never an "invalid status" error.
   func (r *SQLiteStore) RequeueDueRetries(ctx context.Context, now time.Time, limit int) (int, error)
   ```
   - Eseguire dentro una transazione:
     1) Selezionare gli `id, retry_count, max_retries, deferred_until, updated_at` con `status = 'RETRY_WAIT'` (`LIMIT ?`).
     2) Filtrare in Go quelli dovuti (`jobscheduling.RetryDue(j, now)`).
     3) Per quelli con `retry_count >= max_retries`: chiamare `exhaustRetry`.
     4) Per gli altri: `UPDATE jobs SET status='QUEUED', progress=0, error='', worker_id='', lease_id='', lease_expiry=NULL, deferred_until=NULL, revision=revision+1, updated_at=? WHERE id=? AND status='RETRY_WAIT' AND revision=?`.
     5) Se `RowsAffected == 0`: **silenziosamente skip** (altro worker lo ha già spostato in `QUEUED` o `RUNNING`!), nessun errore, nessun warning!
     6) Se almeno 1 riga aggiornata: chiamare `r.queueChanged()`.
2. **Ancora meglio:** in `internal/capabilities/jobs/worker.go:472`, **non** far chiamare `requeueDueRetries` a tutti gli N worker in parallelo ad ogni giro del loop! Spostare lo sweep in **una singola goroutine sweeper** sul `Broker`/runner (1 tick/secondo, oppure risvegliata dalla scadenza minima `nextDue`), eliminando completamente N× query `SELECT ... WHERE status='RETRY_WAIT'` inutili!
3. **In `Retry()` manuale (`lifecycle_aggregation.go:190`):** se `j.Status == job.StatusQueued`, restituire comunque `job.ErrTransitionConflict` (copre eventuali doppio-click API).
4. **Test di regressione concorrente:** 8 goroutine chiamano `RequeueDueRetries` + `ClaimNext` contemporaneamente sullo stesso job `RETRY_WAIT` → esattamente 1 transizione `RETRY_WAIT → QUEUED → RUNNING`, **0 errori**, **0 warning** nei log (né `"QUEUED"` né `"RUNNING"`).

### Passo 2 — Notifica alla liberazione di `LongformLane` + zero step su `OutcomeDeferred`
1. In `refactored/internal/capabilities/scripts/jobs/longform_lane.go`:
   - Aggiungere `SetOnRelease(fn func())` (protetto da mutex); in `Release()`, dopo aver liberato lo slot, invocare `fn` in una goroutine dedicata (non bloccante).
2. In `refactored/internal/capabilities/scripts/jobs/generation_handler.go` + `wire_script_usecases.go`:
   - Registrare `onRelease` che chiama `repo.RequeueDeferredLongform(ctx, "script longform lane busy")` (singolo `UPDATE jobs SET status='QUEUED', deferred_until=NULL, revision=revision+1, updated_at=? WHERE status='RETRY_WAIT' AND type='script.generate' AND error LIKE ?` + `r.queueChanged()`).
3. In `refactored/config.yaml`: portare `script_longform_retry_seconds` da `5` a `60` (solo fallback di sicurezza, visto che `onRelease` sveglia immediatamente al millisecondo!).
4. In `refactored/internal/capabilities/jobs/worker_execution.go` e `worker_metrics.go`:
   - Quando l'handler restituisce `OutcomeDeferred`, **NON** creare le righe `job_steps` (`worker.execution` / `post_writer_finalize`) e **NON** scrivere `JOB_CLAIMED` in `job_registry_events` (o emettere `JOB_CLAIMED` solo dopo il pre-check di ammissione lane!).
   - Portare `script_longform_deferred` (`generation_handler.go:112`) e `job deferred` a livello `Debug` + contatore Prometheus `longform_lane_deferrals_total`.
5. **Solo dopo Ticket 01 + 02 + 04 (GPU libera e VRAM certificata):** valutare `script_longform_max_concurrent: 2` con A/B su 2 episodi (verificando che Ollama + GPU non scadano lease).

### Passo 3 — Disinnescare la bomba DB da **1,04 GB** in `worker_metrics.go:104`
1. In `refactored/internal/capabilities/jobs/worker_metrics.go:104`:
   - **PRIMA (1.036,8 MB in 12 giorni!):**
     ```go
     r.event(ctx, j.ID, "JOB_CLAIMED", map[string]any{"job_type": j.Type, "worker_id": workerID, "attempt_id": attemptID, "payload": json.RawMessage(payload)})
     ```
   - **DOPO (< 200 byte/riga!):**
     ```go
     r.event(ctx, j.ID, "JOB_CLAIMED", map[string]any{"job_type": j.Type, "worker_id": workerID, "attempt_id": attemptID, "payload_hash": j.PayloadHash, "payload_bytes": len(payload)})
     ```
     Il payload è **già persistito in `job_payloads`** (1 sola volta per job = 28 MB totali!). Duplicarlo in `job_registry_events` ad ogni claim era puro spreco da 1 GB!
2. Controllare anche `JOB_COMPLETED` nello stesso file (`worker_metrics.go`, oggi **214,9 MB**, media 60,9 KB/riga): sostituire il dump del result completo con `result_hash` + `result_bytes` + `duration_ms` (il risultato completo è già in `job_results`!).
3. **Impatto immediato:** le scritture giornaliere su `job_registry_events` calano del **99,4%** (da ~110 MB/giorno a < 0,6 MB/giorno!).

### Passo 4 — Retention reale per `jobs.db.sqlite` E `api_requests.db.sqlite` + Vacuum offline + Tetto journald
1. In `refactored/internal/platform/sqlite/retention_plans.go:41-85`:
   - `job_registry_events`: da `30 giorni` → **`7 giorni`** (sono eventi operativi di telemetria).
   - `job_events`: estendere la retention anche a `type IN ('progress', 'job_deferred')` con finestra **`7 giorni`** (oggi `job_deferred` non viene mai pulito!).
   - `job_steps`: da `30 giorni` → **`14 giorni`**.
   - `job_results`: da `30 giorni` → **`14 giorni`** (mantenendo `KeepLatestPerJob: true` per job recenti o comprimendo con zstd/gzip).
   - `run_observability` e `run_report_snapshots` (in `api_requests.db.sqlite`, oggi **597 MB in 7 giorni!**):
     - Evitare di scrivere `run_report_snapshots` durante `OutcomeDeferred` o su job non cambiati;
     - Ridurre `run_report_snapshots` retention a **`3 giorni`** e `run_observability` a **`5 giorni`** (o salvare `report_json` compresso gzip: JSON da 40 KB si comprime 10× → 4 KB!).
2. **Tetto journald** (`/etc/systemd/journald.conf.d/velox.conf`):
   ```ini
   [Journal]
   SystemMaxUse=500M
   SystemKeepFree=2G
   MaxRetentionSec=14day
   ```
   Applicare con `sudo systemctl restart systemd-journald` (oggi il journal occupa **1,0 GB**).
3. **Ridurre log HTTP ridondanti:** portare `Auth check` (23.978 righe, 5,05 MB) e `RequireAdminToken check` a `Debug` quando `has_credential=true` (tenere `Warn` solo su auth fallite!).
4. **Vacuum offline pianificato** dopo 1 ciclo di `system.cleanup` (seguendo `docs/operations/db-offline-vacuum-and-growth.md`) su **entrambi** `jobs.db.sqlite` e `api_requests.db.sqlite` per recuperare ~2,5+ GB di spazio e velocizzare le B-tree SQLite.

---

## 3. Criteri di accettazione

- [ ] `journalctl -u pipelinegen` su finestra con longform in coda: **0** `failed to requeue retry-wait job` (sia `QUEUED` che `RUNNING`).
- [ ] Un longform differito mentre un altro gira produce **0** righe `worker.execution` / `post_writer_finalize` e riparte in **< 1 s** alla fine del job precedente.
- [ ] `JOB_CLAIMED` e `JOB_COMPLETED` in `job_registry_events` pesano **< 500 byte/riga** (da 36 KB e 61 KB).
- [ ] Log giornaliero `pipelinegen` scende da **112 MB/giorno** a **< 20 MB/giorno**; `journalctl --disk-usage` ≤ 500 MB.
- [ ] Dopo cleanup + vacuum offline: `jobs.db.sqlite` < 300 MB e `api_requests.db.sqlite` < 150 MB; `POST /api/jobs/:id/cancel` p95 < 50 ms (da 5.505 ms).

---

## 4. Rischi e rollback

- **Qualche consumer legge `payload` da `job_registry_events`?** Verificare con `grep -rn 'job_registry_events\|JOB_CLAIMED' refactored/` prima di togliere il campo; il payload canonico è sempre in `job_payloads` (`jobs.id`).
- **Vacuum a caldo:** VIETATO; eseguire solo con `pipelinegen` fermo in finestra di manutenzione, dopo backup `sqlite3 .backup`.
- **Rollback:** ripristinare `script_longform_retry_seconds: 5` e rimuovere `/etc/systemd/journald.conf.d/velox.conf`.
