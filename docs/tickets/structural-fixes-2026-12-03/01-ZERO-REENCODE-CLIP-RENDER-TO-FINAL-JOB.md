# Ticket 01 — Eliminare il 100% di ricodifica CPU `libx264` post-render in `SegmentPreparer` (`split_prepare_ms` 551s → <3s)

**Data:** 2026-12-03
**Priorità:** **P0** — principale spreco CPU e wall-clock sui job `final_job: true`
**Stato:** PARZIALE (2026-12-08) — lato PipelineGen implementato e coperto da test; la run live `job_1796760179697284029_6a086c6e` certifica `encode=0` e 61/61 segmenti dalla lane copy su final job remoto (Worker 57), con output reale su Drive. Restano la misura di `split_prepare_ms` (non emessa da quella run) e la verifica frame-by-frame del video assemblato. Vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md)
**Repository coinvolti:** `refactored/` (PipelineGen), `RenderingGen/`, `Chronon3d/`
**Impatto misurato:** **-5m / -9m 11s di wall-clock** per job longform (`split_prepare_ms`), **-16m 33s di CPU `libx264`**, eliminazione del doppio upload su ObjectStore (~200–400 MB/job) e dei **6,9 GB** di cache duplicata in `data/final-job-fragments`.

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Oggi ogni singola clip già renderizzata su GPU da `Chronon3d` (`Vulkan` + `h264_nvenc`) e pubblicata su ObjectStore da `RenderingGen` viene **scaricata di nuovo in locale da `PipelineGen`, ispezionata con `ffprobe`, interamente ricodificata da zero su CPU con `ffmpeg -c:v libx264` e ri-caricata una seconda volta su ObjectStore** prima dell'invio a Master 51.

Evidenza reale estratta da `data/jobs/jobs.db.sqlite` (`job_results`) e `journalctl -u pipelinegen.service` il 2026-12-03:

| Job | Segmenti totali | `reused` | `copied` (`-c copy`) | `encode` (`libx264` CPU) | `encode_ms` (somma lane CPU) | `split_prepare_ms` (wall-clock) | Byte ri-caricati |
|---|---:|---:|---:|---:|---:|---:|---:|
| `v6` (`job_1796308028117439827_e657ec50`) | 61 | **0** | **0** | **57 / 57 nuovi (100%)** *(+2 cache, +2 derived)* | **993.178 ms (16m 33s)** | **312.235 ms (5m 12s)** | 202,6 MB |
| `v7` (`job_1796312823429553895_b221961c`) | 69 | **0** | **0** | **100% preparati localmente** | — | **306.352 ms (5m 06s)** | — |
| `v8` (`job_1796314711251326348_99d66d98`) | 106 | **0** | **0** | **106 / 106 preparati localmente** | — | **551.072 ms (9m 11s)** | — |

Inoltre `refactored/data/final-job-fragments` ha accumulato **6,9 GB (`1.280` file in 24h)** di frammenti ricodificati.

---

## 2. Causa Radice (verificata nel codice)

Ci sono **due disallineamenti contrattuali** tra `RenderingGen` e `PipelineGen`:

### Causa A — Disaccordo sull'`avcC` (`NVENC` accettato da RenderingGen ma rifiutato da PipelineGen)
1. `Chronon3d` codifica su GPU con `h264_nvenc`, emettendo l'`AVCDecoderConfigurationRecord` (`avcC`, SPS/PPS + VUI) con SHA-256:
   `fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d`.
2. In `/etc/renderinggen/renderinggen.yaml` (righe 63–64), questo hash è in allowlist (`pipeline.native_avcc_sha256`). Di conseguenza, `RenderingGen` in `RenderingGen/renderinggen/internal/processor/canonical_encode.go:88-117` considera l'artefatto **già conforme**, salta la ricodifica `libx264` e lo pubblica su ObjectStore con `copy_eligible=true`.
3. Subito dopo, `PipelineGen` (`SegmentPreparer`) scarica lo stesso artefatto e in `internal/platform/media/finaljob/placement.go:205-208` esegue:
   ```go
   if !strings.EqualFold(p.extradataSHA256, kernelmedia.CanonicalVideoExtradataSHA256) {
       return fmt.Errorf("prepared fragment decoder configuration is %q, want the canonical avcC %s", ...)
   }
   ```
   dove `CanonicalVideoExtradataSHA256` (`internal/kernel/media/assembly_contract.go:96`) accetta **solo** `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a` (`libx264`).
4. Pertanto `census.certified` vale **`false` sul 100% degli output Chronon3d**, `VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS=1` non scatta mai (`copied = 0`), e `internal/platform/media/finaljob/segment_prepare.go:399-416` invoca `encodeFragment` (`libx264/veryfast`) su ogni segmento.

### Causa B — `clip.render` produce `VELOX_ASSEMBLY_READY_V1` con audio e senza metadati completi per il fast-path `reused` (`0 ms`)
1. In `internal/platform/media/finaljob/placement.go:117-125`, il fast-path a costo zero `finalJobSourceIsExactPreparedFragment` (`reused`: nessun download, nessun `ffprobe`, nessun `ffmpeg`, nessun upload) richiede che la mappa `source` contenga:
   - `profile_id == "VELOX_ASSEMBLY_READY_V1"` (o il profilo video-only ammesso),
   - `extradata_sha256` conforme al piano,
   - `copy_eligible == true`, `first_frame_keyframe == true`, `closed_gop == true`,
   - `frame_count == request.FrameCount` e `duration_us == durationUS`,
   - **nessuna traccia audio** nei byte finali destinati al mux video-only (`final_audio.m4a` viaggia separatamente) e `video_track_timescale = 1/90000`.
2. Oggi `clip.render` muxa anche la traccia audio sorgente dentro l'MP4 renderizzato e `RenderedClipAssetRef` (`internal/capabilities/scripts/finaljob/final_job_clip_assets.go`) non proietta tutti i campi certificati del receipt (`extradata_sha256`, `frame_count`, `first_frame_keyframe`, `closed_gop`).

---

## 3. Piano di Risoluzione Strutturale Completo

Il vincolo fisico del muxer `concat -c copy` su Master 51 è che **tutti i segmenti video dello stesso `CompiledRenderPlan` condividano lo stesso identico `avcC` (SPS/PPS)**, `1920x1080@24`, `yuv420p`, `bf=0`, `closed GOP 48`, `timescale 1/90000`, `start_pts 0` e 0 tracce audio. Non è necessario che quell'`avcC` sia per forza `libx264` quando l'intero piano proviene da `Chronon3d` NVENC.

### Passo 1 — Emettere da `Chronon3d` NVENC un container già `1/90000` e `video-only` quando il target è `final_job`
1. **In `Chronon3d` (`apps/chronon3d_cli/commands/video/exporters/video_export_native.cpp`):**
   - Impostare sul `AVStream` MP4 nativo `time_base = {1, 90000}` (`video_track_timescale = 90000`), eliminando il `1/12288` di default che oggi obbliga al remux anche in `VELOX_OVERLAY_VIDEO_ONLY_V3`.
2. **In `PipelineGen` (`internal/capabilities/localization` / `cliprender`) + `RenderingGen`:**
   - Quando il job padre ha `final_job: true` (dove l'audio finale viene già mixato in `final_audio.m4a`), compilare i piani `clip.render` con `output_profile_id = VELOX_OVERLAY_VIDEO_ONLY_V3` (video-only, `-an`, `closed GOP 48`, `start_pts 0`, `1/90000`) anziché muxare inutilmente l'audio della clip dentro l'MP4 visuale.
   - Propagare nel receipt di `RenderingGen` → `LocalizedRenderResult` → `RenderedClipAssetRef` i campi certificati: `extradata_sha256`, `frame_count`, `first_frame_keyframe`, `closed_gop`, `copy_eligible`, `profile_id`.

### Passo 2 — Supportare l'identità `avcC` omogenea di piano (`NVENC` per piani pure-GPU, `x264` single-session per piani ibridi)
1. **In `internal/kernel/media/assembly_contract.go`:**
   - Dichiarare esplicitamente `CanonicalNVENCVideoExtradataSHA256 = "fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d"` accanto a `CanonicalVideoExtradataSHA256` (`7201ce80...`), entrambi associati a `1920x1080@24, High 4.0, yuv420p, bf=0, closed GOP 48, 1/90000`.
2. **Selettore deterministico di `planExtradataSHA256` in `final_job_plan_prepare.go` + `SegmentPreparer`:**
   - **Caso 1 — Piano 100% GPU (`clip-only` / nessun segmento stock `libx264` né mappa CPU `libx264`):** il piano fissa `targetExtradata = CanonicalNVENCVideoExtradataSHA256` (`fee62853...`).
     - Se un segmento copre l'intero artefatto di `clip.render` (`SourceInUS == 0 && FrameCount == source.FrameCount`), scatta **`finalJobSourceIsExactPreparedFragment` → `reused` in `0 ms`** (zero download, zero `ffmpeg`, zero secondo upload).
     - Se un segmento taglia una sotto-finestra su griglia GOP (`SourceInUS % 2_000_000 == 0`), scatta **`copyCertifiedWindow` (`-c:v copy -an`) in `~30–50 ms`** invece di `5–15s` di `libx264`.
   - **Caso 2 — Piano ibrido (contiene stock pre-tagliati `7201ce80...` o mappe CPU `7201ce80...`):**
     - Ripristinare in `Chronon3d` la sessione singola `encoder_profile = "canonical_x264"` (`Chronon3d/include/chronon3d/media/video/canonical_x264.hpp`, oggi disattivata in `RenderingGen/renderinggen/internal/processor/canonical_profile.go:44` per il vecchio fallback software da 635ms/frame): il compositore Vulkan resta 100% su GPU, scarica NV12 via DMA ring e alimenta direttamente `libx264` in memoria senza scrivere/rileggere MP4 intermedi.
     - Finché un singolo job ibrido riceve sorgenti miste, `SegmentPreparer` ricodifica **solo** la minoranza che diverge da `targetExtradata`, mai i segmenti già conformi, e verifica con un hard-gate finale che tutti i segmenti del `CompiledRenderPlan` abbiano **un unico `extradata_sha256` identico** prima di inviare `PREPARE`/`FINALIZE` a Master 51.

### Passo 3 — Allineare il gate su Master 51 (`Marcuss-ops/VeloxEditiingg`) se pinnato a un solo hash statico
- Verificare che il validatore copy-only del worker remoto confronti l'uguaglianza dell'`avcC` tra tutti i segmenti del piano (o includa sia `7201ce80...` sia `fee62853...` nella allowlist dei profili certificati `VELOX_ASSEMBLY_READY_V1` / `VELOX_OVERLAY_VIDEO_ONLY_V3`).

---

## 4. Intervento applicato (2026-12-03)

Tutto il lato PipelineGen del piano è implementato:

- `LocalizedClipPlan.VideoOnly` (da `LocalizedRenderInput.FinalJob`) → profilo `VELOX_OVERLAY_VIDEO_ONLY_V3` e ramo `ExecuteExtended`; il mapper `MapClipPlanToOverlayPlan` omette il blocco audio per quel profilo. Il flag entra nel fingerprint, quindi la cache non può restituire un artefatto della lane locale.
- `MaxDurationMS` limita `DurationMS` del piano e quindi il fingerprint: la variante `contesto-*` non renderizza più l’intera clip sorgente.
- Certificato di copia nel receipt: `RenderOutcome` → `RenderFacts` → `LocalizedClipArtifact` → `LocalizedRenderResult` → `RenderedClipAssetRef` propagano `frame_count`, `duration_us`, `profile_id`, `copy_eligible`, `first_frame_keyframe`, `closed_gop`, `extradata_sha256` (da `output_facts.codec_config_sha256`).
- `finalJobSourceIsExactPreparedFragment` accetta il profilo V3 oltre al V1 canonico, quindi un artefatto di scena esatto entra come `reused` a 0 ms.
- Test: `clip_plan_mapper_video_only_test.go`, `final_job_clip_assets_certification_test.go`, `TestFinalJobExactFragmentAcceptsTheVideoOnlyLane`.
- Payload di verifica: `ops/jobs/finaljob-zero-reencode-verify-20261203.generate.json` (preflight server OK: `delivery_mode=final_video`, `clips=1`).

Cosa resta fuori da questo repository: RenderingGen deve mappare `duration_ms` sui `Canvas.DurationFrames` esatti quando il piano è più corto della sorgente, e Chronon3d deve emettere nativamente `1/90000` sul container NVENC. Fino ad allora V3 paga la canonicalizzazione interna di RenderingGen (un remux/encode) ma il Producer non ricodifica più i segmenti.

## 5. Test e Criteri di Accettazione

1. **Unit & Integration Test (`internal/platform/media/finaljob/` e `internal/capabilities/scripts/finaljob/`):**
   - Un artefatto `Chronon3d` NVENC (`fee62853...`, `1/90000`, `video-only`, `closed_gop=true`, `bf=0`) in un piano `clip-only` prende il ramo **`reused`** quando `FrameCount` coincide (`0` invocazioni `ffmpeg`/`ffprobe`) e il ramo **`copy`** quando `FrameCount < source.Frames` (`0` invocazioni `libx264`).
   - Un piano con due segmenti aventi `extradata_sha256` diversi viene **rifiutato fail-closed** prima dell'invio a Master 51.
2. **Certificazione live su un longform Gratteri/De Gennaro (≥ 50 segmenti):**
   - `segment_prep.encode == 0` (da `57/61` → `0`).
   - `segment_prep.reused + segment_prep.copied + segment_prep.derived == segments`.
   - `split_prepare_ms` scende da **`312s–551s`** a **`< 5s`**.
   - Il video finale assemblato su Master 51 passa `ffprobe` completo e decode frame-by-frame senza flash o errori di decodifica alle giunzioni.

## 6. Evidenza live 2026-12-08

Job `job_1796760179697284029_6a086c6e` (`script.generate`, 6 scene, asset reali
Albano/Romina), SUCCEEDED in 210,9 s; final job remoto
`job_d599c4af900f77da` su Worker 57:

| Campo | Valore |
|---|---|
| `timing.worker.encode_ms` | **0** |
| `timing.worker.frames` | **0** |
| `timing.segment_prep.segments` | 61 |
| `timing.segment_prep.cached` | **61** |
| `timing.segment_prep.windows[*].path` | `cache` su tutte le finestre |
| output | 718.243.063 B, SHA `abdd8eb7…3a81`, Drive `1cPFkKlY…OUYh`, `delivery_status=SUCCEEDED` |

Criteri coperti: `segment_prep.encode == 0` e nessuna finestra ricodificata
(61/61 dalla lane copy). Limiti onesti: tutte le finestre erano già in cache
(`cached=61`), quindi resta non certificata la copia **a freddo**; la run non
emette `split_prepare_ms`, che quindi non è misurabile da questo job; la
verifica frame-by-frame del file Drive non è stata eseguita.
