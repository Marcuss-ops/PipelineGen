# LF-06 · `ASSET_NOT_REGISTERED`: race di ammissione asset sul Master

**Stato:** IN CORSO (fix + test verdi, manca evidenza live) (mitigato da `client_admission.go`, manca la chiusura live e la copertura)
**Priorità:** P1
**Area:** final job handoff, ammissione media SSOT, retry
**Impatto:** 6 job falliti dal 23/12 (`finalized asset ... is not admitted`).

## Evidenza misurata

`job_1798007043635238359_c73ef861`:
```
stage=PUBLISHING_DOCUMENTS code=ASSET_NOT_REGISTERED
remote final job: remote job job_6c1ad5ee56d42dc1 ended FAILED:
finalized asset 758e5e24... is not admitted (asset_not_registered)
```
Il render è già riuscito; solo la scrittura asincrona Master→media SSOT non è visibile
nel momento del verdetto.

## Causa radice

- `internal/platform/remotejob/client_admission.go` esiste una retry (5 tentativi,
  backoff 500ms→8s, totale ~15,5 s) per `is not admitted` / `asset_not_registered`.
- Se l'ammissione Master richiede più di 15 s (coda outbox/indice) il job fallisce
  comunque; manca un'attesa configurabile e manca un errore tipizzato/classificato.
- Il preflight di `handler_preflight_stock.go` verifica la registrazione catalogo
  (`ASSET_NOT_REGISTERED`), ma non c'è una verifica reconcile lato Master.

## Soluzione file-per-file

### 1. Attesa configurabile e idempotente

`internal/platform/remotejob/client_admission.go`:
```go
const admissionMaxWait = 60 * time.Second // env VELOX_REMOTE_ADMISSION_WAIT
func (c *Client) waitAdmissionVisible(ctx context.Context, jobID, path string) (jobEnvelope, bool) {
    deadline := time.Now().Add(admissionMaxWait)
    delay := 250 * time.Millisecond
    for {
        st, err := c.statusOnce(ctx, path)
        if err == nil && !remoteAdmissionNotVisible(st.Error) && st.Status != "" {
            return st, true
        }
        if time.Now().After(deadline) { return st, false }
        select { case <-ctx.Done(): return st, false
        case <-time.After(delay): }
        if delay < 2*time.Second { delay *= 2 }
    }
}
```
Sostituire il for fisso a 5 tentativi di `failedPollResult` con `waitAdmissionVisible`.
Aggiungere:
```go
var ErrAssetAdmissionTimeout = errors.New("ASSET_ADMISSION_TIMEOUT")
```
e mapparlo in `internal/capabilities/scripts/runner_retry.go` come retryable
`class=transient` con deferral (non FAILED).

### 2. Metrica e visibilità

`internal/platform/observability/metrics_jobs.go`:
```go
AssetAdmissionRetriesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
    Name: "remote_asset_admission_retries_total",
    Help: "Retries waiting for asynchronous finalized-asset admission on the Master",
}, []string{"outcome"})
```
incrementare ad ogni retry e all'esito (`visible|timeout`).

### 3. Preflight/registrazione anticipata

`internal/capabilities/scripts/mediapreflight/media_preflight.go` (riga ~366, oggi
`no remote asset admission probe is wired`): collegare il probe `/api/v1/jobs/capabilities`
+ registrazione asset del Master per i soli asset stock e per i final-fragment pubblicati.
Se l'asset non è registrato, fail-fast 422 `ASSET_NOT_REGISTERED` con id e SHA.

## Test

1. `internal/platform/remotejob/client_admission_race_test.go`:
   - visibile al tentativo 7 (dopo ~20 s simulati) → SUCCEEDED;
   - mai visibile → `ASSET_ADMISSION_TIMEOUT` (deferral, non FAILED).
2. Test preflight: asset non registrato → 422 `ASSET_NOT_REGISTERED` prima del TTS.
3. Canary: latenza ammissione simulata 20 s → job SUCCEEDED.

## Criteri di chiusura

- [ ] 0 `ASSET_NOT_REGISTERED` su job nuovi per 7 giorni.
- [ ] `remote_asset_admission_retries_total{outcome="timeout"}` = 0 in produzione.

## Implementazione

Implementazione 2026-12-24: attesa ammissione configurabile (default 60s) e metrica `remote_asset_admission_retries_total`; test ammissione verdi.
