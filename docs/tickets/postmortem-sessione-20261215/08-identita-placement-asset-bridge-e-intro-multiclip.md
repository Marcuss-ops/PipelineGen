# Ticket 08 — Identità multi-placement, `master_asset_bridge` (`asset not found`) e intro multi-clip di durate diverse

**Stato:** CODICE COMPLETATO — deduplica per placement/finestra, intro multi-clip, diagnostica `velox diagnose-asset` e gate pre-handoff `VerifyFinalJobRuntimeAssetAvailability` (con ripubblicazione oggettistica idempotente) sono presenti e coperti da test mirati. Resta la certificazione live end-to-end sul canarino Ep.01.
**Priorità:** P0 (corrompe o fa fallire l'handoff verso il worker Master all'85%)
**Area:** Final Job Handoff / Render Identity / Master Asset Bridge (`internal/capabilities/scripts/finaljob`, `internal/app/wiring/localizedrender`, `internal/capabilities/scripts/renderunits`)

---

## 1. Sintomo osservato ed evidenze

Tre guasti distinti ma collegati alla stessa area (identità degli asset nel passaggio Producer → Master) emersi in `codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`:
1. **Intro multi-clip con durate diverse (righe 5380, 26538–26560):** inserendo 5 clip in `intro.clip_ids` con finestre diverse (17→20s, 45→70s, 45→86s), `final_job_payload_builder.go` applicava la finestra della prima clip (45s) anche alla successiva da 70s, facendo fallire il job all'85% (`ENQUEUE_FAILED`).
2. **Collisione d'identità quando la stessa `clip_id` appare con finestre diverse (righe 31332, 55623, `final_job_handoff.go:101-177`):** `AppendFinalJobRuntimeAsset` e `appendFinalJobRuntimeAssetTyped` deduplicavano per `role + ":" + id` (ignorando `sha256`, `placement_index`, `source_in_ms`, `source_out_ms`). Due placement della stessa clip con tagli diversi collassavano su un unico artifact!
3. **`master_asset_bridge` `asset not found` (righe 19459, 21068):** sul terzo video (`Pedali clips_v2`), dopo aver sigillato e inviato il piano, il worker Master falliva durante `video.source.certify.v1` richiedendo l'asset `c39f…` via `master_asset_bridge` senza trovarlo (buco tra il locator HTTPS nel payload e ciò che il bridge remoto espone/risolve).

---

## 2. Causa radice

1. **Identità sottodimensionata:** il sistema trattava `clip_id` (identità della sorgente grezza) come se fosse l'identità del *placement renderizzato*, dimenticando che la stessa sorgente può comparire più volte con finestre `(source_in_ms, source_out_ms)` diverse e profili/overlay diversi.
2. **Deduplica per nome logico invece che per `(asset_id, sha256)`:** in `final_job_handoff.go`, due varianti renderizzate che condividevano lo stesso friendly ID ma avevano `sha256` differenti venivano scartate dalla mappa `seen[role+":"+id]`, lasciando il Master con riferimenti pendenti o sbagliati.
3. **Asimmetria di visibilità Producer vs Master Asset Bridge:** il Producer validava solo la presenza di un locator non vuoto nel piano (`finalJobSceneMediaLocator`), senza certificare che l'oggetto fosse realmente raggiungibile/pubblicato sull'object store o bridge letto dal Master durante `video.source.certify.v1` (e senza un percorso di auto-ripubblicazione idempotente in caso di oggetto locale presente ma non ancora esposto al Master).

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
L'identità di un render deve essere **univoca per placement e contenuto** lungo tutta la catena (`preflight → renderunits → renderqueue → localizedrender → final_job_handoff → Master`), e il confine Producer→Master deve avere un **contract check di raggiungibilità asset** prima del `FINALIZE`.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Identità univoca per placement e finestra (consolidare e certificare)
1. **Chiave di variante canonica (`RenderUnitKeyWithWindow`):**
   - Verificare che `internal/app/wiring/localizedrender/localized_render_request.go` e `internal/capabilities/scripts/runner_fixed_render.go` propaghino ovunque `(SceneID, ClipID, PlacementIndex, SourceInUS, SourceOutUS)` e usino `RenderUnitKeyWithWindow(...)` come chiave di lookup (mai solo `ClipID`).
2. **Deduplica su `(role, asset_id, sha256)` nell'handoff (`internal/capabilities/scripts/finaljob/final_job_handoff.go`):**
   - Mantenere la correzione applicata in `AppendFinalJobRuntimeAsset` e `appendFinalJobRuntimeAssetTyped` (coperta da `final_job_runtime_asset_dedupe_test.go`), così due varianti con stesso `asset_id` logico ma `sha256` diverso viaggiano entrambe nel manifest `FINALIZE`.
3. **Intro multi-clip con finestre eterogenee (`final_job_payload_builder.go`):**
   - Mantenere il calcolo per-placement (ogni clip della intro usa la propria finestra certificata e la somma delle finestre deve coincidere con la durata canonica, coperto da `final_job_fixed_multiclip_window_test.go`) ed esporre lo stesso controllo già in `/api/script/preflight` (parità preflight/builder).

### Fase B — Pre-handoff Asset Reachability & Auto-Republish verso `master_asset_bridge`
1. **Diagnosi strutturata (`cmd/velox/diagnose_asset.go` e `internal/capabilities/scripts/finaljob/final_job_asset_diagnose.go`):**
   - Portare su `main` il comando `velox diagnose-asset <asset_id>` che verifica in un colpo solo: record in PostgreSQL media, presenza nel CAS locale, SHA-256 sui byte locali, presenza/raggiungibilità sull'object store / `master_asset_bridge`.
2. **Gate pre-FINALIZE nel Producer (`internal/capabilities/scripts/final_job_source.go`):**
   - Prima di inviare `PREPARE`/`FINALIZE` al Master, eseguire una verifica `HEAD`/manifest di tutti i `RuntimeAssets` dichiarati nel piano contro lo stesso resolver/bridge che usa il Master:
     - se un asset è presente nel CAS locale con `SHA-256` integro ma assente sull'object store/bridge remoto, eseguire una **ripubblicazione idempotente** prima del submit (coperta da `final_job_objectstore_recovery_test.go`);
     - se manca sia localmente sia sul bridge, fallire `fail-closed` con `ErrFinalJobMissingRemoteAsset` elencando esattamente `asset_id`, `sha256`, `scene_id` e locator — **mai** sostituire silenziosamente la clip con un'altra!

### Fase C — Certificazione end-to-end
1. Eseguire i test mirati:
   ```bash
   go test -count=1 -run 'TestAppendFixedSegment|TestFinalJobRuntimeAsset|TestFinalJobObjectStore|TestFinalJobAssetDiagnose' ./internal/capabilities/scripts/finaljob/...
   ```
2. Sul canarino Ep.01, verificare che:
   - eventuali clip riutilizzate su finestre diverse producano due `RuntimeAsset` distinti con `sha256` e durata corretti;
   - l'intro multi-clip con durate differenti passi preflight, render e assemblaggio Master senza errori.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Test `final_job_fixed_multiclip_window_test.go`, `final_job_runtime_asset_dedupe_test.go`, `final_job_objectstore_recovery_test.go` e `final_job_asset_diagnose_test.go` tutti verdi su `main`. (eseguiti in questo working tree: `go test ./internal/capabilities/scripts/finaljob -run 'TestAppendFixedSegment|TestFinalJobRuntimeAsset|TestFinalJobObjectStore|TestFinalJobAssetDiagnose' -count=1`; da committare su `main`)
- [x] Pre-handoff verifica che ogni `RuntimeAsset` sia raggiungibile sul bridge/object store remoto (con ripubblicazione idempotente se locale ma non esposto). (`VerifyFinalJobRuntimeAssetAvailability` in `internal/app/modules/script/remote_final_job.go`; `ensureCertifiedFinalJobObjectStored`)
- [ ] Certificazione live su Ep.01 canarino: intro multi-clip + riuso sorgente con finestre diverse completati end-to-end con verifica nel piano finale e nell'MP4. (bloccata: richiede deploy e render reale)
