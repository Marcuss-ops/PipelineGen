# Ticket 03 — Fix gate Closed-GOP che rifiuta ogni clip `≤ 4,0s` (`≤ 96` frame) e fix mascheramento errore `RENDER_JOB duplicate completed job_id`

**Data:** 2026-12-03
**Priorità:** **P0** — causa radice dei fallimenti di render su `v2`, `v3` e `v4` e cecità diagnostica sui retry post-render
**Stato:** IMPLEMENTATO — test locali verdi (24/48/96/120 frame + retry resume) (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md))
**Repository coinvolti:** `RenderingGen/`, `Chronon3d/`, `refactored/` (preflight)
**Job affetti:** `job_1796297372537559921_10dc669b` (`v2`), `job_1796299883063538605_0a709d2c` (`v3`)

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Due difetti concatenati hanno fatto fallire `v2` e `v3` (e avrebbero fatto fallire `v4`) sulla coda visiva da 4 secondi (`yt_kInoApibnOw_0_4_v1` e `yt_kInoApibnOw_4_8_v1`), nascondendo completamente la causa reale nell'API:

1. **Attempt 1 (nei log `renderinggen-worker.service` alle `12:09:02Z` e `12:27:14Z`):**
   `Chronon3d` completa regolarmente i `96` frame (`4,0s` @ `24fps`), ma in fase `finalizing` la canonicalizzazione fallisce con:
   ```text
   processor: canonical output emission: canonicalize result.mp4:
   canonical output rejected by VELOX_ASSEMBLY_READY_V1:
   profile VELOX_ASSEMBLY_READY_V1: closed GOP not certified
   ```
2. **Attempt 2 e 3 (stesso job nella coda `RenderingGen`):**
   Il worker di `RenderingGen` ritenta il job da capo inviando lo **stesso `JobID`** via IPC a `chronon3d`. Poiché `chronon3d` aveva già completato l'attempt 1, rifiuta la chiamata con:
   ```text
   daemon status BadRequest (3): RENDER_JOB duplicate completed job_id '...'
   (an identical plan was already rendered; reuse the artifact)
   ```
   L'errore dell'attempt 3 **sovrascrive** l'errore dell'attempt 1 nella coda e in `/api/jobs/{id}/full`, inducendo a credere che il problema sia una collisione di cache/fingerprint anziché il rifiuto del gate GOP.

---

## 2. Causa Radice (verificata nel codice)

### Causa A — Bug matematico di confine in `closedGOPPositionsCadence` (`gop_probe.go`)
In `RenderingGen/renderinggen/internal/media/gop_probe.go:190-198`:
```go
func closedGOPPositionsCadence(positions []int) bool {
    if len(positions) == 0 || positions[0] != 0 {
        return false
    }
    // Require at least two full intervals.
    if len(positions) < 3 {
        return false
    }
    ...
}
```
Con profilo canonico a **`24 fps`** e **`keyint=48:min-keyint=48`** (`RenderingGen/renderinggen/internal/processor/canonical_encode.go:59-62`), i keyframe cadono ai pacchetti `0, 48, 96, 144, ...`:
- Un video di `1..48` frame (`≤ 2,0s`) ha **1 keyframe** (`[0]`).
- Un video di `49..96` frame (`2,04s..4,00s`, come le clip da `4,0s` = `96` frame indici `0..95`) ha **2 keyframe** (`[0, 48]`).
- Solo da `97` frame in su (`> 4,0s`) esistono `≥ 3` keyframe!
Quindi **qualsiasi clip o overlay `≤ 4,0 secondi` è matematicamente condannato a fallire `VELOX_ASSEMBLY_READY_V1` / `VELOX_OVERLAY_VIDEO_ONLY_V3`** anche quando è perfettamente closed-GOP (`bf=0`, `open-gop=0`).

*(Nota: in `PipelineGen`, `internal/platform/media/finaljob/placement.go:218-223` fa invece il controllo corretto pacchetto-per-pacchetto `shouldKey := index == 0 || index%finalJobSegmentGOP == 0`, che funziona per qualunque durata `≥ 1` frame!)*

### Causa B — Retry cieco post-render e riuso mancato dell'output Chronon3d
1. In `RenderingGen/renderinggen/internal/processor/gpu_request.go:28`, `BuildChrononRequest` passa `JobID: prepared.Job.ID` (senza numero di attempt).
2. In `Chronon3d/apps/chronon3d_cli/daemon/daemon_service_ipc_dispatch.cpp:69-72`, un `job_id` in stato `JobState::Completed` restituisce `AlreadyCompleted` (`BadRequest`), mentre solo `JobState::Failed` viene ri-ammesso.
3. Quando `RenderingGen` fallisce **dopo** `RunGPU` (in `finalizePreparedArtifactPhase` / `probeFinalizedOutput`), non distingue:
   - errori deterministici di contratto/profilo (che **non vanno mai ritentati**);
   - errori transitori di post-processing/upload (dove `result.mp4` + `result.mp4.receipt.json` di Chronon sono già su disco e **non serve rieseguire la GPU**).

---

## 3. Piano di Risoluzione Strutturale Completo

### Passo 1 — Correggere la verifica Closed-GOP per clip brevi in `RenderingGen`
In `RenderingGen/renderinggen/internal/media/gop_probe.go` e `profile.go`:
1. Contare nel loop streaming di `readGOPPacketTable` anche `totalPackets` (`packetIndex` finale) senza memoria aggiuntiva (`O(1)`).
2. Sostituire `closedGOPPositionsCadence(positions)` con la regola esatta parametrizzata sul `KeyframeInterval` del profilo (`expectedInterval = p.KeyframeInterval`, es. `48`, più verifica `probe.BFrames == 0`):
   - `totalPackets <= 0 || len(positions) == 0 || positions[0] != 0` → `false`.
   - Se `expectedInterval > 0`: verificare che i keyframe osservati siano **esattamente** tutti e soli i multipli di `expectedInterval` in `[0, totalPackets)` (`positions[k] == k * expectedInterval` e `len(positions) == (totalPackets + expectedInterval - 1) / expectedInterval`). Questo certifica rigorosamente clip da `1..48` frame (`[0]`), `49..96` frame (`[0, 48]`) e clip lunghe (`[0, 48, 96, ...]`), allineando `RenderingGen` alla stessa semantica esatta di `PipelineGen` (`placement.go:218-223`).
   - Se il profilo non fissa `KeyframeInterval` (`0`), mantenere il controllo di spaziatura uniforme quando `len(positions) >= 2` (o `[0]` se `totalPackets <= 48` e `BFrames == 0`).

### Passo 2 — Separare il retry di `Finalize` dal retry di `RunGPU` e preservare la root cause
In `RenderingGen/renderinggen/internal/processor/`:
1. **Non ritentare fallimenti deterministici di profilo/contratto:** classificare gli errori di `ValidateProbe` / `canonical output rejected by ...` come terminali (`non-retryable`) nel worker/queue, così il job fallisce subito all'attempt 1 esponendo l'errore vero.
2. **Riuso dell'output GPU già prodotto su retry transitori di finalize/store:** se un retry parte quando nel workspace (o se preservato) esistono già `result.mp4` + `result.mp4.receipt.json` validati, saltare `RunGPU` e riprendere direttamente da `finalizePreparedArtifactPhase`.
3. **Scoping dell'ID IPC quando serve davvero un nuovo render GPU:** se il workspace è stato ricreato e `RunGPU` deve rieseguire su Chronon3d (oppure se Chronon risponde `RENDER_JOB duplicate completed job_id` e l'output non è più sul disco del worker), inviare a Chronon `JobID: fmt.Sprintf("%s#attempt-%d", prepared.Job.ID, prepared.Job.Attempts)` e, in ogni caso, concatenare sempre nella catena d'errore la causa del primo fallimento (`first_attempt_error`).

---

## 4. Test e Criteri di Accettazione

1. **Unit Test (`RenderingGen/renderinggen/internal/media/gop_probe_test.go`):**
   - Clip canoniche (`24fps`, `keyint=48`, `bf=0`) da **24 frame (1s)**, **48 frame (2s)**, **96 frame (4s)** e **120 frame (5s)** passano tutte `ValidateProbe` per `VELOX_ASSEMBLY_READY_V1` e `VELOX_OVERLAY_VIDEO_ONLY_V3`.
   - Una clip da 96 frame con scene-cut extra al frame 30 (`[0, 30, 78]`) o senza keyframe al frame 48 (`[0]`) viene **rifiutata** con `closed GOP not certified`.
2. **Integration Test (`RenderingGen/renderinggen/internal/processor/`):**
   - Un fallimento deterministico in `ValidateProbe` non consuma gli attempt 2 e 3 e riporta in coda esattamente `profile VELOX_ASSEMBLY_READY_V1: ...`, mai `duplicate completed job_id`.
   - Un errore transitorio di upload ObjectStore in `Finalize` ritenta senza fallire su `RENDER_JOB duplicate completed job_id` e completa con successo.
