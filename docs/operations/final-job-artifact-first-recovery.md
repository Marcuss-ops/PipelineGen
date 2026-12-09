# Recupero artifact-first del final job

Owner: runtime worker + producer.
Ultimo aggiornamento: 2026-12-09.

---

## 1. Invariante

**Un artifact che verifica È il render.** Un probe ucciso, scaduto o cancellato è
un verdetto sull'host, mai sull'artifact. Un job remoto `FAILED` che ha già
pubblicato byte verificabili non è un render da rifare: è un render da adottare.

Questa regola esiste per l'incidente del 2026-12-08 (render Al Bano/Romina v6):
un MP4 H.264 1080p valido di 31:14, già caricato sull'object store, è stato
dichiarato `FINAL_OUTPUT_INVALID` perché il probe finale è stato terminato con
`SIGKILL` (`ffprobe exec: signal: killed`). Il file era corretto; il job è
rimasto `FAILED` e il recupero è stato manuale.

---

## 2. Catena del guasto (v6)

1. Il parent assemblato non riportava `nb_frames` nel documento ffprobe.
2. `media.ProbeFile` cadeva sul fallback `-count_frames`, che decodifica l'intero
   artifact: su 31 minuti supera i 90 secondi.
3. Il probe non aveva un budget: il processo è stato ucciso dall'host (pressione
   di memoria o supervisor), non da ffprobe.
4. L'errore è stato classificato come contratto (`FINAL_OUTPUT_INVALID`) invece
   che come infrastruttura.
5. Il receipt `FAILED` è stato archiviato e il retry ha ruotato l'identità,
   perdendo l'artifact già caricato.

Ogni anello è ora chiuso da una difesa separata. Nessuna dipende dalle altre.

---

## 3. Difese implementate

### 3.1 Worker — probe classificato e limitato (`RenderingGen`)

- `internal/media/probe_error.go`: `ProbeError` con `Kind` =
  `PROBE_TIMEOUT`, `PROBE_CANCELED`, `PROBE_KILLED`, `PROBE_FAILED`.
  `Environment()` è vero per i primi tre: descrivono l'host, non i byte.
- `internal/media/probe.go`: il fallback `-count_frames` **propaga** l'errore.
  Un probe che non ha misurato il frame count non ha certificato l'artifact.
- `internal/processor/finalization.go`:
  - `parentProbeBudget = 2 min` su ogni probe del parent;
  - il probe riceve il frame count certificato dal piano
    (`ProbeFileWithKnownFrameCount`), quindi un MP4 frammentato senza
    `nb_frames` non paga più la decodifica completa;
  - se il probe fallisce dopo la persistenza, l'artifact **durable** viene
    restituito e registrato con `Rendered` (retry publication-only);
  - al resume, un artifact durable senza fatti viene ri-probato dall'object
    store invece di ri-assemblare la famiglia.

### 3.2 Producer — classificazione (`PipelineGen`)

`internal/capabilities/scripts/jobs/failure_class.go`:

- `signal: killed`, `ffprobe exec: signal: killed`, `PROBE_TIMEOUT`,
  `probe canceled/cancelled` → `FailureInfrastructure` (retryable).
- `PROBE_FAILED` resta un verdetto deterministico: l'input è stato rifiutato.

### 3.3 Producer — adozione artifact-first (`PipelineGen`)

- `internal/app/modules/script/remote_final_job_artifact.go`:
  un receipt `FAILED` viene promosso a `SUCCEEDED` con
  `recovered_from="FAILED"` **solo se** l'artifact verifica:
  - download HTTP con SHA-256 combaciante, oppure
  - artifact già pubblicato su Drive (`delivery_status=SUCCEEDED` +
    `drive_file_id`).
  Un receipt senza SHA non è promuovibile (fail-closed).
- `AttachFinalJobForDelivery` e il path di submit non propagano il wait error
  quando `RecoveredFrom != ""`: il gate del Master descrive il proprio
  fallimento, non l'output.
- `internal/capabilities/scripts/final_job_source.go`:
  `recoverTerminalFinalJobReceipt` dà a un receipt `FAILED` durevole **un**
  attach di recupero prima di archiviarlo e ruotare l'identità. Senza SHA il
  comportamento resta quello precedente.

---

## 4. Verifica di deploy (deterministica)

Un deploy non è valido finché tutti i punti sono veri. Annotare i valori, non
"ok".

```text
Commit:                 git rev-parse HEAD
Binary SHA-256:         sha256sum <worker-binary>
Go version:             go version
ffprobe version:        ffprobe -version | head -1
Worker ID / digest:     <dal report del worker>
Canary corto:           job id + artifact SHA-256
Canary lungo (>30m):    job id + artifact SHA-256 + probe_ms
Receipt:                status, recovered_from, worker_timing.finalize.duration_ms
Rollback binary:        path + SHA-256
```

Gate:

1. **Build dal commit esatto.** `go build -trimpath -buildvcs=false`; il binario
   distribuito deve avere l'SHA-256 annotato. Un worker che non riporta la
   versione non è certificabile.
2. **Test mirati verdi** (sul commit distribuito):
   ```bash
   cd RenderingGen/renderinggen
   go test ./internal/media ./internal/processor -run 'Probe|ParentFinalizer' -count=1
   cd ../../refactored
   go test ./internal/capabilities/scripts/jobs ./internal/capabilities/scripts ./internal/app/modules/script \
     -run 'ClassifyRunFailure|ArtifactFirst|FailedReceipt|WithDownloadedArtifact|AttachFinalJobAdopts' -count=1
   ```
3. **Canary corto**: un render di pochi secondi completa con
   `recovered_from` assente.
4. **Canary lungo**: un artifact > 30 minuti completa il probe entro il budget e
   riporta `probe_ms`; nessun `PROBE_*` nel codice d'errore.
5. **Nessuna regressione di classe**: un artifact realmente corrotto deve
   fallire come `PROBE_FAILED` deterministico, non come infrastruttura.
6. **Rollback pronto**: il binario precedente e il suo SHA-256 restano
   disponibili prima del cutover.

---

## 5. Recupero manuale di un job già fallito

Se il codice aggiornato non è ancora sul worker, il retry non può adottare
l'artifact. Il recupero resta manuale:

1. Leggere il receipt durevole del run (`/api/jobs/:id/full` o
   `run_observability.report_json`) e annotare `artifact_url`, `sha256`,
   `artifact_size_bytes`, `drive_file_id`.
2. Scaricare l'artifact e verificare lo SHA-256 **prima** di usarlo.
3. Caricare il file nella cartella Drive di delivery con il nome previsto.
4. Riconciliare il run solo dopo la verifica: un artifact non verificato non
   deve diventare un risultato.
5. Aprire un ticket con job id, SHA-256 e la classe d'errore originale; se la
   classe è `PROBE_*`, il worker non era aggiornato.

Per la diagnostica del run vedere `docs/operations/job-debug-runbook.md`.

---

## 6. Limiti noti

- Un receipt `FAILED` **senza SHA-256** non è promuovibile: la verifica dei byte
  è obbligatoria.
- `CANCELLED` e `REJECTED` non vengono promossi: possono descrivere byte
  parziali.
- `PROBE_FAILED` resta deterministico e non viene ritentato.
- La checklist di deploy è manuale; l'automazione della certificazione del
  worker resta un lavoro separato.

---

## 7. Riferimenti

- `RenderingGen/renderinggen/internal/media/probe_error.go`
- `RenderingGen/renderinggen/internal/media/probe.go`
- `RenderingGen/renderinggen/internal/processor/finalization.go`
- `refactored/internal/capabilities/scripts/jobs/failure_class.go`
- `refactored/internal/app/modules/script/remote_final_job_artifact.go`
- `refactored/internal/capabilities/scripts/final_job_source.go`
- `refactored/docs/operations/job-debug-runbook.md`
