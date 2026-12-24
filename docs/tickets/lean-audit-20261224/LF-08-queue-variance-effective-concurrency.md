# LF-08 · Mura/Muri: attesa in coda p90 94 min e concorrenza effettiva 2 slot

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P1
**Area:** admission control, lane longform/verbatim, disk admission gate
**Impatto:** variabilità enorme del lead time; il flusso non è pianificabile.

## Evidenza misurata

- 105 job tra 23/12 00:00 e 24/12 08:40: attesa coda mediana 7 min, media 35 min,
  **p90 94 min**, max 222 min.
- Batch verbatim heavy 24/12 07:50 (3 job, 20 scene): nonostante `lane_capacity=4`,
  solo **2 job eseguono contemporaneamente**; i restanti restano `QUEUED` fino alla fine
  di un job (attese 1,2 s / 105,7 s / 170,6 s).
- `config.yaml`: `script_longform_max_concurrent: 2`, `script_verbatim_max_concurrent: 4`,
  `max_parallel_per_project: 16`.
- Il codice `acquireLongformLane` (`internal/capabilities/scripts/jobs/generation_handler.go`
  righe 178-230) acquisisce lane poi **diskGate**; se il gate nega, il job viene differito.
  Il motivo del rifiuto (disk admission) è loggato `Warn` ma non metrificato.

## Causa radice

1. La capacità della lane verbatim (4) non è la capacità reale: il collo di bottiglia è
   a valle (disk admission + worker slot). La coda non conosce questo vincolo.
2. Il `diskGate` (`internal/platform/diskbudget/gate.go`, wiring in
   `internal/app/wiring/wire_script_usecases.go:205-216`) ha una stima per job
   (`DiskAdmissionEstimateMB`) che limita di fatto a 2 job simultanei con il disco corrente.
3. Nessuna metrica per lane/attesa: `jobs_oldest_pending_seconds` e
   `job_run_queue_wait_seconds{job_type}` sono globali, non per lane; il report giornaliero
   non legge le lane.

## Soluzione file-per-file

### 1. Misurare prima di cambiare (pull)

`internal/capabilities/scripts/jobs/longform_lane.go` e `generation_handler.go`:
- `script_longform_lane_acquired` deve portare anche `disk_free_bytes`, `disk_required_bytes`;
- `script_longform_deferred` da `Debug` a `Info` con `reason` e `lane`;
- nuova metrica in `internal/platform/observability/metrics_jobs.go`:
```go
ScriptLaneWaitSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
    Name: "script_lane_wait_seconds",
    Help: "Queue wait for heavy script lanes by lane",
}, []string{"lane"})
```
misurata da `deferred_until - created_at` al claim.

### 2. Disk admission come decisione esplicita

`internal/platform/diskbudget/gate.go` e `internal/app/wiring/wire_script_usecases.go`:
- esporre `diskbudget_free_bytes` e `diskbudget_reserved_bytes` gauge;
- stimare `DiskAdmissionEstimateMB` per job **misurata** (vedi report: cache certificati,
  sinistri temporanei) e ridurla con cache content-addressed/cleanup automatico;
- attivare un backlog per lane (pull): il job in coda non riserva disco finché non è
  ammesso; la riserva parte al claim (già così) ma la stima deve essere allineata al
  consumo reale.

### 3. Capacità dichiarata = capacità reale

- dopo la misura, decidere configurazione:
  `script_verbatim_max_concurrent: 4` resta, ma va accoppiato al numero di slot effettivi
  (worker/disk).
- aggiungere in `config.yaml` documentazione del limite combinato
  `min(lane_capacity, disk_capacity, worker_capacity)` e un health check `/ready` che
  verifichi `diskGa` disponibile.
- esporre `jobs_queue_depth{type, lane}` e `jobs_oldest_pending_seconds{type, lane}`.

## Test

1. `longform_verbatim_lane_test.go`: con disk gate che concede 2 riserve, il terzo job
   resta QUEUED e la metrica `script_lane_wait_seconds` cresce.
2. Unit test `diskbudget` per nuove gauge.
3. Batch di 3 job verbatim heavy: attese misurate e p90 in report.

## Criteri di chiusura

- [ ] Metrica per lane visibile in `/metrics` e nel report giornaliero.
- [ ] Capacità effettiva pari alla capacità dichiarata (3 job heavy su 4 analizzati).
- [ ] p90 attesa coda < 30 min su una finestra di 7 giorni.

## Implementazione

Implementazione 2026-12-24: metriche `script_lane_acquired_total`/`script_lane_deferred_total` per lane e motivo; log deferral da Debug a Info con lane; test jobs verdi.
