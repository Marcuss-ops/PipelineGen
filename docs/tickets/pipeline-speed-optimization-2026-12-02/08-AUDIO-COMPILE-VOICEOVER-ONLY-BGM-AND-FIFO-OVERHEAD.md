# Ticket 08 — `audio_compile` impiega 52.5s per `voiceover_only` (inietta BGM+ducking e usa multi-FIFO FFmpeg raw PCM)

**Data:** 2026-12-02  
**Priorità:** P1 — oggi nascosto da `overlay_render`, ma diventa il **nuovo collo di bottiglia** appena i Ticket 01/06/07 portano `overlay_render` sotto i 50s  
**Stato:** APERTO  
**Impatto stimato:** **-45s / -48s** su `audio_compile` (da **52.5s** a **≤ 4–5s**).

---

## 1. Problema ed Evidenza Reale

Su **`de-r8-final-20261202`** (`job_1796214734393528033_5dd1ef99`), il payload dichiara esplicitamente:
```json
"audio": {
  "mode": "COMBINED_TIMELINE",
  "voiceover_languages": ["de"],
  "mix_policy": "voiceover_only"
}
```
Eppure, esaminando `job_results` (`audio_plan` e `audio_metrics`) per `de-r8-final`:
1. **`audio_plan.tracks` contiene comunque una traccia BGM (`bgm3`) con 4 eventi loopati + 5 automazioni di ducking (`-32 dB`)**!
   ```
   track_id=clip_audio  role=CLIP_AUDIO  events=1  (intro 13s)
   track_id=voiceover   role=VOICEOVER   events=5  (scene-01..05, 1138.6s totali)
   track_id=bgm         role=BGM         events=4  (bgm3 loopato su 19m 11s!)
   automation: 5 ducking ramps target=bgm trigger=voiceover gain_db=-32
   ```
2. **`audio_compile` (`pipelinegen-muscles` `render_audio_plan`) impiega `52.46 secondi` (`mix_ms=50.94s`, `aac_encode_ms=50.92s`)** per 19m 11s di audio (`audio_speed = 21.95× realtime`).
3. Su tutti gli altri job Totti `voiceover_only` (`de-r7`: 50.7s, `pl-r7`: 46.3s, `de-r6`: 46.9s, `id-r6`: 38.8s, `tr-cert`: 38.7s), il tempo è sempre **31s–54s**. Appena riduciamo `overlay_render` a 30–50s (Ticket 01/06/07), questi **52.5s** diventano direttamente il collo di bottiglia principale della fase render!

---

## 2. Causa Radice (verificata nel codice Go e Rust)

### Causa A — `applyBackgroundMusicSelection` ignora `MixVoiceoverOnly`
In [`internal/capabilities/scripts/builder.go:677-696`](../../../internal/capabilities/scripts/builder.go):
```go
func applyBackgroundMusicSelection(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy, seed string) error {
	if len(req.BackgroundMusic) > 0 {
		return nil
	}
	if req.Audio != audiocap.AudioModeCombinedTimeline {
		return nil
	}
	track, err := policy.SelectBGM(seed)
    ...
```
La funzione **non controlla `req.MixPolicy`**! Anche quando il chiamante chiede `mix_policy: "voiceover_only"` senza dichiarare `background_music`, `ApplyEditingAssetPolicy` inietta automaticamente `bgm3` con `Loop: true` e `DuckUnderVoiceover: true`, forzando il download/materializzazione di `bgm3.mp3` (`1BiVWCTGOLnaeLmg8lTSSuDzo_gWWz0jq`) e un intero stem writer FFmpeg di mix + ducking!

### Causa B — Architettura multi-processo FFmpeg via FIFO `pcm_f32le` anche per piani a traccia singola
In [`BrainRust/pipelinegen-muscles/src/render_audio_execution.rs:343-450`](../../../../BrainRust/pipelinegen-muscles/src/render_audio_execution.rs):
- Anche quando c'è un solo flusso continuo di voiceover + intro senza sovrapposizioni né automazioni di volume:
  1. Spawna `N` processi FFmpeg **stem writer** (`ffmpeg -i ... -filter_complex_script ... -c:a pcm_f32le -ar 48000 -ac 2 -f f32le <fifo>`), ognuno dei quali decodifica, esegue resample/adelay/volume/afade e scrive **~442 MB di PCM float32 raw** su named pipe (`1151s × 48000 × 2 ch × 4 byte ≈ 442 MB` per stem!).
  2. Spawna un altro processo FFmpeg **encoder** che legge tutti i FIFO `f32le`, li passa attraverso un secondo `filter_complex_script` (`amix`/trim) e infine encoda in `aac` 128k single-thread (`aac_encode_ms = 50.9s`).
- Per concatenare 1 clip intro (13s) + 5 MP3 voiceover (19m) in un singolo processo FFmpeg `concat` + encode AAC veloce servono **3–5 secondi** (~250× realtime), non **52.5s**!

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Non iniettare BGM di default quando il caller dichiara assenza di BGM o `no_bgm` *(verifica semantica di `MixVoiceoverOnly`!)*
1. **Verifica semantica preliminare:** controllare i test in `internal/capabilities/audio/mix_policy_test.go` e `internal/capabilities/scripts/editing_assets_policy_apply_test.go` per distinguere:
   - `MixVoiceoverOnly` vs `MixVoiceoverWithDuckedClip`: nella semantica del repo, `MixVoiceoverOnly` potrebbe indicare *"niente audio originale delle clip di background (solo voiceover)"* pur permettendo BGM editoriale se voluto dal canale!
   - **Fix pulito e non breaking:**
     - Se il payload vuole davvero ZERO BGM (o imposta un esplicito `"background_music": []` / `"disable_bgm": true`), `applyBackgroundMusicSelection` in [`builder.go:677`](../../../internal/capabilities/scripts/builder.go) **deve rispettare l'intento esplicito** (distinguendo campo omesso `nil` da slice vuota esplicita `[]`, o introducendo `audio.disable_bgm: true`).
     - Se il canale Totti **vuole** effettivamente `bgm3`, lasciarlo configurabile ma evitare di iniettarlo a sorpresa quando il payload chiede audio minimale veloce.

### Passo 2 — Aggiungere un Fast-Path single-process FFmpeg in `pipelinegen-muscles` (`-40s / -48s`)
In `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs`:
1. **Rilevare i piani "semplici" (nessuna automazione di ducking complessa, o 1 solo stem effettivo con eventi contigui non sovrapposti):**
   - Eliminare i named pipe FIFO `pcm_f32le` intermedi!
   - Costruire un **singolo comando FFmpeg** con demuxer `concat` (o `filter_complex` diretto `concat=n=6:v=0:a=1`) → `-c:a aac -b:a 128k -ar 48000 -ac 2` direttamente sul file `.m4a.part`.
   - Evita la serializzazione/deserializzazione di **~880 MB–1.3 GB di `pcm_f32le`** attraverso pipe del kernel e riduce i processi FFmpeg da `N+1` a `1`.
2. **Ottimizzare anche il path con BGM + ducking (quando BGM è realmente richiesto):**
   - Profilare quale filtro dentro `job.script` (es. `volume='...'` con espressione valutata per-campione `eval=frame` vs `eval=once` su 19 minuti!) causa il crollo a `22× realtime`!
   - **Sospetto #1 in FFmpeg:** una espressione `volume` con 5 finestre `between(t,...)` valutata **per-sample** (`48.000 × 1.151 = 55 milioni di valutazioni`) o `adelay` su file molto lunghi può facilmente assorbire 35–45 secondi di CPU single-thread!
   - **Soluzione:** sostituire l'espressione per-sample di ducking con `eval=frame` (1 valutazione per frame da 1024 campioni = **1.000× meno valutazioni**!) oppure applicare il volume/ducking direttamente in Rust (in-memory DSP SIMD su `f32` prima di passare a `ffmpeg` o `fdk-aac`/encoder) — un mix + ducking in Rust su 19 minuti di audio dura **< 0.5 secondi**!
3. **Verificare i parametri dell'encoder AAC:**
   - Passare `-aac_coder fast` (o `libfdk_aac` se disponibile nella build FFmpeg locale, altrimenti `aac -aac_coder twoloop` → `fast`) e verificare l'impatto su qualità e tempo di encoding di 19 minuti (tipicamente **2×–4× più veloce**).

### Passo 3 — Verificare il riuso della cache audio (`finalAudioCache`)
- In [`runner_phase_audio.go:290-317`](../../../internal/capabilities/scripts/runner_phase_audio.go), `r.finalAudioCache.Take(compiledAudioPlan, ...)` esiste già ed è keyed su `compiledAudioPlan.PlanSHA256`.
- Assicurarsi che su retry o rerun con lo stesso testo/voce (e senza cambio BGM random), `finalAudioCache` faccia sempre **HIT** (< 0.5s invece di 52.5s!).

---

## 4. Test e Criteri di Accettazione

1. **Benchmark in `BrainRust/pipelinegen-muscles/tests/render_audio_plan.rs`:**
   - Test con audio sintetico da 19 minuti (5 voiceover + intro 13s + BGM loopato con 5 ducking ramps):
     - Path senza BGM (`concat` diretto): **`total_ms <= 5.000 ms`** (>200× realtime).
     - Path con BGM + ducking (`eval=frame` o mixer Rust): **`total_ms <= 8.000 ms`** (>140× realtime), con invarianti di durata (`ValidateMasterAudioInvariants`) e determinismo byte-per-byte preservati.
2. **Unit test Go (`builder_test.go`):**
   - Verificare che un payload con `"background_music": []` esplicito (o `disable_bgm: true`) non riceva `bgm3` da `ApplyEditingAssetPolicy`.
3. **Verifica live su job Totti da ~19 minuti:**
   - `audio_compile / rust / audio_render` scende da **52.5s** a **≤ 5–8s** (`audio_speed >= 150×`).
