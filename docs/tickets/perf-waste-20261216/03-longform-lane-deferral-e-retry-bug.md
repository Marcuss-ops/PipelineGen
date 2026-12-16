# 03 — Lane longform = 1, deferral ogni 5 s e race sul `Retry`

**Data:** 2026-12-16
**Priorità:** P1 — è il rumore che nasconde i guasti e l'attesa tra episodi
**Area:** `refactored/internal/platform/config/jobs.go`,
`internal/capabilities/scripts/jobs/generation_handler.go`,
`internal/capabilities/scripts/jobs/longform_lane.go`,
`internal/capabilities/jobs/worker.go`,
`internal/platform/sqlite/jobs/lifecycle_aggregation.go`
**Spreco:** Lavoro ripetuto di scheduler/DB e log
**Stato:** APERTO

## Sintomo misurato (2026-12-16)

| Voce | Valore |
|---|---:|
| Eventi `job_deferred` oggi | **16.869** su 32 job |
| Job con più deferral | `garlasco_only_06` (2.426) |
| Warning `failed to requeue retry-wait job` | **250.745** |
| Dimensione di quei warning | **67,1 MB** = 54% del log pipelinegen di oggi (124 MB) |
| Step `worker.execution` creati oggi | ~17.370 |
| Step `post_writer_finalize` creati oggi | ~17.354 |
| `script_longform_max_concurrent` (default) | **1** (`internal/platform/config/jobs.go:236`) |
| `script_longform_retry_seconds` (default) | 5 |
| Stato malanga-03 / 04 / 05 | RUNNING / RETRY_WAIT / RETRY_WAIT |

Le tre cause si sommano:

1. la lane longform ammette un job per volta, quindi un episodio aspetta
   l'intero longform precedente;
2. ogni attesa rilancia il job in coda ogni 5 s, creando step e log a ogni
   giro;
3. più worker eseguono lo sweep di retry sullo stesso job: il primo lo
   porta a QUEUED, il secondo trova `QUEUED` e `Retry` risponde
   `retry: invalid status "QUEUED"` (riga 191), che il worker logga come
   warning perché non è `ErrTransitionConflict`.

## Evidenza nel codice (verificata)

- `internal/capabilities/scripts/jobs/longform_lane.go`: `TryAcquire` non
  blocca; `Release` non notifica nessuno.
- `internal/capabilities/scripts/jobs/generation_handler.go:106-119`:
  lane piena → deferral con `job.DeferredAfter(...)`.
- `internal/capabilities/scripts/jobs/generation_handler.go:299-303`:
  il deferral viene restituito prima di qualunque lavoro.
- `internal/capabilities/jobs/worker.go:472,565-593`: ogni worker chiama
  `requeueDueRetries` a ogni giro; ignora `ErrTransitionConflict` ma non
  l'errore `invalid status`.
- `internal/platform/sqlite/jobs/lifecycle_aggregation.go:178-205`:
  `Retry` fa `Get` + controllo status; se lo status è già `QUEUED` esce
  prima del CAS con l'errore non tipizzato.
- `internal/app/wiring/wire_script_usecases.go:188-193`:
  `SetLongformLane(cfg.Jobs.ScriptLongformMaxConcurrent, ...)`.

## Passo 0 — baseline (già misurata sopra)

Ripetere i conteggi sul DB in sola lettura:

```bash
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
 "select count(*) from job_events where type='job_deferred' and created_at >= '2026-12-16';"
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
 "select count(*) from job_steps where step_name='worker.execution' and created_at >= '2026-12-16';"
journalctl -u pipelinegen --since '2026-12-16 00:00' --no-pager -o cat \
 | grep -c 'failed to requeue retry-wait job'
```

## Passo 1 — correggere la race del `Retry` (nessuna modifica di stato)

In `internal/platform/sqlite/jobs/lifecycle_aggregation.go`, nel precheck
di `Retry`: se `j.Status == job.StatusQueued`, restituire
`job.ErrTransitionConflict` (il job è già stato rimesso in coda da un altro
worker o da un'altra chiamata; non è un errore di stato illegale). Il
worker già sopprime il log su `ErrTransitionConflict`
(`worker.go:585`). Il test esistente
`lifecycle_retry_cancelled_test.go` continua a coprire lo status non
ritentabile (es. RUNNING): verificare il valore usato in quel test e non
allargare la regola oltre `QUEUED`.

Aggiungere un test di regressione:

- due goroutine chiamano `Retry` sullo stesso job in `RETRY_WAIT`;
- una sola transizione `RETRY_WAIT → QUEUED` e un solo evento
  `job_queued`;
- una delle due riceve `ErrTransitionConflict` (o `nil` se si sceglie la
  variante idempotente) e **nessuna** riceve `invalid status`;
- il worker non logga `failed to requeue retry-wait job`.

Variante minima equivalente: in `Retry`, se lo status è `QUEUED`, restituire
`nil, job.ErrTransitionConflict`; non cambiare il caso `RUNNING/LEASED`.

## Passo 2 — togliere il polling a 5 s: notifica alla liberazione della lane

Obiettivo: quando la lane si libera, il longform in attesa riparte subito,
senza un giro di deferral ogni 5 s.

1. In `LongformLane.Release`, dopo aver rilasciato lo slot, invocare un
   callback opzionale `onRelease func()` (nil-safe).
2. In `GenerateJobHandler`, registrare il callback con un "risveglia i
   longform differiti": cercare tra i job `RETRY_WAIT` di tipo
   `script.generate` quelli il cui errore/differimento inizia con
   `"script longform lane busy"` e renderli subito riammissibili. Il punto
   di aggancio è il repository dei job già usato dal worker: aggiungere un
   metodo tipizzato (es. `RequeueDeferredLongform(ctx, reasonPrefix)`) che
   esegue lo stesso UPDATE `status='QUEUED'` di `Retry` solo per lo status
   `RETRY_WAIT`, senza precheck di stato, e chiama `r.queueChanged()`.
3. In `config.yaml` portare `script_longform_retry_seconds` da 5 a 30
   (o lasciarlo a 5 solo fino a quando la notifica non è attiva). Il valore
   resta un fallback di sicurezza; la notifica è la via principale.
4. Con la notifica attiva, ogni deferral non deve creare nuovi step
   `worker.execution`/`post_writer_finalize`: verificare in
   `worker_metrics.go` (creazione step `worker.execution`) e
   `worker_execution.go` (finalize) che un esito `OutcomeDeferred` non
   produca una nuova riga step; se la produce, saltarla o riusare la riga
   dell'attempt. Criterio: un job differito 10 volte crea al massimo 1-2
   righe step, non 10+10.

## Passo 3 — alzare la lane a 2 (dopo il ticket 02)

In `config.yaml` (sotto `jobs:`):

```diff
-  script_longform_max_concurrent: 1
+  script_longform_max_concurrent: 2
```

oppure via environment `VELOX_SCRIPT_LONGFORM_MAX_CONCURRENT=2`.
Condizioni:

- il ticket 02 ha dato almeno 3 corsie GPU stabili, oppure
  `localized_render_global_concurrency` ≥ 2;
- A/B su una coppia di episodi: il wall per episodio non peggiora più del
  10% e nessun lease scade (il motivo del limite a 1 era: tre job da 90
  scene saturavano Ollama e la GPU, 20-25 min per video e un lease scaduto).
- Non portare a 3 senza una nuova misura.

## Criteri di accettazione

- [ ] `Retry` su job già `QUEUED` non produce più `retry: invalid status`
      (test di concorrenza verde).
- [ ] Dopo un restart: `grep -c 'failed to requeue retry-wait job'` = 0 per
      una finestra con almeno un longform in coda.
- [ ] Deferral di un longform: un solo giro di registrazione step per
      tentativo (conteggio `worker.execution` e `post_writer_finalize`
      coerente con i job reali, non con i deferral).
- [ ] Lane a 2 attiva e provata su due episodi; nessun lease scaduto e
      wall per episodio stabile (±10%).
- [ ] `script_longform_retry_seconds` = 30 come fallback, notifica attiva.

## Verifica

```bash
# nessun warning nuovo
journalctl -u pipelinegen --since '10 minutes ago' --no-pager -o cat \
 | grep -c 'failed to requeue retry-wait job'

# deferral per job (atteso: vicino a 0 quando la lane si libera con notifica)
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
 "select count(*) from job_events where type='job_deferred' and created_at >= datetime('now','-10 minutes');"
```

## Rischi e rollback

- **Doppio requeue**: il metodo di notifica deve usare lo stesso UPDATE con
  `WHERE status='RETRY_WAIT'`; due chiamate concorrenti sono idempotenti
  (0 righe aggiornate).
- **Catena di callback**: `onRelease` non deve bloccare né chiamare il DB
  nella goroutine del worker che esegue il job; farlo in una goroutine
  dedicata o nel notifier.
- **Lane a 2**: contesa Ollama/GPU; rollback immediato a 1.
- **Rollback**: `script_longform_max_concurrent: 1`,
  `script_longform_retry_seconds: 5`, disattivare il callback con un flag
  di configurazione.
