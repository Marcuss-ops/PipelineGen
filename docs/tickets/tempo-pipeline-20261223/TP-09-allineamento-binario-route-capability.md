# TP-09 · Allineamento binario / route / capability all'avvio

**Stato:** PARZIALE — lato Producer committato (`eb13b53e9`, probe rotte); self-check/deploy check sul Master 51 restano fuori `refactored/`
**Priorità:** P0
**Area:** Master 51 (`DataServer`, repo `VeloxEditiingg`), Producer (`refactored`), endpoint `/health`, `/ready`, `/api/v1/jobs/capabilities`
**Evidenza:** 23/12 il Master 51 era partito con il binario **PipelineGen** invece di **DataServer**: l'endpoint `/api/v1/jobs/pre` esisteva nel codice ma quel processo non lo serviva, mentre `/api/v1/jobs/capabilities` dichiarava `overlay_projection_finalize`. Tre job sono arrivati a `PUBLISHING_DOCUMENTS` prima del 404. Lo stesso giorno il Master è passato da v1.4.94 a v1.4.95 per un cambio di hash del piano dopo certificazione, e il Worker 57 era su v1.4.98.

[Indice della wave](00-INDEX.md) · Correlati: [TP-01](TP-01-preflight-probe-rotta-capability-remota.md), [TP-05](TP-05-ripubblicazione-per-sha.md)

## Problema

Il contratto tra Producer e Master era verificato solo a runtime, per giunta su una capability *dichiarata* e non sulle rotte *montate*. Inoltre non c'era un modo semplice di sapere quale binario/versione girava sul Master: la diagnosi del 404 ha richiesto di ispezionare il servizio e accorgersi dell'immagine sbagliata. Un deploy parziale o un unit systemd che punta a un eseguibile diverso dal previsto può ripetere l'incidente in qualsiasi momento.

## Dove intervenire

- Master 51 / DataServer: `main`/router, endpoint `/health`, `/api/v1/jobs/capabilities`
- Producer: [`client.go`](../../../internal/platform/remotejob/client.go) (probe e capability inventory)
- unit systemd / script di deploy del Master 51 (fuori `refactored/`, ma la verifica deve essere automatizzata)

## Soluzione passo per passo

1. **Identità del processo nell'health.** `/health` e `/ready` devono restituire `service` (es. `dataserver`), `version`, `git_commit`, `build_time`, `routes_hash` e `capabilities`. `/api/v1/jobs/capabilities` deve essere **generata dal router** (elenco delle rotte `/api/v1/jobs/*` realmente montate), non da una lista scritta a mano.
2. **Self-check all'avvio.** Il binario DataServer verifica di avere le rotte PREPARE/FINALIZE/prewarm montate e, se mancano, rifiuta di partire o degrada con `/ready` 503. PipelineGen non deve poter occupare la porta del Master con il contratto M2M.
3. **Deploy check automatizzato.** Lo script di deploy/aggiornamento del Master esegue dopo il riavvio: `GET /health` (versione attesa e commit), `OPTIONS /api/v1/jobs/pre` (non 404), `OPTIONS /api/v1/jobs/{id}/finalize`, `OPTIONS /api/v1/assets/prewarm`. Fallisce il deploy e allerta se uno di questi non torna. Lo stesso check gira in CI/release.
4. **Compatibilità versione Producer↔Master.** Il Producer dichiara la versione minima del contratto (`X-Velox-Contract-Version` o campo nel health); il Master rifiuta con errore chiaro se una chiamata richiede una versione che non implementa, invece di rispondere 404 generici.
5. **Gestione dell'hash del piano e versione.** Il finalizer v1.4.94 ha rifiutato come riuso di chiave idempotente un piano ricertificato (hash cambiato). Rendere esplicito che la chiave idempotente del final job include la versione/hash del piano e che un upgrade del Master non cambia l'hash a parità di input; aggiungere test di stabilità dell'hash tra versioni.
6. **Allineare Worker e Master.** Un controllo all'avvio del Producer (o preflight) legge `version` di Master e Worker e blocca/avvisa se il Worker non supporta la capability richiesta. Non aspettare il prefetch per scoprirlo.
7. **Eliminare il 404 di prewarm.** Verificare che `/api/v1/assets/prewarm` sia nel router del Master e coperto dal deploy check; il 404 visto nella sessione va riprodotto e chiuso.

## Test da aggiungere

- Master di test: `/api/v1/jobs/capabilities` coincide con l'insieme delle rotte montate (`/jobs/pre`, `/jobs/{id}`, `/jobs/{id}/finalize`, `/assets/prewarm`).
- Startup check: router senza `/jobs/pre` → `/ready` 503 e log esplicito.
- Deploy check: 404 su una rotta → script esce non-zero.
- Producer: health con versione incompatibile → errore typed prima di qualunque submit.

```bash
# dal repo del Master (VeloxEditiingg), eseguire dopo il deploy
curl -fsS https://<master>/health | jq .
curl -fsS -X OPTIONS -o /dev/null -w '%{http_code}\n' https://<master>/api/v1/jobs/pre
curl -fsS -X OPTIONS -o /dev/null -w '%{http_code}\n' https://<master>/api/v1/assets/prewarm
```

## Criteri di chiusura

- [ ] `/health` identifica servizio, versione, commit e rotte montate.
- [ ] `/api/v1/jobs/capabilities` è derivato dal router (test di coerenza verde).
- [ ] Nessun deploy Master può dirsi riuscito con `/jobs/pre` o `/assets/prewarm` a 404.
- [ ] Il Producer non accoda mai un job verso un Master con contratto/versione incompatibili.
- [ ] Evidenza live: health del Master 51 con versione e rotte; deploy check eseguito; 0 404 su PREPARE/prewarm nei job successivi.

## Non fare

- Non mantenere due elenchi di capability (manuale e derivato): il router è l'unica fonte.
- Non silenziare il 404 con un retry: un 404 di rotta è definitivo.

## Stato operativo — 2026-12-23

- Lato Producer: il probe di rotta copre ora `/api/v1/jobs/pre`, `/finalize` e `/api/v1/assets/prewarm` (TP-01, commit `eb13b53e9`).
- Ultimo controllo 23/12: nessuna modifica ulteriore in `refactored/`; il working tree principale contiene modifiche non committate di un'altra sessione (non di questa wave) e non è usato come evidenza.
- Resta (repo `VeloxEditiingg` / Master 51): `/health` con servizio+versione+commit+rotte, capability derivate dal router, self-check all'avvio, deploy check automatico, test di compatibilità versione.

**Evidenza live 2026-12-24:** `https://veloxmanager.duckdns.org/health` → `{"build_time":"1.4.100-2026-12-23T15:43:47Z","commit":"6cd028f68ec4cac81959b8ad2ae0be4094458dea","grpc":{…},"status":"healthy","version":"1.4.100"}`. Il commit `6cd028f6` è la testa di `origin/main` del repo Master (`VeloxEditiingg`), che monta `GET /api/v1/jobs/capabilities`, `POST/OPTIONS /api/v1/jobs/pre`, `POST/OPTIONS /api/v1/jobs/route-probe/finalize`, `POST/OPTIONS /api/v1/assets/prewarm` (`DataServer/internal/handlers/server/pipeline/routes.go`). Residuo reale: `/health` del Master espone solo `version/build_time/commit/grpc/status` — mancano `service`, `routes_hash` e `capabilities`; restano anche self-check all'avvio, deploy check automatico e test di compatibilità versione, nel repo `VeloxEditiingg`. Le rotte non sono probe-abili senza credenziali M2M (401 con token admin: `m2m_token_rejected`).

**Commit:** `-` (lato Producer in `eb13b53e9`) · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Master 51 `https://veloxmanager.duckdns.org/health` → HTTP 200, `version=1.4.100`, `commit=6cd028f68ec4`, `build_time=2026-12-23T15:43:47Z`.
- `/health` **non** espone `service` né `routes_hash`; `/api/v1/jobs/capabilities` risponde 401 senza M2M token. Restano aperti i criteri lato Master/Worker.


## Lato Master — 2026-12-24 (`VeloxEditiingg` commit `00c7802e`, rilasciato in v1.4.101 (`66b063d5`))

- `/health` e `/ready` espongono ora `service` (`dataserver`), `version`, `commit`/`git_commit`, `build_time`, `routes_hash`, `route_count`, `contract_version` e `capabilities` derivate dal router.
- `/api/v1/jobs/capabilities` include `routes`, `routes_hash`, `route_count`, `contract_capabilities` calcolati dal router montato (non più lista manoscritta).
- Self-check all'avvio: `/ready` fallisce con `required-routes` se mancano `POST /api/v1/jobs/pre`, `POST /api/v1/jobs/:id/finalize`, `POST /api/v1/jobs/route-probe/finalize`, `POST /api/v1/assets/prewarm`, `GET /api/v1/jobs/capabilities`.
- Deploy check fail-closed: `deploy/scripts/check-master-deploy.sh <base-url> [expected-commit]`.
- Compatibilità contratto: header `X-Velox-Contract-Version` non supportato → 422 `CONTRACT_VERSION_UNSUPPORTED`.
- Stabilità hash piano: test golden in `shared/contract/compiled_render_plan_v2_test.go` (hash canonico invariato al riordino asset).
- Resta la prova live sul Master 51 (deploy + `/health` atteso + 0 `source_uri_rejected`).

## Deploy live — 2026-12-24 (v1.4.101)

- Master 51 su `66b063d5` (`velox-server@sha256:a3114427...`): `/health` espone `service=dataserver`, `version=1.4.101`, `commit`, `routes_hash=06e5da079f51...`, capabilities dal router; `/ready` 12 check verdi.
- Worker 57 aggiornato via fleetctl (`velox-worker@sha256:8b0716f9...`): CONNECTED, HEALTHY, `software_version=v1.4.101`.
- `verify-master-deploy.sh` OK (401 = rotta montata, non 404).
- Resta il canary reale PREPARE → prefetch → FINALIZE.
