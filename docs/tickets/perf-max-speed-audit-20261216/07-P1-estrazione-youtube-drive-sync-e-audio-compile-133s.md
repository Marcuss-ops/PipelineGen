# 07 — [P1] Eliminare gli sprechi di pipeline: `audio_compile` (133,8 s → <10 s), 3.079 upload Drive sincroni, estrazione YouTube single-pass/NVENC e `asset.text.materialize`

**Data:** 2026-12-16
**Stato:** APERTO (2026-12-16): nessun intervento implementato in questa tornata. Restano da fare: audio_render foreground/BGM lineare (Rust), upload Drive asincroni su outbox per `youtube_clip`/`clip_metadata`, taglio YouTube NVENC per overlay, `ClipWindowExistencePort` + indice unico PG, `asset.text.materialize`. Richiedono build Rust/Go dedicate e verifica end-to-end. **Aggiornamento 19:20Z:** misure di oggi confermate — `audio_compile` 17 run, media 132 s (max 262 s); job `asset.text.materialize` 183 × 35 s (max 542 s, totale 6.399 s); job `youtube_clip.extract` 94 × 207 s (max 731 s, totale 19.484 s); `youtube.cut` 777 × 25 s. Sui 6 episodi Garlasco/Malanga riusciti: `audio_compile` 100–262 s, `remote_final_job` 150–326 s.
**Priorità:** P1 — **>7,5 ore di lavoro cumulato oggi** tra `youtube.cut` (5,39 h), `audio_compile` (36 min, fino a 4,3 min/episodio!), `asset.text.materialize` (1,78 h) e 3.079 upload Drive
**Area:** `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs`, `refactored/internal/capabilities/assets/videomuscles/youtube_pipeline.go`, `refactored/internal/capabilities/mediaexec/cut_mode_resolver.go`, `refactored/internal/capabilities/youtube/ports/ports.go`, `refactored/internal/app/modules/assets/register_sourcing.go`, Drive publisher su `youtube_clip` / `clip_metadata`
**Verdetto rispetto a `perf-waste-20261216/05`:**
- **Confermati:** `777` `youtube.cut` × `25,0 s` = **19.399 s (5,39 h)**, `94` `segment_fanout` × `168,4 s`, `94` `section_staging` × `85,0 s`, `5/89` video estratti 2 volte oggi.
- **Corretto l'equivoco sulle clip condivise:** sulle **777** finestre estratte oggi, **772 sono UNICHE e solo 5 sono duplicate**. Le 20–38 clip condivise tra gli episodi Malanga erano **già in catalogo** (non riestratte da YouTube; il loro spreco era nei 675 re-render GPU del Ticket 04!).
- **Aggiunti 3 enormi sprechi omessi da Ticket 05:**
  1. **`audio_compile` / `rust audio_render` = 133,8 s medi, max 259,6 s (4,3 MINUTI!) per episodio** (`2.153 s` oggi)!
  2. **3.079 upload Google Drive sincroni oggi** (`1.544` `youtube_clip` + `1.535` `clip_metadata`) nonostante `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`!
  3. **`youtube.transcript` (4.678 s = 1,3 h) + `asset.text.materialize` (183 job × 35 s, max 542 s = 1,78 h)**.

---

## 1. Evidenza forense verificata (2026-12-16)

### 1.1 Perché `audio_compile` impiega 133,8 s (max 259,6 s = 4,3 minuti!) per episodio
Da `run_stage_observations` e `run_operation_observations` oggi:
- `audio_compile`: 20 run, avg **107,7 s**, totale **2.153,2 s**.
- `rust audio_render`: 16 run, avg **133,85 s**, **max 259,6 s** (4,3 minuti per un singolo file audio AAC!!).
  - `audio mix`: avg **132,64 s**; `audio aac_encode`: avg **132,62 s**.
- **Causa esatta nel codice (`BrainRust/pipelinegen-muscles/src/render_audio_execution.rs:121-151`):**
  ```rust
  fn linear_plan(chains: &[ChainSpec]) -> bool {
      if chains.is_empty() || chains.len() > SINGLE_PASS_MAX_CHAINS { return false; }
      ...
      intervals.windows(2).all(|pair| pair[0].1 <= pair[1].0)
  }
  ```
  - Negli episodi longform da 35–50 minuti c'è una traccia **BGM** che si sovrappone temporalmente alle 84 clip/voiceover!
  - Di conseguenza `linear_plan()` restituisce **`false`** → cade nel vecchio percorso **`STEM_FANOUT = 4` FIFO raw-PCM** dove 4 processi `ffmpeg` generano ciascuno **40 minuti di silenzio `adelay` in raw PCM f32le** su ogni evento e li pompano attraverso 4 named pipe a un 5º processo `ffmpeg` che li decodifica di nuovo e li codifica AAC! (Lo stesso commento alle righe 129–134 ammette che quel round-trip FIFO costava 277 s su 47 minuti!)

### 1.2 3.079 upload Google Drive oggi (4 upload per ogni clip YouTube!)
Dai log live `pipelinegen` (`delivery: file published`):
- `1.544` upload `destination="youtube_clip"`
- `1.535` upload `destination="clip_metadata"` (sotto `youtube_subtitles/<video_id>`)
- Totale: **3.079 upload Google Drive sincroni** su 771 clip estratte! Ognuno fa una round-trip HTTPS + verifica (`drive upload verified`: 3.079 log, `putFile: skip requested`: 1.544 log).

### 1.3 Estrazione YouTube: 3 transcode e 19.399 s di `youtube.cut`
- `777` `youtube.cut` × `25,0 s` medi = **19.399 s (5,39 ore)**!
- Ogni clip subisce oggi **3 transcode**:
  1) `youtube.cut` → `CutAndNormalize` (x264 canonico CPU: **25 s/clip**!)
  2) `Chronon3d` → NVENC (render overlay/sottotitoli)
  3) `RenderingGen` → x264 canonico CPU (**6,45 s/clip**, eliminato dal Ticket 02!)
- `5` video su `89` estratti due volte oggi (`eaAHXmTPJEA`, `7OfS7QktN1s`, `GFTvB4IUHGk`, `yaRtOgOrkTU`, `WQg_v_4tzQM`) e `5` finestre duplicate su `777`.
- `YouTubeClipExistencePort.FindExistingClipID(ctx, videoURL)` (`internal/capabilities/youtube/ports/ports.go:218-227`) deduplica solo per URL, non per `(video_id, start_ms, end_ms)`.

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Intervento A — `audio_compile` / `rust audio_render` da **133,8 s → < 10 s** (13× più veloce!)
1. **Riconoscere la struttura reale dei longform (`1 traccia foreground lineare + 1 traccia BGM`)** in `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs`:
   - Partizionare `chains` in:
     - `foreground_chains` (voiceover + audio clip originali): **non si sovrappongono tra loro** (verificato con `intervals.windows(2).all(|p| p[0].1 <= p[1].0)`!).
     - `background_chains` (BGM / bed, tipicamente 1–2 tracce lunghe).
   - **Invece di 84 `adelay` fino a 40 minuti + `amix` su 4 FIFO:**
     a) Per `foreground_chains`: costruire una **sequenza lineare** con `concat=n=K:v=0:a=1` inserendo solo gli eventuali gap di silenzio (`anullsrc=d=<gap>`) tra un segmento e il successivo — **ZERO `adelay` da 40 minuti!** Un singolo stream PCM lineare in tempo O(durata), non O(N × durata)!
     b) Se esiste `background_chains`: mixare in un **unico processo `ffmpeg`** (`[fg][bgm]amix=inputs=2:duration=first:normalize=0`, più eventuale ducking/limiter) e codificare direttamente in AAC!
   - **Risultato atteso:** da **133,8 s (max 259,6 s)** con 5 processi e 4 FIFO raw-PCM a **5–12 s** con 1 processo `ffmpeg` (a parità bit-level di loudness/LUFS e durata esatta!).
2. **Test di parità audio in `BrainRust/pipelinegen-muscles/tests/render_audio_plan.rs`:**
   - Benchmark su una timeline longform da 40 minuti (84 segmenti foreground + 1 BGM): confrontare durata esatta (tolleranza 0 ms), RMS/LUFS (tolleranza ±0,1 dB), e tempo parete (**target < 15 s**).
3. Ricompilare `bin/pipelinegen-muscles` in `--release` e verificare anche perché `ps aux` mostrava 15 processi `bin/pipelinegen-muscles` residenti (pool size / idle reaper).

### Intervento B — Rendere asincroni i **3.079 upload Drive** di `youtube_clip` e `clip_metadata`
1. Verificare il percorso in `refactored/internal/capabilities/youtube/` e `refactored/internal/capabilities/assets/` che chiama `delivery: file published` per `youtube_clip` e `clip_metadata`:
   - I byte della clip tagliata e delle tracce testo sono già persistiti e content-addressed in **CAS locale + ObjectStore + PostgreSQL media catalog** (`youtube.commit` impiega 0,1 s!).
   - Spostare il backup/sync su Google Drive di `youtube_clip` e `clip_metadata` su un **outbox worker asincrono** (esattamente come già fatto con `VELOX_YOUTUBE_ASYNC_ENRICHMENT=true` per l'arricchimento Ollama!), oppure rispettare `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` saltando l'upload sincrono su Drive per le clip intermedie e caricandole in batch/background con rate limit.
2. **Guadagno:** azzera 3.079 round-trip HTTPS sincroni dal tempo parete dei job `youtube_clip.extract` e `asset.text.materialize`.

### Intervento C — Estrazione YouTube più veloce (eliminare il 1º transcode CPU inutile + riuso finestra)
1. **Usare `h264_nvenc` (o fast intermediate / `CutCopy`) nel taglio `youtube.cut` per clip destinate a overlay:**
   - Aggiungere al payload/request un campo esplicito `extraction_target: "overlay" | "publish"` (default `"publish"` per retrocompatibilità).
   - Se `extraction_target == "publish"`: mantenere il percorso canonico attuale (e preferire `CutCopy` quando già conforme).
   - Se `extraction_target == "overlay"` (caso Malanga/Garlasco, dove la clip passerà **sempre** da Chronon3d):
     - Non usare `libx264` CPU lento da 25 s/clip!
     - Usare `CutCopy` frame-accurate (con keyframe-aligned seek o NVENC `-c:v h264_nvenc -preset p1 -cq 19` a 2–3 s/clip invece di 25 s/clip CPU!), marcando l'asset `artifact_role=intermediate` (mai `assembly_ready` diretto per pubblicazione senza render).
     - Atteso: `youtube.cut` scende da **25,0 s/clip** a **2–4 s/clip** (**–80% tempo di taglio**, da 5,4 h a ~45 min!).
2. **Riuso per finestra `(source_video_id, start_ms, end_ms, keep_audio, audio_profile)`:**
   - Aggiungere port `ClipWindowExistencePort` in `internal/capabilities/youtube/ports/ports.go` + adapter PostgreSQL in `internal/app/modules/assets/register_sourcing.go`.
   - Migrazione PostgreSQL con indice unico parziale sulla tupla finestra+audio.
   - Invocarlo prima di pianificare `youtube.cut` in `youtube.segment_fanout`: su hit → riusa l'asset esistente (fail-closed su errore DB).
3. **Cache del mirror di sezione (`youtube.section_staging`):**
   - Verificare perché i 5 video su 89 sono stati scaricati due volte: consultare il mirror/cache locale per `(video_id, section_start, section_end)` prima di invocare `yt-dlp`.
4. **Verificare la concorrenza effettiva di `youtube.segment_fanout`:**
   - Confrontare timestamp sovrapposti nei log `youtube.cut` con `youtube_global_concurrency: 6` e `youtube_section_concurrency: 3` (`config.yaml:97,100`) e `VELOX_CONCURRENT_VIDEO_EXTRACTS=6`: se il fan-out serializza un collo (es. upload Drive sincrono o lock SQLite), l'Intervento B lo sblocca immediatamente.

### Intervento D — `asset.text.materialize` (183 job × 35 s, max 542 s)
1. Profilare i job `asset.text.materialize` > 60 s (`max 542 s` = 9 minuti!): verificare se stanno pagando cold-start di Whisper/Argos, retry 502 su trascrizioni o upload Drive sincrono di file `clip_metadata` (Intervento B).
2. Assicurare che i 4 slot Whisper (`VELOX_WHISPER_MAX_CONCURRENCY=4`) vengano sfruttati in parallelo senza serializzazione sul singolo worker o lock di catalogo.

---

## 3. Criteri di accettazione

- [ ] `audio_compile` / `rust audio_render` su episodio Malanga 40 min: scende da **133,8 s (max 259,6 s)** a **< 15 s**, con parità durata e LUFS verificata in test.
- [ ] `youtube_clip.extract` non esegue più upload Drive sincroni sul critical path (0 ms di Drive wait per clip; sync asincrono verificato in outbox).
- [ ] `youtube.cut` per clip `overlay`: scende da **25,0 s** a **< 5 s/clip**.
- [ ] `ClipWindowExistencePort` + indice unico PG attivi: 0 riestrazioni sulla stessa finestra `(video_id, start, end, audio)` e 0 download doppi dello stesso video mirrorato.

---

## 4. Rischi e rollback

- **Parità audio del nuovo path `concat + amix(2)`:** test golden che confronta waveform/LUFS/durata col path `STEM_FANOUT` precedente; flag `VELOX_AUDIO_LINEAR_FG_MIX=0` per rollback istantaneo.
- **Intermedio non certificato pubblicato direttamente:** validazione fail-closed in `finaljob` e preflight che rifiuta asset `intermediate` per pubblicazione diretta senza render.
- **Drive async:** i consumatori locali leggono già da CAS/ObjectStore/PG; il worker outbox garantisce delivery eventuale su Drive con retry esponenziale.
