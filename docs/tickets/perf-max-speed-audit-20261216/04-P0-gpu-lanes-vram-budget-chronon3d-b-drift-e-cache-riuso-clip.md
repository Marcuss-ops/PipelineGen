# 04 — [P0] Corsie GPU, budget VRAM reale (Whisper 2,24 GB + embedding 1,32 GB + Ollama), drift `chronon3d-b` e 675 re-render duplicati

**Data:** 2026-12-16
**Stato:** CHIUSO OPERATIVAMENTE (2026-12-16 20:00Z): rimosso `overlay.RenderJobID` da `overlayFingerprint` (`internal/capabilities/localization/fingerprint.go`) con test di regressione; drop-in systemd di `chronon3d-b.service` allineati (`10-protect-production.conf`, `10-runtime.conf`, `30-vram-budget.conf`). Deployato il nuovo `pipelinegen` (commit `164648f30`) che contiene il fix del fingerprint. Restano: idle-unload Whisper/Ollama (recupero VRAM) e scaling `gpu_lanes` 3–4 con restart renderinggen. **Aggiornamento 19:20Z:** verifica live — `chronon3d-b` ha i 4 drop-in attivi; VRAM a riposo 447 MiB/16 GB (Whisper 160 MiB, non 2,2 GB; Ollama non caricato); `gpu_lanes` resta 2; il fix fingerprint è attivo dal 19:00 ma nessun job cross-episodio è girato dopo. Pre-deploy: malanga 03 e 05 hanno ri-renderizzato 83 clip ciascuno; malanga 02 ha riusato 30 clip su 83.
**Aggiornamento 20:00Z — chiusura:** Whisper idle-unload attivo (`VELOX_WHISPER_IDLE_UNLOAD_SECONDS=120`, log `idle for 120s: model 'openai/whisper-large-v3-turbo' unloaded from VRAM`, VRAM 2240 → ~168 MiB, ricarica trasparente verificata sul socket con `Pale-Olive.mp4`). Embedding su CPU: rimosso override `PIPELINEGEN_TEXT_EMBEDDING_DEVICE=cuda`, `/health` → `text_device=cpu`, VRAM 1318 → 0 MiB, `/embed` ~1,7 s (prima 0,56 s su GPU). Ollama handoff `UnloadModel` → `keep_alive: "0"` verificato nel codice e con test verdi (`go test ./internal/platform/ollama/client -run TestUnload`, `./internal/capabilities/scripts/usecase/gencore -run TestEngineUnload`). Terza corsia: `chronon3d-c.service` creato/installato/abilitato con i 4 drop-in, 3 socket attivi; config allineate (`gpu_lanes: 3`, `pipeline_workers: 4`, `overlay_render_concurrency: 3`, `localized_render_global_concurrency: 3`) e `check_gpu_lane_profiles.py` OK. Trovato e corretto l'override residuo in `/etc/pipelinegen/pipelinegen.env` (`RENDERINGGEN_GPU_LANES/SLOTS=1` letto via `EnvironmentFile` di `agent-auth.conf`, che vinceva sul drop-in `gpu-slots.conf` 3/3): ora `/ready` → `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`, log renderinggen `gpu_lanes=3 sockets=3 lanes_per_socket=1`. VRAM a riposo 20:00Z: **1161 MiB** su 16.376 (Whisper 168, chronon 3×121 + 673 dopo un job, embedding 0, Ollama 0; `ollama ps` vuoto). Test fingerprint localization verdi (`TestOverlayFingerprint|TestFingerprint`). Resta solo la misura su un batch reale con 3 corsie e su job cross-episodio (coda vuota al 20:00Z).
**Priorità:** P0 — elimina P0 — elimina fino al **67% dei render GPU duplicati** e prepara in sicurezza lo scaling a 3–4 corsie GPU
**Area:** `/etc/systemd/system/chronon3d-b.service`, `/etc/renderinggen/renderinggen.yaml`, `refactored/config.yaml`, `refactored/internal/capabilities/localization/fingerprint.go`, `refactored/internal/capabilities/localization/service.go`, `refactored/internal/platform/overlays/gpu_gate.go`, Whisper / Ollama VRAM lifecycle
**Verdetto rispetto a `perf-waste-20261216/02`:** Ticket 02 ha ragione che 2 corsie limitano il throughput, ma:
1. **ha mal diagnosticato `lane_wait`** (`renderinggen_worker_lane_wait_seconds` è **0,1 ms p50**, le corsie sono **34% idle**; i 496 s/2.301 s sono coda di batch da 83 clip gettate insieme su 2 slot);
2. **ha sbagliato i conti VRAM** (ignorando **2.240 MiB di Whisper** + **1.318 MiB di `embedding_server`** residenti a riposo sulla A4000!);
3. **ha ignorato il drift di `chronon3d-b.service`** (senza VRAM budget né `CPUWeight`);
4. **ha completamente mancato lo spreco più grande di tutti dopo il Debug build:** **675 render su 1.013 oggi (67%!) erano ri-renderizzazioni delle stesse 338 clip `yt_` fino a 9 volte ciascuna!**

---

## 1. Evidenza forense verificata (2026-12-16)

### 1.1 675 render duplicati sulle stesse 338 clip `yt_` oggi!
Dai log live di `renderinggen-worker` di oggi (1.013 render completati):
- Render totali: **1.013**, `job_id` unici: **1.013**, clip `yt_` uniche: **338**.
- Clip `yt_` renderizzate più di una volta oggi: **254**, per un totale di **675 render extra** (es. `yt_VHR5x1pon_k_130_145_v1` **9×**, `yt_o7RqneY0p7Y_1202_1237_v1` **9×**, `yt_o7RqneY0p7Y_2354_2389_v1` **9×**).
- **Prova fumante di cache miss ingiustificato** (stessa clip, stessa lingua, stessi 840 frame, **stesso esatto hash ASS `e3ca298252a36222`**, ma `overlay-v7` diverso tra episodio 07 ed episodio 05!):
  ```text
  07:36:20 frames=840 job_id="yt_o7RqneY0p7Y_1202_1237_v1:it:overlay-v7:1f5a391deaba43ea:ass:e3ca298252a36222" parent="garlasco-only-07-..."
  08:30:04 frames=840 job_id="yt_o7RqneY0p7Y_1202_1237_v1:it:overlay-v7:bc1076d6e2296194:ass:e3ca298252a36222" parent="garlasco-only-05-..."
  ```
- Causa nel codice (`refactored/internal/capabilities/localization/fingerprint.go:112-128`):
  ```go
  func overlayFingerprint(plan LocalizedClipPlan) string {
      for _, overlay := range plan.Overlays {
          parts = append(parts,
              strings.TrimSpace(overlay.RenderJobID),   // <-- LEAK DI IDENTITÀ JOB/EPISODIO!
              strings.TrimSpace(overlay.PlanFingerprint),
              ...
  ```
  Includere `overlay.RenderJobID` (o dettagli job-specific) dentro `Fingerprint(plan)` fa sì che **la stessa identica clip con gli stessi overlay e gli stessi sottotitoli ottenga un fingerprint diverso in ogni episodio**, azzerando il riuso cross-episodio! Sui 5 episodi Malanga ci sono **830 riferimenti a clip `yt_` ma solo 188 clip uniche** (20–38 clip condivise per coppia di episodi!).

### 1.2 Stato reale VRAM sulla NVIDIA RTX A4000 (16.376 MiB)
Misura live `nvidia-smi` **a riposo (0 render attivi, 0 modelli Ollama caricati)**:
| Processo | PID | VRAM usata | Note |
|---|---:|---:|---|
| `.venv-whisper/bin/python3` | 1924 | **2.240 MiB** | **Residente fisso su GPU anche senza trascrizioni!** |
| `embedding_server` (`python3`) | 1257 | **1.318 MiB** | Residente fisso su GPU |
| `chronon3d` (idle) | 1178 | **739 MiB** | Sale a ~1.030–1.500 MiB durante render |
| `chronon3d-b` (idle) | 1183 | **739 MiB** | **Senza `30-vram-budget.conf`!** |
| **Totale a riposo** | — | **5.117 MiB** | Liberi: **10.860 MiB** prima di Ollama (~5–6 GB) e render! |

Se Ollama carica `gemma4:e4b` (~5,5 GB) mentre girano 3–4 daemon Chronon (~1,3 GB × 4 = 5,2 GB) + Whisper (2,24 GB) + embedding (1,32 GB) = **14,3–15,5 GB** → a un soffio dall'OOM `VK_ERROR_OUT_OF_DEVICE_MEMORY` già visto il 2026-11-22!

### 1.3 Drift di configurazione e metriche reali worker
- `chronon3d.service` ha i drop-in `10-protect-production.conf`, `10-runtime.conf` (`CHRONON_RENDER_JOB_SLOTS=1`, `CHRONON_ENCODER_SESSION_REUSE=1`), `30-vram-budget.conf` (`CHRONON_VRAM_HARD_LIMIT_MB=12288`, `SOFT=10240`).
- `chronon3d-b.service` **non ha nessuno dei tre drop-in** (soprattutto manca il tetto hard VRAM!).
- Metriche Prometheus `:8085/metrics`:
  - `renderinggen_worker_lane_wait_seconds_sum = 0.035s` su 327 job (**0,1 ms p50**).
  - `renderinggen_worker_lane_state_seconds_total{state="idle"} = 6.554,6s` (**34% idle!**) vs `render = 12.886,8s`.
  - `renderinggen_worker_gpu_gap_seconds_sum = 2.138,6s` su 325 job (**6,6 s di gap medio tra un render e il successivo**!).
- Log `pipelinegen`: **1.948** righe oggi `"localization: render_concurrency request exceeds the global render gate"`.

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Passo 1 — Riparare la chiave di cache cross-episodio (`Fingerprint`) per eliminare i re-render duplicati
1. Ispezionare i due piani reali di `yt_o7RqneY0p7Y_1202_1237_v1` (episodio 07 vs 05) per elencare tutti i campi di `Fingerprint(plan)` in `refactored/internal/capabilities/localization/fingerprint.go:51-128` che differiscono a parità di risultato visivo.
2. In `fingerprint.go:112-128` (`overlayFingerprint`):
   - Rimuovere `overlay.RenderJobID` dal calcolo del fingerprint quando `overlay.PlanFingerprint` + `overlay.RenderKey` + `overlay.SourceVideoAssetID` + `StartUS` + `EndUS` già identificano univocamente i byte dell'overlay! (Un `RenderJobID` è identità di coda/run, NON contenuto visivo — viola il commento stesso di `fingerprint.go:27`: *"Fields that do NOT change the rendered bytes are deliberately excluded: JobID, SceneID..."*!).
3. Aggiungere un log strutturato di debug/metrica `localized_render_cache_hit_total` / `localized_render_cache_miss_reason` che registra quale componente del fingerprint ha causato il miss rispetto all'ultimo render della stessa `(clip_id, language)`.
4. Test di regressione in `fingerprint_test.go`: due `LocalizedClipPlan` appartenenti a due episodi diversi con la stessa clip, stesso testo/ASS, stessi overlay (`PlanFingerprint` uguale, `RenderJobID` diverso) **devono produrre lo stesso `Fingerprint`** e fare **cache hit** nel secondo episodio.

### Passo 2 — Allineare `chronon3d-b.service` e versionare i drop-in comuni
1. Creare `/etc/systemd/system/chronon3d-b.service.d/` con i 3 drop-in identici a `chronon3d.service.d/`:
   - `10-protect-production.conf` (`CPUWeight=800`, `IOWeight=800`, `OOMScoreAdjust=-500`)
   - `10-runtime.conf` (`CHRONON_RENDER_JOB_SLOTS=1`, `CHRONON_ENCODER_SESSION_REUSE=1`, `VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/nvidia_icd.json`)
   - `30-vram-budget.conf` (`CHRONON_VRAM_HARD_LIMIT_MB=12288`, `CHRONON_VRAM_SOFT_LIMIT_MB=10240`)
2. Versionare i drop-in in `refactored/scripts/systemd/chronon3d@.service` (template systemd unico per `chronon3d@a`, `chronon3d@b`, `chronon3d@c`, `chronon3d@d`, ciascuno con `RuntimeDirectory=chronon3d-%i` e `-s /run/chronon3d-%i/chronon.sock`) così ogni nuova istanza eredita automaticamente VRAM budget, CPUWeight e ICD!

### Passo 3 — Recuperare ~2,24 GB di VRAM a riposo da Whisper e certificare l'handoff Ollama
1. Verificare il processo PID `1924` (`.venv-whisper/bin/python3`, **2.240 MiB VRAM**):
   - Se è un daemon persistente di `faster-whisper`: aggiungere un **idle-unload timer** (es. 120 s di inattività → `del model; gc.collect(); torch.cuda.empty_cache()` oppure scaricare il modello dal processo worker) così quando girano i longform (`script.generate`) la GPU recupera **+2,24 GB di VRAM**!
2. Verificare che l'handoff `keep_alive=0` verso Ollama prima della fase `VOICEOVER`/render (`PIPELINEGEN_OLLAMA_KEEP_ALIVE=15m` in `ollama-keepalive.conf`) scarichi davvero `gemma4:e4b` dalla VRAM prima di far partire le corsie GPU (confrontare `nvidia-smi` prima/dopo il boundary `SCRIPT → VOICEOVER`).
3. Verificare anche se `embedding_server` (`1.318 MiB`) può girare su CPU (24 core disponibili, host 72% idle!) o con `fp16`/ONNX quantizzato (~350 MiB invece di 1.318 MiB) — liberando un altro **~1 GB VRAM**!

### Passo 4 — Scalare a 3 (e 4) corsie GPU **DOPO** Ticket 01 (binario `Release`) e Passo 3
1. Con il binario `Release` attivo, misurare su 2 render concorrenti + Ollama (worst-case):
   ```bash
   nvidia-smi --query-gpu=timestamp,memory.used,memory.free,utilization.gpu,utilization.enc,power.draw \
     --format=csv -l 1
   ```
   **Nota fondamentale:** osservare anche **`utilization.enc`** (NVENC hardware engine della RTX A4000!). La RTX A4000 ha 1 chip NVENC capace di ~3–5 sessioni 1080p24 contemporanee, ma se `utilization.gpu` o `utilization.enc` è già >85% con 2 corsie Release, aggiungere una 4ª corsia non dà guadagno e aumenta solo il rischio VRAM.
2. Calcolare `slot_max = floor((16376 * 0.90 - VRAM_residenti - VRAM_ollama_peak) / VRAM_per_chronon_render)`.
3. Con `slot_max >= 3`, attivare `chronon3d-c` (e `chronon3d-d` se `slot_max >= 4`), allineando **in un solo deploy atomico** tutti e 5 i punti:
   - `/etc/systemd/system/chronon3d-c.service` (+ i 3 drop-in!)
   - `/etc/renderinggen/renderinggen.yaml`: `worker.gpu_lanes: 3`, `worker.pipeline_workers: 4` (per azzerare i **6,6 s di `gpu_gap_seconds`** preparando il job successivo mentre i 3 render girano!), e `chronon.socket_paths` con 3 socket.
   - `/etc/systemd/system/pipelinegen.service.d/gpu-slots.conf`: `RENDERINGGEN_GPU_SLOTS=3` (e `RENDERINGGEN_GPU_LANES=3` così `/ready` riporta `parity_ok=true`!).
   - `refactored/config.yaml`: `localized_render_global_concurrency: 3` e `overlay_render_concurrency: 3`.
   - Verificare in `refactored/internal/capabilities/localization/service.go` il clamp della richiesta di concorrenza per eliminare i **1.948** log ripetitivi `"render_concurrency request exceeds the global render gate"` (loggarlo 1 volta per run a `Debug`, non 1.948 volte a `Info`).

---

## 3. Criteri di accettazione

- [ ] `overlayFingerprint` ripulito da `RenderJobID` (fatto, test verdi): su due episodi con clip condivise, **0 re-render duplicati** (cache hit rate > 90% sulle clip condivise) — da misurare al primo job cross-episodio post-deploy.
- [x] `chronon3d-b` (e `chronon3d-c`) hanno `30-vram-budget.conf` + `10-protect-production.conf` + `10-runtime.conf` (+ `10-session-reuse.conf` su C).
- [x] VRAM a riposo ridotta da 5,1 GB a **1161 MiB** (<2,5 GB) con Whisper idle-unload (168 MiB), embedding su CPU (0 MiB), Ollama scaricato (0 MiB).
- [x] Parità verificata: log `lane/daemon parity: gpu_lanes=3 transport=ipc sockets=3 ... lanes_per_socket=1` e `/ready` `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`.
- [ ] `renderinggen_worker_gpu_gap_seconds` medio ridotto da **6,6 s** a **<1,5 s** con `pipeline_workers=4` — da misurare su job reale.
- [ ] Batch reale con 3 corsie: VRAM picco < 12 GB, zero `VK_ERROR_OUT_OF_DEVICE_MEMORY`, wall episodio ridotto ≥ 30% — coda vuota al 20:00Z.

---

## 4. Rischi e rollback

- **OOM GPU:** tetto hard `CHRONON_VRAM_HARD_LIMIT_MB=12288` attivo su **tutti** i daemon; in caso di contesa, rollback immediato a 2 corsie (`gpu_lanes: 2`, `RENDERINGGEN_GPU_SLOTS=2`, `systemctl disable --now chronon3d-c`).
- **Cache hit errato su overlay diversi:** test unitario dedicato in `fingerprint_test.go` che verifica che cambiare `PlanFingerprint`, `RenderKey`, `StartUS` o `EndUS` di un overlay produca sempre un `Fingerprint` diverso.
