# 12 — VeloxEditiingg Master 51 & Worker 57: consolidare e deployare i fix di capacità, fasi e concorrenza globale

**Data:** 2026-12-11  
**Priorità:** **P0** (rimuove blocchi di throughput reali su Master 51 e Worker 57: `wg.Wait()` delivery, executor mal classificati, `activeRender` bloccato in upload, HTTP pool a 2 connessioni)  
**Wave:** Wave 3 — Eliminazione delle attese (Master Checklist #16, #17, #18 e #22)  
**Repo & Revisione verificata:** `VeloxEditiingg` `branch=integration/20261211`, `HEAD=0f9c77c9c1` vs `origin/main=64e75661c7`  
**File esatti:**
- `VeloxEditiingg/DataServer/internal/deliveries/runner.go` (righe 124–126, 212, 240, 303–387)
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/worker/worker_capacity.go` (righe 40–49, 97–112)
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/worker/task_execution.go` (righe 71–346)
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/worker/asset_transferer.go` (righe 324–336, 376–386) & `asset_transfer_http.go` (righe 8–13)
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/worker/lease_renewal.go` (righe 22–72)  
**Stato:** `BLOCKED-ESTERNO (repo operativo non presente in questo workspace; la copia locale non operativa è stata eliminata su richiesta. 2 test, merge/push, deploy 51/57 e budget sotto carico restano da eseguire nel checkout operativo.)`

---

## 1. Sintomo & spreco misurato

Su `origin/main` (`64e75661c7`) e sui binari **attualmente in esecuzione** su Master 51 (`8130cb57`) e Worker 57 (`f7825766`), 4 blocchi di capacità tengono ferme le risorse GPU/assembly:

1. **`DeliveryRunner` (`runner.go`)**: `tick()` reclama un batch e si blocca su `wg.Wait()` finché anche l'ultimo upload lento del batch non termina → nessuna nuova consegna può partire mentre una singola consegna è in coda/lenta.
2. **Classificazione executor versionati (`worker_capacity.go:102,107`)**: confronto substring con lunghezza off-by-one (`executorID[:14] == "asset_prefetch@"` e `[:16] == "artifact_publish@"` — 14 vs 15 e 16 vs 17 caratteri, sempre `false`!) → gli executor versionati cadono in `PhaseRender` rubando slot di rendering!
3. **`activeRender` trattenuto durante l'upload (`task_execution.go:87-94, 188-232`)**: `concurrencyLimiter` viene rilasciato prima di `uploadTaskOutputs`, ma `decrementPhase(taskPhase)` resta nel `defer` finale → `activeRender` rimane occupato per tutto l'upload bloccando il claim del render successivo!
4. **HTTP diretto senza pooling (`asset_transferer.go:376`)**: `assetTransferRequestForSource` usa `http.DefaultTransport` (2 connessioni idle per host) invece di `assetTransport` (`MaxIdleConnsPerHost: 64`, HTTP/2).

**Importante:** tutti e 4 i fix **esistono già** nel branch locale `integration/20261211` (`0f9c77c9c1`) — **NON riscrivere una seconda versione!** Restano però 2 unit test mancanti, il ripristino del fix O(n) del [ticket 05](05-placement-tag-remux-and-worker-on-regression.md), il commit dei 2 file dirty del [ticket 11](11-velox-promote-and-direct-assembly-enforce.md), il push su `origin/main` e il deploy su 51/57.

---

## 2. Evidenza verificata nel codice (`integration/20261211` vs `origin/main`)

| Area | `origin/main` (`64e75661c7`) | `integration/20261211` (`0f9c77c9c1`) | Residuo verificato |
|---|---|---|---|
| `DeliveryRunner` | `wg.Wait()` blocca `tick()` | `inFlight` + `inFlightCount` + `free := cap(r.sem) - inFlightCount`, return immediato (`runner.go:303-362`), lease renewal preservato (`335-350`), 3 test verdi | Merge su `main` + deploy Master 51 |
| `classifyExecutor` | `[:14] == "asset_prefetch@"` / `[:16] == "artifact_publish@"` (sempre `false`) | `strings.HasPrefix` (`worker_capacity.go:102,107`) + `VideoSourceCertification`/`VideoPrepareWindow` → `PhasePrefetch` (`104-106`), 2 test verdi | Merge su `main` + deploy Worker 57 |
| `activeRender` + lease | `decrementPhase` solo nel `defer` finale | Rilascia sia `concurrencyLimiter.Release()` (`188-191`) sia `decrementPhase(taskPhase)` (`197-200`) prima di `PhasePublishing` (`214`) e `uploadTaskOutputs` (`232`); `leaseRenewLoop` (`lease_renewal.go:22-72`) mantiene il rinnovo lease fino a termine | **Manca unit test diretto su `executeTask`** che verifichi `activeRender` decrementato prima di `uploadTaskOutputs` + lease attiva durante upload |
| HTTP direct transport | `&http.Client{Timeout: 2m}` (`DefaultTransport`) | `Transport: assetTransport` (`asset_transferer.go:376`, 128 idle / 64 per host / HTTP2) | **Manca assertion in `asset_source_direct_test.go`** su `client.Transport == assetTransport` |

---

## 3. Causa radice

Il branch `integration/20261211` ha integrato i 6 commit di performance sopra `origin/main`, ma non è stato ancora portato a `main` né distribuito su Master 51 / Worker 57 (blocco SSH registrato in `perf-audit-20261210/34`), e la copertura di test su 2 dei 4 fix è solo indiretta.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Aggiungere i 2 test unitari mancanti su `integration/20261211`

1. **`RemoteCodex/native/worker-agent-go/internal/worker/task_execution_phase_test.go`** (nuovo test):
   - `TestExecuteTask_ReleasesActiveRenderBeforeUploadAndKeepsLease`:
     - Inietta un fake executor che termina subito e un fake uploader bloccato su un channel `uploadStarted` / `releaseUpload`.
     - Quando `uploadStarted` scatta (siamo dentro `uploadTaskOutputs`):
       - verificare `w.activeRender.Load() == 0` (slot render già libero per il task successivo!);
       - verificare `w.operationalPhase(taskID) == PhasePublishing`;
       - verificare che `w.SnapshotActiveTaskLeases()` contenga ancora il `taskID` (lease viva fino al termine dell'upload!).
     - Chiudere `releaseUpload`, attendere fine `executeTask` → verificare `PhaseDone` e rimozione lease.
2. **`RemoteCodex/native/worker-agent-go/internal/worker/asset_source_direct_test.go`**:
   - Aggiungere test `TestAssetTransferRequestForSourceUsesPooledAssetTransport` che ispeziona il `*http.Client` creato da `assetTransferRequestForSource` (o un helper `directSourceHTTPClient()`) e asserisce `client.Transport == assetTransport`.

### Passo 2 — Consolidare il branch `integration/20261211` in una release pronta per `main`

Verificare che su `integration/20261211` siano presenti **tutti** questi commit prima del merge fast-forward/PR su `main`:
1. Commit dei 2 file dirty (`preparation_gate.go` + `jobs_repository_transitions.go`, [ticket 11](11-velox-promote-and-direct-assembly-enforce.md)).
2. Ripristino validazione O(n) + benchmark (`video_assemble_copy.go`, [ticket 05 Fase A](05-placement-tag-remux-and-worker-on-regression.md)).
3. I 2 nuovi unit test del Passo 1.
4. Esecuzione completa di `make -C VeloxEditiingg verify BASE_REF=origin/main` (Go race + arch + SQL ratchet + C++ CTest + Docker build).

### Passo 3 — Deploy congiunto Master 51 + Worker 57 (senza uccidere job attivi)

1. Verificare su Master 51 che non ci siano job longform attivi (`running_jobs == 0`), oppure mettere in drain ordinato.
2. Pushare `VeloxEditiingg` `main` su `origin/main` e annotare lo SHA di release.
3. Deployare **prima** Master 51 (`DataServer`), verificare `/health` (nuovo SHA) e smoke test Level-D.
4. Deployare **subito dopo** Worker 57 (`worker-agent-go`), verificare heartbeat con `publisherActive` separato da `renderActive` e `PrefetchMaxConcurrent=6`.

### Passo 4 — Verifica concorrenza globale CPU / GPU / I/O (§7.1 + Master Checklist #22)

Non alzare tutti i limiti insieme. Misurare e fissare il budget coordinato sui 3 pool del Worker 57 durante un longform reale da 30+ minuti:
- **Render / Assembly pool:** riservare priorità I/O e CPU all'assembly (`video.assemble.copy.v1`).
- **Prefetch / Download pool (`PrefetchMaxConcurrent=6`):** assicurarsi che il download in foreground (asset del job attivo) abbia precedenza stretta rispetto al prewarm speculativo `t=0` ([ticket 14](14-prewarm-t0-certification-and-speculative-budget.md)) tramite limiter separato o coda prioritaria già esistente nell'admission controller.
- **Publish / Upload pool:** limitare la concorrenza upload in modo che l'I/O disco/rete dell'upload precedente non saturi la banda necessaria all'assembly del job successivo (obiettivo: `render_N+1` parte durante `upload_N` con degrado wall-time di `render_N+1` < 10%).
- **Producer 77 + RenderingGen:** verificare che `concurrency` estrazione (≤ 5 su 24 core per `libx264`), `canonicalizeConcurrency = 2` (`RenderingGen`), `prescaleWorkers = 4` e `parentInputFetchConcurrency = 4` non saturino disco/SQLite durante i picchi.

### Passo 5 — Cosa NON fare

- **NON** creare tre scheduler separati per GPU, download e upload: usare l'admission controller, i limiter e le fasi `PhasePrefetch`/`PhaseRender`/`PhasePublishing` già presenti nel Worker.
- **NON** riscrivere i 4 fix già presenti su `integration/20261211`.

---

## 5. Piano di test e comandi di verifica esatti

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/DataServer
go test -race -count=1 -v ./internal/deliveries/... ./internal/grpcserver/... ./internal/store/...

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test -race -count=1 -v ./internal/worker/... ./internal/taskrunner/executors/...

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg
make verify-fast BASE_REF=origin/main
make verify BASE_REF=origin/main
```

Verifica live post-deploy (Master 51 + Worker 57):
- Inviare 2 job consecutivi sul Worker 57 e verificare dai timestamp nei log/eventi che il job 2 entri in `PhaseRender` mentre il job 1 è ancora in `PhasePublishing` (overlap reale, senza perdita di lease del job 1).
- Inviare 1 consegna lenta + 2 consegne rapide al `DeliveryRunner` e verificare che le 2 rapide completino senza attendere la lenta.

---

## 6. Criteri di accettazione

- [ ] Aggiunti e verdi i 2 test unitari (`TestExecuteTask_ReleasesActiveRenderBeforeUploadAndKeepsLease` e `TestAssetTransferRequestForSourceUsesPooledAssetTransport`).
- [ ] `VeloxEditiingg` `main` allineato e pushato con `make verify` verde (incluso fix O(n) del ticket 05 e 2 dirty file del ticket 11).
- [ ] Master 51 e Worker 57 in esecuzione sul nuovo SHA con evidenza live di overlap `render_N+1` / `upload_N` e `DeliveryRunner` non bloccante.
- [ ] Budget di concorrenza globale CPU/GPU/I/O verificato sotto carico longform reale senza starvation né timeout lease.

---

## 8. Esito sessione 2026-12-11

- La copia `VeloxEditiingg/` presente nel workspace era **non operativa** (clone di lavoro, non il checkout servito su Master 51 / Worker 57). Su richiesta dell'operatore è stata **eliminata**; nessuna modifica di codice o test è stata lasciata in quella copia.
- I 4 fix restano quelli già verificati nel branch `integration/20261211` (`runner.go`, `worker_capacity.go`, `task_execution.go`, `asset_transferer.go`): questo ticket non li riscrive.
- **Non eseguiti qui:** i 2 unit test (`TestExecuteTask_ReleasesActiveRenderBeforeUploadAndKeepsLease`, `TestAssetTransferRequestForSourceUsesPooledAssetTransport`), `make verify`, push su `origin/main`, deploy Master 51 / Worker 57, prova di overlap e budget globale. Vanno fatti nel repository operativo con gli stessi passi dei §4–5.
- **Criteri 1–4:** non raggiungibili da questo workspace. Nessun criterio è stato marcato come completato.

## 7. Rischi e rollback

- **Rischio:** overlap render+upload su Worker 57 satura il disco NVMe o la banda di uscita durante l'assembly.  
  **Mitigazione:** mantenere `publisherActive` limitato (es. 2) e monitorare `iowait` e durata `video.assemble.copy.v1` nei primi 3 longform.
- **Rollback:** re-deploy dell'immagine Docker precedente di Master 51 (`dfd4016b…`) / Worker 57 (`f7825766…`); nessuna migrazione distruttiva irreversibile (`191_job_cancel_metadata.sql` è puramente additiva `ADD COLUMN`).
