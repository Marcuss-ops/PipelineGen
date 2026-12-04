# Ticket 07 — Il patch cache-aware di Master 51 è pronto ma non applicato

**Data:** 2026-12-04
**Priorità:** P1 — `remote_execution_ms` 60–98 s → 20–30 s attesi
**Stato:** BLOCCATO — il codice del Master (`DataServer`/`RenderingGen/shared/contract`) non è in questo workspace; il patch non è applicabile né verificabile da `refactored/`.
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
