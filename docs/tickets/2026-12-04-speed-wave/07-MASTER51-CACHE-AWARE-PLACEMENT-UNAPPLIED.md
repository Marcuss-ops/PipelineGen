# Ticket 07 — Placement cache-aware di Master 51

**Data:** 2026-12-04
**Priorità:** P1 — `remote_execution_ms` 60–98 s → 20–30 s attesi
**Stato:** DEPLOYED — certificazione live delle metriche e del relax ancora aperta.
**Ambito:** Master 51 / `DataServer` (fuori da `refactored/`)

## Problema

Il patch che tiene FINALIZE sullo stesso worker che ha eseguito PREPARE — quindi sul worker che ha già i sorgenti certificati nel proprio CAS — è scritto e testato, ma non risulta applicato. Ogni FINALIZE che finisce su un worker freddo ripaga il trasferimento dei sorgenti.

## Evidenza

1. Patch presente: `docs/tickets/structural-fixes-2026-12-03/patches/0002-master51-cache-aware-placement.patch`. Contiene, tra l'altro: `PlacementPinOriginPrepareFinalize` + `IsAutomaticPlacementPinOrigin`, `warmCacheScore`/`SelectWarmestWorker`, `RequiredAssetHashes`, relax del pin automatico quando il worker non è più eleggibile, e i test (`matcher_test.go`, `handler_placement_affinity_test.go`, `runtime_finalize_test.go`).
2. In questo workspace il file `RenderingGen/shared/contract/placement_pin.go` **non esiste** e non c'è una directory `DataServer/`: il codice del Master non è qui, quindi il patch non può essere già attivo.
3. L'effetto misurato ieri (`remote_execution_ms` 60–98 s sui longform) è compatibile con un FINALIZE che non riusa il CAS del PREPARE.

## Soluzione

1. Applicare il patch **nel repository del Master** (`DataServer`), non in `refactored/`: `git apply --3way docs/.../0002-master51-cache-aware-placement.patch` dal root di quel repo.
2. Verifica: `go build ./...`, poi `go test ./internal/placement/... ./internal/grpcserver/... ./internal/store/... ./internal/handlers/server/pipeline/...`.
3. Deploy su Master 51. Controllare nei log `[PIPELINE] runtime FINALIZE pinned to PREPARE worker` e che il pin sia **automatico** (un pin operatore non deve mai essere sovrascritto).
4. Sorvegliare il relax: se il worker pinnato sparisce, il pin deve decadere e il task tornare eleggibile, altrimenti un worker perso blocca FINALIZE per sempre. Il patch lo fa in `resolveAutoPlacementPin`; serve un test live che spenga il worker dopo il PREPARE.
5. Misurare `remote_execution_ms` e la percentuale di FINALIZE pinnati su 3 job.

## Criteri di accettazione

- ≥ 90% dei FINALIZE girano sullo stesso worker del PREPARE.
- `remote_execution_ms` p50 ≤ 30 s sui longform (baseline 60–98 s).
- Nessun task READY fermo per un pin automatico orfano (verifica: worker spento dopo PREPARE → il task viene ripreso entro un ciclo di placement).
- Un pin operatore esplicito resta intoccato (test presente nel patch).

## Esito verifica (2026-12-04)

Ricontrollato il workspace: `RenderingGen/shared/contract/placement_pin.go` non esiste e non c'è una directory `DataServer/`. Il patch `docs/tickets/structural-fixes-2026-12-03/patches/0002-master51-cache-aware-placement.patch` resta l'unico artefatto disponibile qui. Va applicato e testato **nel repo del Master**, poi deployato; nessuna modifica a `refactored/` può anticiparlo. La metrica da leggere resta `remote_execution_ms` p50 e la quota di FINALIZE pinnati sullo stesso worker del PREPARE.

## Aggiornamento operativo (2026-12-09)

Il blocco di repository/deploy del 4 dicembre è superato. Patch applicata nel repo Master, committata su `main` e rilasciata con immagine firmata:

- **Commit Master:** `34fa37ed9e9960f581422d149fa8aadbc4ee75c3` (`fix(placement): reuse prepared worker for finalization`).
- **Immagine:** `ghcr.io/marcuss-ops/velox-server@sha256:784fc04528a10e7fa753e7691b26d97825211dd1a50d51418abc7c4627f03170` (firma Cosign keyless verificata da GitHub Actions).
- **Identità al primo deploy di `0002`:** `/health` healthy con commit `34fa37ed9e9960f581422d149fa8aadbc4ee75c3`. Il successivo deploy `0001` include `0002`; l'identità live attuale è `/health.commit=2ca9c6ec8aaae5d4f8651d813ca7c29ac8293d03`, image digest `sha256:5db51b9d91f41bddbf0ba29dc33488b3d6571839dbce0e05d3cda3185ea3b9c1`, `/health/ready` ready con 11 check. `/health` non espone `git_dirty`; entrambe le immagini sono state costruite da checkout CI puliti.
- **Build/test del patch:** `go build ./...` e `go test ./internal/placement/... ./internal/store/... ./internal/handlers/server/pipeline/... ./internal/grpcserver/...` verdi; CI race shards e build/sign verdi.
- **Limite cluster:** il Master ha un solo worker connesso (`host_57_129_132_133`, host 57). Lo scoring cross-worker non è misurabile finché non è connesso un secondo worker; il pin PREPARE→FINALIZE resta misurabile.
- **Run live:** dopo il deploy non risultano tre longform completati per la misura. Il tentativo Totti (`job_1796847788922458856_13859cb8`) si è fermato nel Producer prima dell'handoff al Master: piano overlay rifiutato perché una componente colore era fuori da `[0,1]`. Il tentativo Garlasco (`job_1796847922695296151_77d92776`) si è fermato anch'esso prima dell'handoff, al segmento 30/90: il testo generato aveva 48 parole contro il minimo 54. Nessuno dei due produce un campione di placement; non è stato creato alcun task Master da queste run.
- **Worker gate per la rimozione remux Producer:** l'immagine live è `ghcr.io/marcuss-ops/velox-worker@sha256:ab1ca4ee6374bb4bfd6fcaaf7e85586cdc4409acbf4654bc78e4ab6b0bdca13e`, con revision label `9fe523188c24b3613f98c9148700afd4db2d7370`. La storia disponibile localmente non contiene `cf565186`, quindi l'ascendenza richiesta non è ancora provata. Nessun remux Producer è stato rimosso.

**Criteri ancora aperti:** 3 longform completati; stesso worker PREPARE/FINALIZE ≥90%; `remote_execution_ms` p50 ≤30s; test live di worker perso dopo PREPARE con riassegnazione entro un ciclo di placement. I test unitari del patch coprono il fallback del pin automatico orfano e la protezione del pin operatore, ma non sostituiscono il test live di perdita worker.
