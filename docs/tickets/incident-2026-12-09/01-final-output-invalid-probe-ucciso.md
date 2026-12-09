# 01 — `FINAL_OUTPUT_INVALID` su probe ffprobe ucciso: il render valido non deve diventare un fallimento

**Data:** 2026-12-09
**Priorità:** P0 (blocca ogni consegna e brucia l'intero costo del render)
**Area:** `RenderingGen` (worker), `VeloxEditiingg/RemoteCodex/native/worker-agent-go`,
`refactored` (Producer)
**Stato:** RISOLTO — worker nel commit `d24448bd` (VeloxEditiingg), Producer in questo tree. Residuo: deploy del worker.
**Evidenza:** `codex-session-01a2599e-6a20-72a0-9b97-04f16a7c9b92.md`
(job `r4am`…`r4aw`, 8 render su 8 falliti nello stesso punto)

---

## 1. Sintomo

Ogni render finale termina con:

```text
executor video.assemble.copy.v1@1 failed:
code="FINAL_OUTPUT_INVALID"
detail="final artifact ffprobe failed: ffprobe exec: signal: killed"
```

Il worker risponde `status: failed`, `artifacts: 0`, e lascia su disco un MP4
valido da 142 MB – 1,06 GB. Il Producer non può adottarlo perché non riceve né
`sha256` né `artifact_url`; l'operatore recupera a mano con SSH + download +
upload su Drive. Il file resta in `/dev/shm/velox-work/` (RAM) o in
`/tmp/velox/scene-composite/`.

Il difetto non è il file: è la classificazione. Un probe ucciso dice qualcosa
sull'host, non sui byte.

---

## 2. Catena del guasto

1. Il parent MP4 assemblato non riporta `nb_frames` nel documento ffprobe
   (tipico dei container frammentati).
2. Il probe cade sul fallback `-count_frames`, che decodifica l'intero
   artifact: su 31 minuti supera il budget del worker.
3. Il processo viene terminato (`SIGKILL`: pressione di memoria o supervisor)
   oppure scade; l'errore non viene classificato.
4. L'errore viene mappato a un verdetto di contratto
   (`FINAL_OUTPUT_INVALID`) invece che a infrastruttura ritentabile.
5. Il receipt `FAILED` viene archiviato; il retry ruota l'identità e perde
   l'artifact già caricato.

---

## 3. Cosa esiste già (verificato il 2026-12-09)

| Componente | Stato | Riferimento |
|---|---|---|
| Classificazione probe (`PROBE_TIMEOUT/CANCELED/KILLED/FAILED`) | **presente** in RenderingGen | `RenderingGen/renderinggen/internal/media/probe_error.go:11-101` |
| Probe con frame count noto (niente `-count_frames`) | **presente** | `RenderingGen/renderinggen/internal/media/probe.go:274-450` (`ProbeFileWithKnownFrameCount`) |
| Budget del parent probe (2 min) | **presente** | `RenderingGen/renderinggen/internal/processor/finalization.go:27,405` |
| Adozione artifact-first lato Producer | **committata** (`38a9a640f`) | `refactored/internal/app/modules/script/remote_final_job_artifact.go:170-215` |
| Classificazione `signal: killed`/`PROBE_TIMEOUT` come infrastruttura | **committata** | `refactored/internal/capabilities/scripts/jobs/failure_class.go:42-48` |
| Documento operativo + test | **non committati** | `refactored/docs/operations/final-job-artifact-first-recovery.md`, `final_job_artifact_first_test.go`, `remote_final_job_recovery_test.go` |
| Probe nel worker-agent | **non classificato** | `VeloxEditiingg/.../internal/publisher/manifest_ffprobe.go:80-96` |

Due precisazioni tecniche importanti:

- `ffprobe` **non ha** `-max_alloc` (è un'opzione di `ffmpeg`). Per limitare la
  memoria si usano `-probesize`/`-analyzeduration`, il frame count noto e un
  limite di processo (`MemoryMax` nell'unit systemd o `ulimit -v` nel wrapper).
- L'errore `ffprobe exec: %w` nel worker-agent è oggi **best-effort**: finisce
  in `FfprobeErr`, non fallisce il manifest. Va comunque classificato, perché
  è l'unica telemetria che distingue un host malato da un file rotto.

---

## 4. Soluzione completa, passo per passo

### Passo 1 — RenderingGen: il probe non può mai declassare un artifact persistito

File: `RenderingGen/renderinggen/internal/processor/finalization.go`

1. Assicurarsi che `ParentFinalizer` chiami **sempre**
   `media.ProbeFileWithKnownFrameCount(ctx, path, plan.FrameCount)`; il frame
   count è già nel piano compilato (`RenderMetrics.Frames`), quindi non serve
   misurarlo.
2. Avvolgere la chiamata con `context.WithTimeout(ctx, parentProbeBudget)` e
   rendere il budget configurabile:
   `VELOX_PARENT_PROBE_BUDGET` (default `2m`, massimo `5m`).
3. Se il probe fallisce **dopo** che l'artifact è stato persistito e caricato:
   - restituire comunque l'artifact durable;
   - registrare `Rendered=true`, `ProbeSkipped=true`,
     `ProbeError=<Kind>: <dettaglio>` nel report;
   - **non** restituire un errore che il chiamante possa mappare a
     `FINAL_OUTPUT_INVALID`.
4. Se il probe fallisce **prima** della persistenza, l'artifact non è
   certificato: il job può fallire, ma con codice
   `PROBE_TIMEOUT|PROBE_KILLED|PROBE_CANCELED` (infrastruttura) e senza
   cancellare il file su disco.

Test da aggiungere in `internal/processor`:

```go
// Un probe che scade non deve produrre un verdetto sul file.
func TestParentFinalizerKeepsDurableArtifactWhenProbeTimesOut(t *testing.T)
// Un file realmente corrotto deve restare PROBE_FAILED, deterministico.
func TestParentFinalizerRejectsCorruptArtifactAsProbeFailed(t *testing.T)
```

### Passo 2 — worker-agent: classificare e limitare il probe del manifest

File: `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/publisher/manifest_ffprobe.go`

Aggiungere un file gemello di `probe_error.go` (stessa semantica, stesso
vocabolario):

```go
type ProbeFailureKind string

const (
    ProbeFailureTimeout  ProbeFailureKind = "PROBE_TIMEOUT"
    ProbeFailureCanceled ProbeFailureKind = "PROBE_CANCELED"
    ProbeFailureKilled   ProbeFailureKind = "PROBE_KILLED"
    ProbeFailureFailed   ProbeFailureKind = "PROBE_FAILED"
)

type ProbeError struct {
    Kind   ProbeFailureKind
    Path   string
    Stderr string
    Err    error
}

func (e *ProbeError) Environment() bool { return e != nil && e.Kind != ProbeFailureFailed }
```

Modificare `ProbeMediaDetails`:

1. `ctx` dedicato: `context.WithTimeout(ctx, probeBudget)` con
   `VELOX_WORKER_PROBE_BUDGET` (default `60s`).
2. Catturare `stderr` (`cmd.Stderr = &stderr`), oggi perso; allegarlo a
   `ProbeError` e a `OutputManifest.FfprobeErr`.
3. Classificare nell'ordine: deadline → timeout; cancel → canceled; processo
   terminato da segnale (`WaitStatus.Signaled()`) → killed; exit non-zero →
   failed.
4. Argomenti: niente `-count_frames`; aggiungere
   `-probesize 16M -analyzeduration 5M` come limite di memoria/lettura.
5. In `ComputeLocalManifest`: il probe resta best-effort, ma se
   `Environment()` è vero registrare `FfprobeErr` **e** un campo
   `probe_infrastructure=true` nel manifest, così il Master non lo interpreta
   come difetto del file.

Test:

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test ./internal/publisher -run 'Manifest|Probe' -count=1
```

### Passo 3 — worker: dichiarare l'artifact prima dell'arricchimento

File: `VeloxEditiingg/.../internal/taskrunner/executors/video_assemble_copy.go:120-160`

Oggi l'ordine è: render → `artifactFromFile` → `ExecutionResult`. Con il
manifest ffprobe nel publish, un probe fallito azzera gli artifact. L'invariante
da imporre è:

> un artifact che verifica (SHA-256 + size + URL) viene dichiarato **prima**
> di qualunque arricchimento opzionale.

1. `artifactFromFile` produce già `Hash`, `SizeBytes`, `URI`: mantenerlo.
2. Calcolare `SHA-256` in streaming **mentre** il muxer scrive, se il motore
   lo espone (`RenderMetrics`); altrimenti subito dopo, prima del probe.
3. Nel `fail(...)` di `Execute`, se `outputPath` esiste e non è vuoto,
   restituire `Artifacts: []ArtifactRef{artifact}` con
   `ErrorCode: "FINAL_OUTPUT_INVALID"` **solo** per errori di contenuto;
   per `PROBE_*`/`COPY_ONLY_*` infrastrutturali usare
   `Status: "failed"` + artifact dichiarato.
4. Il manifest ffprobe deve poter essere `nil`/`FfprobeErr != ""` senza
   impedire l'upload: l'uploader legge solo hash, size e path.

### Passo 4 — staging: niente output grandi in tmpfs, cleanup garantito

File: `.../internal/taskrunner/executors/video_assemble_copy.go:126-138`

1. `estimateOutputBytesFromDuration` è già conservativo; aggiungere un tetto
   esplicito: se la stima supera `VELOX_ARTIFACT_STAGING_MAX_BYTES`
   (default 256 MB), forzare `storage.ArtifactFinal` (NVMe), indipendentemente
   dalla capienza di `/dev/shm`.
2. Dopo il render, `defer func(){ if err != nil { os.Remove(outputPath) } }()`
   per non lasciare parziali in tmpfs quando la pubblicazione fallisce.
3. Dopo l'ack di upload, cancellare il file di staging (non l'artifact
   durable).
4. Aggiungere un log strutturato `staging.backing=tmpfs|nvme`,
   `staging.bytes`, `staging.fallback_reason`.

Test già presente da estendere:
`TestVideoAssembleCopy_UsesArtifactStagingResolver`,
`TestArtifactStagingE2E_InsufficientRAMFallsBackNvmeAndUploads`,
più un nuovo `TestLargeFinalOutputNeverUsesTmpfs`.

### Passo 5 — Producer: chiudere e distribuire artifact-first

1. Committare (senza bypassare gli hook) i tre file oggi non tracciati:
   `docs/operations/final-job-artifact-first-recovery.md`,
   `internal/capabilities/scripts/final_job_artifact_first_test.go`,
   `internal/app/modules/script/remote_final_job_recovery_test.go`.
2. Verificare che `artifactFirstRecoverable`
   (`remote_final_job_artifact.go:198-215`) richieda sempre SHA o consegna
   Drive già avvenuta: è già fail-closed, non allentarlo.
3. Aggiungere un test che simula `artifacts: 0` e pretende **nessuna**
   promozione (il worker non aggiornato non deve produrre un falso recupero).

### Passo 6 — deploy e certificazione

Seguire `docs/operations/final-job-artifact-first-recovery.md` §4:

```bash
# build dal commit esatto
cd RenderingGen/renderinggen && go build -trimpath -buildvcs=false ./...
cd ../../VeloxEditiingg/RemoteCodex/native/worker-agent-go && go build ./...

# test mirati
cd ../../RenderingGen/renderinggen
go test ./internal/media ./internal/processor -run 'Probe|ParentFinalizer' -count=1
cd ../../refactored
go test ./internal/capabilities/scripts/jobs ./internal/capabilities/scripts \
  ./internal/app/modules/script -run 'ClassifyRunFailure|ArtifactFirst|FailedReceipt|WithDownloadedArtifact' -count=1
```

Gate di deploy (annotare i valori, non "ok"):

```text
Commit worker / SHA-256 binario / ffprobe -version
Canary corto: job id + artifact SHA-256 + probe_ms
Canary lungo >30 min: job id + artifact SHA-256 + probe_ms + recovered_from
Nessun PROBE_* nel codice d'errore del canary lungo
File corrotto di controllo: deve fallire PROBE_FAILED (non infrastruttura)
```

---

## 5. Criteri di accettazione

- [ ] Un artifact valido con probe ucciso produce `status=failed` **con**
      `sha256` e `artifact_url`, e il Producer lo promuove a `SUCCEEDED` con
      `recovered_from="FAILED"`.
- [ ] Un probe `PROBE_TIMEOUT` non produce mai `FINAL_OUTPUT_INVALID`.
- [ ] Un MP4 realmente corrotto produce `PROBE_FAILED` deterministico.
- [ ] Il worker non lascia file in `/dev/shm/velox-work/` dopo un fallimento.
- [ ] Output >256 MB non finiscono mai in tmpfs.
- [ ] Canary >30 minuti certificato sul worker distribuito.

## 6. Rischi e rollback

- **Rischio:** promuovere un artifact parziale dopo un fallimento del muxer.
  **Mitigazione:** l'adozione richiede SHA verificato o consegna Drive già
  `SUCCEEDED`; nessuna promozione senza byte verificabili.
- **Rischio:** il probe salta e un file non riproducibile passa.
  **Mitigazione:** il probe resta obbligatorio prima della persistenza; salta
  solo l'arricchimento successivo.
- **Rollback:** ripristinare il binario worker precedente (SHA annotato) e
  lasciare il Producer aggiornato: artifact-first non peggiora il caso vecchio.

## Aggiornamento 2026-12-09 — probe resistente all'OOM (worker-agent)

Il probe che muore di segnale non descrive l'artifact: nel worker
(`VeloxEditiingg/RemoteCodex/native/worker-agent-go`) la classificazione
esisteva già (`PROBE_KILLED` → `Environment()`), ma il primo SIGKILL chiudeva
comunque la certificazione. Aggiunto un secondo tentativo a basso consumo in
`internal/publisher/manifest_ffprobe.go`:

- primo tentativo: `-probesize 16M -analyzeduration 5M`;
- se il verdetto è `PROBE_KILLED`, **un** retry con
  `-probesize 4M -analyzeduration 1M -threads 1`;
- se anche il retry muore, si restituisce la classificazione del primo
  tentativo (`PROBE_KILLED`, infrastruttura, mai `FINAL_OUTPUT_INVALID`).

Test aggiunti (verdi, `go test ./internal/publisher`):

- `TestProbeMediaDetailsRetriesWithLowMemoryAfterKilledProbe` — il primo probe
  viene ucciso, il retry certifica l'artifact; 2 invocazioni esatte.
- `TestProbeMediaDetailsKilledProbeRetriesOnceThenReportsEnvironment` — due
  SIGKILL → `PROBE_KILLED`/`Environment()=true`, sempre 2 tentativi.

**Non ancora attivo in produzione:** il final job che ha fallito gira sul Master
remoto; il binario `velox-worker-agent` va ricompilato e distribuito là perché
il retry abbia effetto. Il codice locale compila (`go build ./...`) e i test
passano. La classificazione lato Producer (`failure_class.go`) già tratta
`ffprobe exec: signal: killed` come infrastruttura.
