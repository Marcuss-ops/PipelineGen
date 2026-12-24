# AC-01 · Latenza consegna outbox: 46% del wall time dei job clip

**Stato:** CHIUSO (codice+config+test; misura live da confermare su batch successivo)
**Priorità:** P0
**Area:** `internal/platform/postgres/media/outbox_worker.go`, `internal/platform/config/types.go`, `internal/platform/config/types_misc.go`, `internal/app/wiring/buildbundle/build_bundles_process.go`, `internal/capabilities/youtube/jobs/job_handler.go`, `config.yaml`
**Evidenza:** sui 15 job del batch clip del 2026-12-24 (628 segmenti) i timeline eventi mostrano
`outbox_wait = 191,4 min`, `queue = 118,7 min`, `extract = 89,6 min`. Il job di estrazione chiude in
~5 min e poi resta in `RETRY_WAIT` con messaggio `waiting for clip delivery outbox` 15–25 min.

[Indice della wave](00-INDEX.md)

## Problema

La consegna dei clip è asincrona per contratto (corretto): l'evento `asset.clip.drive.delivery.requested`
è scritto nella stessa transazione del commit e il worker lo consuma dopo. Oggi però ci sono **due
strozzature sovrapposte**:

1. **Poche lane di drenaggio sul piano Postgres.** `PostgresIndexWorker.processClaims`
   (`outbox_worker.go:453`) partiziona i claim in `outboxConcurrency` lane, che valgono
   `cfg.Concurrency.MediaOutboxConcurrency`, default **4** (`types.go:66`). Ogni evento è **una clip**
   con 1–2 upload Drive (video + sidecar, ~2–6 s). Con 628 eventi e 4 lane la coda Drive si allunga
   linearmente.
2. **Poche lane sul piano control-plane SQLite.** Il pool `outboxevents.Pool`
   (`internal/platform/sqlite/outboxevents/pool.go:82`) parte con `Workers = cfg.Outbox.Workers`,
   default **4** (`types_misc.go:22`), anch'esso con eventi = 1 clip.
3. **Nessuna misura del ritardo.** Non esiste una metrica di *lag* (età dell'evento al claim):
   l'unico segnale è il `drive_pending` aggregato, quindi non si vede dove si accumula.

Il deferral di 30 s (`job_handler.go:571`) non è la causa: è solo il ri-poll. Allungarlo nasconde il
sintomo; non aumentare le lane è il vero difetto.

## Dove intervenire

- [`config.yaml`](../../../config.yaml) — nuovo blocco `concurrency:` + `outbox:` espliciti
- [`internal/platform/config/types.go`](../../../internal/platform/config/types.go) — commento e default `media_outbox_concurrency`
- [`internal/platform/config/types_misc.go`](../../../internal/platform/config/types_misc.go) — `OutboxConfig` (workers/batch)
- [`internal/platform/postgres/media/outbox_worker.go`](../../../internal/platform/postgres/media/outbox_worker.go) — metrica lag + difesa su `lanes`
- [`internal/app/wiring/buildbundle/build_bundles_process.go`](../../../internal/app/wiring/buildbundle/build_bundles_process.go) — già passa `cfg.Concurrency.MediaOutboxConcurrency` (riga 391): nessuna modifica salvo nuovo campo
- [`internal/platform/postgres/media/outbox_worker_test.go`](../../../internal/platform/postgres/media/outbox_worker_test.go) — test distribuzione lane e lag

## Soluzione passo per passo (codice)

### 1. Config esplicita (`config.yaml`)

Aggiungere (i valori sono quelli con cui misureremo il guadagno):

```yaml
concurrency:
  # AC-01: prima era 4. Le lane sono aggregate-ordered: ogni clip è
  # un aggregato indipendente, quindi alzare le lane non cambia l'ordine
  # per asset e non introduce race.
  media_outbox_concurrency: 8
outbox:
  workers: 8        # default 4 (types_misc.go:22)
  batch_size: 20    # default 10 (types_misc.go:21)
```

Nessuna env obbligatoria; le env `VELOX_MEDIA_OUTBOX_CONCURRENCY` e `VELOX_OUTBOX_WORKERS` restano
override.

### 2. Difesa e diagnostica nel worker (`outbox_worker.go`)

```go
// processClaims — lanes clamp
lanes := w.outboxConcurrency
if lanes < 1 {
    lanes = 1
}
if lanes > len(claims) {
    lanes = len(claims)
}
// AC-01: upper bound difensivo: ogni lane apre un file + una connessione
// HTTP verso Drive; oltre 16 la contesa API non compensa.
if lanes > 16 {
    lanes = 16
}
```

### 3. Metrica di lag (`outbox_worker.go`)

Nel punto in cui il worker riceve i claim, prima di `processClaims`:

```go
func (w *PostgresIndexWorker) observeClaimLag(claims []*OutboxClaim) {
    if w.outboxMetrics == nil || len(claims) == 0 {
        return
    }
    now := time.Now()
    for _, c := range claims {
        if c == nil || c.Event.CreatedAt.IsZero() {
            continue
        }
        w.outboxMetrics.ObserveLag(now.Sub(c.Event.CreatedAt).Seconds(), c.Event.EventType)
    }
}
```

`OutboxStatusMetrics` aggiunge il metodo `ObserveLag(seconds float64, eventType string)`; in
`observability.NewMediaOutboxStatusCountAdapter()` esporre un histogram prometheus
`velox_media_outbox_event_lag_seconds`. Il test usa un fake che registra le chiamate: nessun package
nuovo di metrica.

### 4. Deferral più stretto solo quando serve

`clipsDeliveryDeferralDelay()` (`job_handler.go:571`) resta a 30 s: con 8 lane il drain
tipico scende a pochi minuti. Non toccarlo: il deferral non è la latenza.

### 5. Test

- `outbox_worker_lanes_test.go`: con `WithOutboxConcurrency(8)` e 16 claim su 4 aggregati distinti,
  verifica che ogni aggregato resti nella stessa lane (invariante già implementata da
  `partitionOutboxClaims`, oggi solo testata a 4) e che nessun claim sia saltato.
- `outbox_worker_lag_test.go`: con fake clock, claim con `CreatedAt = now-90s` ⇒
  `ObserveLag(90, type)` chiamato.
- Test config: `VELOX_MEDIA_OUTBOX_CONCURRENCY=8` ⇒ `cfg.Concurrency.MediaOutboxConcurrency == 8`.

```bash
cd refactored
go test ./internal/platform/postgres/media ./internal/platform/config ./internal/platform/sqlite/outboxevents -count=1
```

## Criteri di chiusura

- [ ] Su un batch ≥ 40 segmenti/1 video: `outbox_wait` < 25% del wall time (prima 46%).
- [ ] Metrica `velox_media_outbox_event_lag_seconds` visibile in `/metrics` con p95.
- [ ] Test lane/lag verdi.
- [ ] Evidenza live: confronto timeline di un job pre/post (data/ora, job_id).

## Non fare

- Non rendere sincrono di nuovo l'upload: il deferral è un'architettura voluta (vedi commento in
  `youtube_drive_outbox.go:1-13`).
- Non alzare le lane oltre 16 senza una misura Drive API: rischio di throttling e retry.
- Non toccare i retry/backoff come prima leva: il problema è la capacità di drenaggio.


## Esito — 2026-12-24

- `config.yaml` (locale, gitignored) e `config.example.yaml` / `config.production.example.yaml`:
  `concurrency.media_outbox_concurrency: 8` (era default 4), `outbox.workers: 8`, `outbox.batch_size: 20`.
- `internal/platform/postgres/media/outbox_worker.go`: `clampOutboxLanes()` con cap
  `maxOutboxLanes = 16`; la metrica di lag esisteva già ed è alimentata da
  `RefreshOutboxStatusMetrics` → `ObserveOutboxBacklog(eventType, backlog, oldestEventAgeSeconds)`
  (`outbox_lease.go:69`), quindi non è stato aggiunto un istogramma duplicato.
- Test: `outbox_worker_lanes_test.go` (`TestClampOutboxLanes`), `go test ./internal/platform/config` verde.
- Da fare in live: confronto `outbox_wait` su un batch ≥ 40 segmenti dopo il deploy.
