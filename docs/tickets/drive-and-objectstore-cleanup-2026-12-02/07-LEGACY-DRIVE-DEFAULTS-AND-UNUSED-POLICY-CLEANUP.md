# Ticket 07 — Bonifica default legacy Google Drive, dead code e configurazione residua

**Data:** 2026-12-02  
**Priorità:** P2 — pulizia strutturale per evitare regressioni silenziose verso Google Drive  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job.  
**Impatto stimato:** Elimina percorsi morti e default pericolosi che riportano silenziosamente gli artefatti intermedi su Google Drive (es. `clip_render_delivery_mode`, `publishFinalAudio`, folder Drive inutilizzati).

---

## 1. Problemi ed Evidenza Reale (verificati nel codice)

Anche dopo i Ticket 01–06, nel codice e nella configurazione di `refactored/` restano alcuni residui legacy che mantengono Google Drive come default implicito o lasciano codice morto fuorviante:

1. **`ClipRenderDeliveryMode` ha ancora default `"drive"`:**
   - In [`internal/platform/config/jobs.go:70`](../../../internal/platform/config/jobs.go#L70):
     ```go
     ClipRenderDeliveryMode string `yaml:"clip_render_delivery_mode" env:"VELOX_CLIP_RENDER_DELIVERY_MODE" default:"drive"`
     ```
   - Nei job `script.generate` con `final_job=true`, il bypass di [`artifact_checkpoint_resume.go:81-83`](../../../internal/capabilities/scripts/artifact_checkpoint_resume.go#L81-L83) salta Drive solo perché passa `SkipDrivePublication=true`. Qualsiasi job `clip.render` standalone o non-`final_job` eredita però il default `"drive"` e carica su Google Drive invece di fermarsi all'ObjectStore (`object_store`, già supportato in [`cliprender_publisher.go:241-243`](../../../internal/capabilities/cliprender/adapters/cliprender_publisher.go#L241-L243) e [`registry_internal_modules_render.go:253`](../../../internal/app/wiring/registry_internal_modules_render.go#L253)).
2. **Drop-in obsoleto `zz-localized-render-drive-reuse.conf`:**
   - `/etc/systemd/system/pipelinegen.service.d/zz-localized-render-drive-reuse.conf` forza ancora `VELOX_SCRIPTS_LOCALIZED_RENDER_DRIVE_REUSE=true` (che era il vecchio workaround del 2026-11-17 prima del passaggio a ObjectStore). Non è dannoso ma confonde gli operatori facendo credere che le clip localizzate vadano ancora su Drive.
3. **Dead code `publishFinalAudio` in `runner_phase_audio_finalize.go`:**
   - [`internal/capabilities/scripts/runner_phase_audio_finalize.go:68-131`](../../../internal/capabilities/scripts/runner_phase_audio_finalize.go#L68-L131): `publishFinalAudioNeeded()` ritorna costantemente `false`, rendendo irraggiungibile `publishFinalAudio` (60 righe di codice morto che si riferiscono ancora al vecchio upload Drive sincrono dell'audio e al `StagePublishingDocuments`).
4. **Configurazione `config.yaml` con 10+ folder Drive non distinti tra "catalogo" e "runtime":**
   - In [`config.yaml:114-172`](../../../config.yaml#L114-L172) sono dichiarati `voiceover_root_folder`, `scripts_root_folder`, `scripts_generate_folder`, `images_root_folder`, `overlay_render_root_folder`, più i parametri `voiceover.max_concurrent_drive_uploads` / `drive_upload_*` ([`config.yaml:414-420`](../../../config.yaml#L414-L420)) e `scripts.overlay_publication_workers` ([`config.yaml:320-323`](../../../config.yaml#L320-L323)) che descrivono ancora upload Drive di overlay e voiceover non più eseguiti a runtime.
   - Nota: **vanno conservati** i folder di **catalogo / libreria sorgenti** (`clips_root_folder`, `stock_root_folder`, `music_root_folder`, `ai_clips_root_folder`, `normal_clips_source_folder`, `sound_effects_root_folder`, `youtube_subtitles_root_folder`) finché il catalogo media resta sincronizzato su Drive, e il folder di consegna finale (`overlay_render_root_folder` / `drive_folder_id` per-payload) quando richiesto.

---

## 2. Piano di Risoluzione Dettagliato

1. **Cambiare il default di `ClipRenderDeliveryMode` a `"object_store"`:**
   - In [`internal/platform/config/jobs.go:70`](../../../internal/platform/config/jobs.go#L70) e in [`config.yaml`](../../../config.yaml) (sezione `jobs:`), impostare `clip_render_delivery_mode: "object_store"` (mantenendo `VELOX_CLIP_RENDER_DELIVERY_MODE=drive` come override esplicito se un workflow legacy lo richiedesse).
   - Verificare i test che assumono il vecchio default `"drive"` (`internal/platform/config/...`, `internal/capabilities/cliprender/...`).
2. **Rimuovere il dead code `publishFinalAudio`:**
   - Eliminare `publishFinalAudioNeeded` e `publishFinalAudio` in [`internal/capabilities/scripts/runner_phase_audio_finalize.go:65-141`](../../../internal/capabilities/scripts/runner_phase_audio_finalize.go#L65-L141) e i relativi campi wiring non più usati (`finalAudioPublisher`), dopo che il Ticket 02 è in produzione.
3. **Riallineare `config.yaml` e i drop-in systemd:**
   - Documentare chiaramente in [`config.yaml:114-172`](../../../config.yaml#L114-L172) la distinzione tra:
     - **Catalogo/Ingest (Drive):** `clips_root_folder`, `stock_root_folder`, `music_root_folder`, `ai_clips_root_folder`, `normal_clips_source_folder`, `sound_effects_root_folder`, `youtube_subtitles_root_folder`.
     - **Delivery opzionale (Drive solo se richiesto):** `final_video` (`drive_folder_id` dal payload).
     - **Legacy/Opt-in (non usati a runtime nei job standard):** `images_root_folder`, `voiceover_root_folder`, `scripts_root_folder`, `scripts_generate_folder`.
   - Rimuovere il drop-in superfluo `/etc/systemd/system/pipelinegen.service.d/zz-localized-render-drive-reuse.conf` (o sostituirlo con `artifact-drive-policy.conf` del Ticket 01).
4. **Guardia automatica anti-regressione (test architetturale / observability check):**
   - Aggiungere un test di integrazione "Zero Runtime Drive Budget" per `script.generate` (`final_job=true`, senza consegna Drive richiesta) che asserisce **`0` chiamate al mock `drive.Publisher` / `delivery.Publisher`** dall'inizio alla fine del job.

---

## 3. Test e Criteri di Accettazione

1. `go test ./internal/platform/config/... ./internal/capabilities/cliprender/... ./internal/capabilities/scripts/...` verde con il nuovo default `clip_render_delivery_mode: "object_store"`.
2. Nuovo test "Zero Runtime Drive Budget" verde: un run completo `script.generate` senza richiesta di consegna Drive esegue **0 upload Google Drive** (né sincroni né via outbox).
3. `go run ./cmd/archcheck` verde dopo la rimozione di `publishFinalAudio` / `finalAudioPublisher`.

---

## Esito implementazione (2026-12-02)

- `jobs.clip_render_delivery_mode` default `object_store` (stringa vuota normalizzata); il ramo morto `publishFinalAudio` / `finalAudioPublisher` / `SetFinalAudioPublisher` è stato rimosso con i test che lo coprivano.
- La fase overlay registra lo skip dell'audio e prosegue con `audioPublished = true`, senza publisher.
- `config.yaml` documenta le tre superfici Drive (Catalog/Ingest, Delivery, Legacy) e `voiceover.max_concurrent_drive_uploads`.
- Drop-in obsoleto `/etc/systemd/system/pipelinegen.service.d/zz-localized-render-drive-reuse.conf` rimosso dall'host (la variabile `VELOX_SCRIPTS_LOCALIZED_RENDER_DRIVE_REUSE` non esiste più nel processo).
- Test "Zero Runtime Drive Budget" verde: `go test ./internal/platform/jobs/local/`, `./internal/platform/config/`, `./internal/capabilities/cliprender/...`, `./internal/capabilities/scripts/...`.
- Nota: `go run ./cmd/archcheck` resta rosso per 6 violazioni **preesistenti** identiche a `HEAD` (warning budget, `pkg_size` vidrush, due `max_lines`, import `crypto/sha256`), non introdotte da questi ticket.
