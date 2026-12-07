# 26 — Final job: un asset clip non è risolvibile dal Master asset bridge

**Data:** 2026-12-06
**Area:** handoff `final_job` → Master / `master_asset_bridge`
**Impatto:** bloccante — il run r12 ha completato tutti i render locali ma il
Master ha rifiutato il piano con `asset not found`; nessun video pubblicato
**Stato:** RISOLTO E DISTRIBUITO (2026-12-07) — locatore V2 per task, fail-closed e verifica Objectstore pre-FINALIZE; r17b resta l'evidenza di produzione. Il fix `dd6d82b4` gira su Master 51 `1.4.56` / `71e2936b` e Worker `1f39a3f5` dal rollout 11:24–11:27 UTC (VeloxEditiingg `9dbb274a`).

## Sintomo

Run r12 (`job_1796580843322177430_824084d6`, run
`run_b6daefae-8170-4e5c-9de0-8b290777a3b2`) fallito in
`PUBLISHING_DOCUMENTS` / `ENQUEUE_FAILED`:

```
compiled render plan v2: resolve assets: asset 17:
failed to download velox asset 1ab722c570ce0cdddf4cedf2c88a751d3ce866011f5f5a0e6a171f6dadbf307b:
asset not found (source=master_asset_bridge)
```

Il Producer aveva preparato localmente 72 asset (`clip: 29`, `overlay: 43`) e
il piano compilato aveva 277 segmenti (`stock_bound: 205`). L'asset index 25
del producer log è `1ab722…`, `kind=video`, `role=clip`; il Master lo cerca nel
bridge per SHA e non lo trova.

## Cosa è già escluso

- Non è lo sfondo: il plate è `1n4AR…` / SHA `8c631988…` ed è stato risolto
  correttamente (`overlay status: background_resolved`, SHA
  `8c631988561ee1338716dfdf56896850fa67c2f54f229999eaa765e52b8c72c0`).
- Non è il piano overlay: 43 item compilati e 43 render completati.
- Il run r11 sullo stesso payload stock (senza il canvas plate) era arrivato
  al Master e aveva pubblicato il video.

## Causa probabile

Il binario costruito dal checkout `ce943d8` (con modifiche non committate) ha
cambiato il comportamento di pubblicazione/risoluzione degli asset
Objectstore del final job rispetto al commit di produzione `47daecd`. Il
Producer considera l'asset pubblicato (`prepared_locally`), ma il bridge del
Master non lo trova: la disponibilità dell'oggetto non è verificata sullo
stesso store/URL che usa il bridge.

## Fix proposto

1. Prima dell'enqueue remoto, verificare con HEAD ogni asset `role=clip`
   contro l'URL del bridge (non solo lo SHA locale), e pubblicarlo se manca.
2. Non firmare un riferimento “remote-only” senza una verifica di presenza
   esplicita quando il certificato proviene da una cache/run precedente.
3. Test di regressione: un asset locale certificato ma assente dal bridge deve
   essere ri-pubblicato prima del `final_job`, non lasciato arrivare al Master.
4. Riprodurre con un run dal checkout `ce943d8` e confrontare l'ordine/URI
   degli asset 17 e 25 con il run dal commit `47daecd`.

## Implementazione (2026-12-07)

Il difetto è stato chiuso su entrambi i lati, senza dipendere da una run
manuale:

1. **Worker — locatore per task.** `resolveCompiledRenderPlanAssets` legge
   `runtime_assets` e passa il `source_uri` HTTPS di ogni asset direttamente
   alla risoluzione (`withAssetSourceURI` in
   `RemoteCodex/native/worker-agent-go/internal/worker/source_locators.go`).
   `downloadVeloxAssetWithMetadata` usa quel locatore prima della mappa
   `w.sourceLocators`, che resta solo fallback legacy/prefetch. Un
   `FutureAssetPlan` perso o riordinato non può più mandare un frammento
   `role=clip` al `master_asset_bridge`.
2. **Worker — fail-closed.** Un asset non-Drive con `source_uri` dichiarato ma
   non HTTPS (o host fuori dalla allowlist del transferer) viene rifiutato con
   `declares a non-HTTPS direct source or a host outside the worker allowlist`;
   niente fallback silenzioso al bridge.
3. **Producer — esistenza prima di FINALIZE.**
   `VerifyFinalJobRuntimeAssetAvailability` esegue un HEAD per ogni asset
   diretto (deduplicato per SHA) contro l'Objectstore privato prima di
   `MasterPayloads`; un oggetto rimosso dallo sweeper TTL/LRU fa fallire
   l'handoff con l'id dell'asset, invece di firmare un link morto.
   `RenderedClipAssetRef` continua a pubblicare quando ha i byte locali; per
   gli asset remote-only non esistono byte da ri-pubblicare, quindi il
   criterio raggiungibile è il fail-closed prima del Master.

Test:

- `TestCompiledRuntimeDirectSourceURIsMapsAssetIdentities`,
  `TestResolveCompiledRenderPlanAssetsRejectsNonHTTPSDirectSource`,
  `TestAssetSourceURIPrefersTaskContext`
  (`RemoteCodex/native/worker-agent-go/internal/worker`).
- `TestVerifyFinalJobRuntimeAssetAvailabilityChecksDirectSources`
  (`internal/capabilities/scripts/finaljob`).
- Verifica: `go test ./internal/worker` PASS; `go build ./...`
  (VeloxEditiingg) PASS;
  `go test ./internal/capabilities/scripts ./internal/capabilities/scripts/finaljob ./internal/app/modules/script`
  PASS; `go build ./...` (refactored) PASS.

La run r17b resta l'evidenza di produzione sul binario mirato; il ticket non
dipende più da una run manuale per la parte di codice.

## Evidenza

- Log: `ops/jobs/albano_romina_20261206/submit-r12.log` (errore completo).
- Producer asset index 25: `1ab722…`, `role=clip` (journal 18:19:59).
- `final_job segment plan`: 277 segmenti, `prepared_locally=72`,
  `reasons={clip:29, overlay:43, stock_bound:205}`.
- r13/r14/r15/r16 usano lo stesso payload sul binario `47daecd` + fix
  dello sfondo; l'asset bridge `1ab722…` non è più stato il blocco.
- r17b: `job_1796584946542547978_b89578bf` SUCCEEDED, Master
  `job_77777a86fa8455b4`, 74 segmenti preparati; il payload di produzione
  completo è passato sul binario mirato. Resta da sanare la regressione del
  checkout `ce943d8` prima di considerare chiuso il ticket di codice.
