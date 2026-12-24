# TP-01 · Preflight fail-fast: probe reale di rotta e capability remote

**Stato:** PRONTO (codice+test; live da certificare)
**Priorità:** P0
**Area:** `internal/platform/remotejob/client.go`, `internal/app/modules/script/remote_final_job.go`, `internal/capabilities/script/handler_preflight.go`
**Evidenza:** 12 job `MEDIA_PREFLIGHT` del 23/12 hanno atteso in media **71,6 min** in coda e poi sono falliti in **0 secondi** con `REMOTE_CAPABILITY_MISSING: video_source_certification.v1`; i tre Whack100 sono arrivati a `PUBLISHING_DOCUMENTS` e sono morti su `POST /api/v1/jobs/pre → 404` perché il Master rispondeva con un binario diverso da quello che dichiarava `/api/v1/jobs/capabilities`.

[Indice della wave](00-INDEX.md) · Correlati: [TP-09](TP-09-allineamento-binario-route-capability.md), [TP-06](TP-06-guardia-retry-duplicati.md), [SG-04](../script-generate-20261220/04-preflight.md), [VS-16](../perf-generation-speed-20261222/00-INDEX.md)

## Problema

`CheckFinalJobCapabilities` (`internal/app/modules/script/remote_final_job.go`) si fidava dell'inventario JSON restituito da `GET /api/v1/jobs/capabilities`. Quell'inventario può dire il vero su un processo e mentire su un altro: il 23/12 il Master era partito con il binario PipelineGen invece di DataServer, quindi la rotta `POST /api/v1/jobs/pre` non era montata anche se la capability era dichiarata. Il cliente la chiamava comunque (`internal/platform/remotejob/client.go`) e il fallimento avveniva **dopo** tutto il lavoro locale.

Il gate era anche incompleto: `CheckFinalJobCapabilities` controllava la capability stock solo `if req.FinalJob && needsStock`, e non verificava né `/api/v1/jobs/pre` né `/api/v1/jobs/{id}/finalize` né `/api/v1/assets/prewarm` (che pure hanno prodotto 404 nella stessa sessione).

## Dove intervenire

- [`remotejob/client.go`](../../../internal/platform/remotejob/client.go) — nuovo `CheckFinalJobRoutes`
- [`remote_final_job.go`](../../../internal/app/modules/script/remote_final_job.go) — `CheckFinalJobCapabilities`
- [`client_route_probe_test.go`](../../../internal/platform/remotejob/client_route_probe_test.go)
- [`handler_preflight.go`](../../../internal/capabilities/script/handler_preflight.go) — punto in cui il verdetto remoto entra nel report di preflight
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh) — `VELOX_PREFLIGHT_ONLY=1` deve fallire prima del submit

## Soluzione passo per passo

1. **Probe side-effect-free della rotta PREPARE.** `CheckFinalJobRoutes` esegue `OPTIONS` su `/api/v1/jobs/pre` e su `/api/v1/jobs/route-probe/finalize` con il token M2M. `404` = rotta assente (`CapabilityUnavailableError{Code: "final_job_route_missing"}`), `405` = rotta presente con metodo diverso (accettabile, il metodo lo verifica la chiamata reale), errore di trasporto = `CapabilityProbeUnavailableError` (retryable, non verdetto di capability).
2. **Aggiungere `/api/v1/assets/prewarm` allo stesso probe.** Nella sessione è stato visto un 404 separato su prewarm; se non è montato il preflight deve dirlo. Non usare un `POST` con effetti: `OPTIONS` va bene anche lì.
3. **Chiamare il probe sempre quando `req.FinalJob` è vero**, anche se `needsStock` è falso. Oggi il fix del working tree lo fa: `if req.FinalJob { CheckFinalJobRoutes; if needsStock { CheckCapabilities(...) } }`. La capability dichiarata resta un secondo controllo, non il primo.
4. **Propagare il verdetto nel preflight API.** `handler_preflight.go` deve trasformare l'errore del probe in problema bloccante con codice typed (`FINAL_JOB_ROUTE_UNAVAILABLE`, `FINAL_JOB_CAPABILITY_MISSING`, `FINAL_JOB_PROBE_UNAVAILABLE`) e `retryable: false` per i primi due. Un preflight con problemi bloccanti deve uscire non-zero anche in `VELOX_PREFLIGHT_ONLY=1`.
5. **Non fidarsi della cache della capability inventory.** `readCapabilityInventory` usa una cache/singleflight: il probe di rotta deve essere eseguito a ogni preflight (è un `OPTIONS`, costa millisecondi) e non deve riusare un esito positivo vecchio dopo un riavvio del Master.
6. **Timeout e classificazione.** Usare `capabilityProbeTimeout` (già esistente) e non far diventare un timeout di rete un blocco definitivo: il messaggio deve dire "Master non raggiungibile", non "capability mancante", così l'operatore non cambia payload per un problema di rete.
7. **Test di replay.** Con un server di test che dichiara `overlay_projection_finalize` ma risponde 404 su `OPTIONS /api/v1/jobs/pre`, il preflight deve fallire in <1 s con `FINAL_JOB_ROUTE_UNAVAILABLE` e nessun submit. Con 405 o 400 il preflight deve passare il probe rotta.

## Test da aggiungere

- `client_route_probe_test.go`: 404 → `CapabilityUnavailableError` con `final_job_route_missing`; 405 → nil; risposta lenta oltre timeout → `CapabilityProbeUnavailableError`.
- `handler_preflight_test.go`: envelope longform valido + probe rotto → `Errors` non vuoto, `retryable: false`, nessuna chiamata a submitter.
- Test di wiring: `SubmitCircuitBreaker`/`submit-and-poll.sh` con `VELOX_PREFLIGHT_ONLY=1` esce non-zero e non accoda.

```bash
cd refactored
go test ./internal/platform/remotejob ./internal/capabilities/script ./internal/app/modules/script -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh ops/jobs/longform_batch_20261223/payloads/whack100_goodbye_forever_timeline_20261223-fx-chromatic.generate.json whack100
```

## Criteri di chiusura

- [ ] Un Master che dichiara la capability ma non monta `/api/v1/jobs/pre`, `/finalize` o `/assets/prewarm` viene rifiutato dal preflight in <1 s.
- [ ] Zero job accodati che falliscono in `MEDIA_PREFLIGHT` in 0 s per capability/rotta mancante.
- [ ] Errore di rete distinto da capability mancante (retryable vs non retryable).
- [ ] Test verdi e commit pushato; evidenza live: `/health` del Producer col nuovo commit e un preflight negativo registrato.

## Non fare

- Non usare `GET /api/v1/jobs/capabilities` come unica prova: quell'inventario è stato la causa dell'incidente.
- Non trasformare un timeout del probe in un blocco permanente del progetto.
- Non toccare la logica di retry del submit (è TP-06).

## Stato operativo — 2026-12-23

- Aggiunto il probe `OPTIONS` anche su `/api/v1/assets/prewarm` (`remotejob/client.go`), con test dedicato (`client_route_probe_test.go`).
- Corretto l'early return di `CheckFinalJobCapabilities`: un `FinalJob` clip-only ora esegue sempre il probe di rotta (prima lo saltava se `needsStock=false`), con test `TestFinalJobCapabilitiesRefuseAMasterWithoutPREPARERoute`.
- Wiring e preflight già presenti nel working tree; `go test ./internal/platform/remotejob ./internal/capabilities/script ./internal/app/modules/script` verde.
- Resta: deploy del Producer e un preflight negativo reale contro il Master 51.

**Evidenza live 2026-12-24 (server `d4daf1113`):** `/health` del Producer riporta `release_sha=d4daf1113`, `git_dirty=false`; `/ready` 200. Preflight negativo registrato: `VELOX_PREFLIGHT_ONLY=1 …finaljob-v18` → `ok:false` con `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`; preflight positivo `…finaljob-v21` e `whack100_arrested_v23` → `ok:true`. Resta da esercitare live il caso «Master senza rotta» (serve un Master di prova o un payload contro un master manomesso).

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
