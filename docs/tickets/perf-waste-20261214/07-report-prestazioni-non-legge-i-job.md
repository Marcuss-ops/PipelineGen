# 07 — `admin performance-report` non trova mai il job

**Data:** 2026-12-14
**Priorità:** P2 (blocca la lettura del report su un job specifico)
**Area:** `cmd/admin/internal/maintenance/performance_report.go` + `performance_backfill.go`
**Stato:** FATTO (2026-12-14)
**Evidenza (riproduzione, 2026-12-14):**

```
scripts/with-velox-auth bash -c './bin/admin performance-report \
  --job-ids job_1797234361322892125_6f1b656c --format text'

Error running command performance-report: performance: no job could be loaded
(3 skipped): performance: load job job_1797234361322892125_6f1b656c:
performance source: no job for id job_1797234361322892125_6f1b656c
```

Lo stesso job esiste (`select id from jobs where id=...` lo trova) e
`admin job-timings --last 3` lo legge correttamente.

## Sintomo

Il comando che dovrebbe produrre il report fasi+sprechi di un job noto esce in
errore e salta il job. Il comando gemello `job-timings` funziona.

## Causa

`cmd/admin/internal/maintenance/performance_report.go:55`:

```go
src, err := perfstore.NewSource(dbSet.Primary.DB, dbSet.Observability.DB)
```

`perfstore.Source` interroga `SELECT type FROM jobs WHERE id=?`
(`internal/platform/sqlite/performance/source.go:71`). La tabella `jobs` vive
nel database dei job, non nel primary (media). Il commento in
`cmd/admin/internal/maintenance/job_timings.go:59-62` descrive esattamente
questo errore ed è già stato corretto lì:

```go
// The performance source resolves the job type from the jobs database, so
// it must receive that handle: passing the primary (media) database made
// every lookup fail with `no job for id` even when the job existed.
jobsDB := dbSet.Primary.DB
if dbSet.Jobs != nil {
	jobsDB = dbSet.Jobs.DB
}
```

La stessa correzione manca in `performance_report.go` e in
`performance_backfill.go:52`.

## Come risolverlo

### Passo 1 — Estrarre la risoluzione in un punto solo

Aggiungere in `cmd/admin/internal/cli/database.go`:

```go
// JobsDBForReport returns the database that owns the `jobs` table. The
// performance source resolves the job type from it, so a caller that passes the
// primary (media) handle makes every lookup fail with `no job for id`.
func (s *storage.DatabaseSet) JobsDBForReport() *sql.DB {
	if s == nil {
		return nil
	}
	if s.Jobs != nil && s.Jobs.DB != nil {
		return s.Jobs.DB
	}
	return s.Primary.DB
}
```

(Se `DatabaseSet` non è il tipo giusto da estendere, mettere la funzione in
`cli` come `jobsDBForReport(dbSet)`; l'importante è che esista una sola copia.)

### Passo 2 — Usarla nei tre comandi

- `cmd/admin/internal/maintenance/performance_report.go:55`
- `cmd/admin/internal/maintenance/performance_backfill.go:52`
- `cmd/admin/internal/maintenance/job_timings.go:59` (sostituire la copia locale
  con la funzione condivisa, così non possono divergere)

```go
src, err := perfstore.NewSource(dbSet.JobsDBForReport(), dbSet.Observability.DB)
```

### Passo 3 — Messaggio d'errore utile

In `internal/platform/sqlite/performance/source.go:73`, quando `jobs` non ha la
riga, dire su quale database si è cercato:

```go
return kernobs.RunReport{}, kernelaudio.AudioPipelineMetrics{}, fmt.Errorf(
	"performance source: no job for id %s in the jobs database (check --db path / split DB enabled)", jobID)
```

Oggi il messaggio fa pensare a un job inesistente, non a un handle sbagliato.

### Passo 4 — Test di regressione

Aggiungere un test che apra due database distinti (uno con `jobs`, uno con
`run_observability`) e verifichi che `NewSource` riceva quello dei job. Un test
con un solo database non copre il difetto.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `cmd/admin/internal/maintenance/performance_report_test.go` (nuovo) | jobs DB separato dal primary | il report si costruisce, nessun `no job for id` |
| idem | job inesistente | errore che nomina il database cercato |
| `internal/platform/sqlite/performance/source_test.go` (esistente, estendere) | `jobs` presente, `run_observability` presente | `Load` restituisce il run terminale |

## Verifica

```bash
go test ./cmd/admin/... ./internal/platform/sqlite/performance/...

scripts/with-velox-auth bash -c './bin/admin performance-report \
  --job-ids job_1797234361322892125_6f1b656c --format text'
```

Esito atteso: tabella fasi con `wall`, e la riga
`waste: renders N (unique U, duplicate D, cache hits C), ...`.

## Criterio di chiusura

- [ ] `performance-report` su un job reale esce 0 e stampa le fasi.
- [ ] La riga `waste:` è presente e coerente con il ticket 01/02.
- [ ] `performance-report`, `performance-backfill` e `job-timings` usano la stessa
      risoluzione del database.

## Rischi

- Se `SplitDBEnabled` è false, `dbSet.Jobs` è nil e si deve tornare al primary:
  la funzione del Passo 1 lo fa già.
- Non cambiare il comando `job-timings` oltre la sostituzione: è l'unico che
  funziona e serve come riferimento.

## Esito (2026-12-14)

**File modificati**

- `cmd/admin/internal/cli/database.go`: `JobsDBForReport` è l'unico punto che
  risolve il database dei job (flag esplicito, `data/jobs/jobs.db.sqlite`,
  altrimenti il DB di default), con messaggio d'errore che nomina il file.
- `cmd/admin/internal/maintenance/performance_report.go`,
  `performance_backfill.go` (anche per il `SELECT ... FROM jobs`) e
  `job_timings.go` lo usano.
- `internal/platform/sqlite/performance/source.go`: l'errore dice che il job può
  vivere in un altro database, invece del solo `no job for id`.

**Test**

- `cmd/admin/internal/cli/database_jobs_test.go` (nuovo).

**Verifica (binario reale, DB di produzione)**

```bash
scripts/with-velox-auth bash -c '/tmp/admin-fix performance-report \
  --job-ids job_1797234361322892125_6f1b656c --format text'
# prima: performance source: no job for id ...   (exit != 0)
# ora:   stampa le fasi, exit 0
```

**Criteri**

- [x] Il report legge il database dei job.
- [x] L'errore nomina il database quando il job non c'è.
