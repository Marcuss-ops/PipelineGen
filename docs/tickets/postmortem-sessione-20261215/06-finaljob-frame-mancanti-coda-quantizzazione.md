# Ticket 06 — `final_job` V2: 2–3 frame mancanti in coda (`needs 3 more frames but source has no spare frames`)

**Stato:** CODICE COMPLETATO — piano ancorato alla timeline PCM/video canonica: il padding AAC (fino a 65 ms) non gonfia più `neededFrames`; test di regressione a 92 segmenti con +52 ms e test fail-closed per buco da 12 frame verdi. Resta la verifica live ffprobe su un longform reale.
**Priorità:** P0 (fallimento deterministico all'85% in `PUBLISHING_DOCUMENTS`, dopo l'intero render)
**Area:** Final Job Plan Compiler / Audio-Video Grid Alignment (`internal/capabilities/scripts/finaljob`, `internal/capabilities/scripts/audio`, `internal/kernel/job`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 7856 e 26371):
- `garlasco-impronta-33-20261214-r9` (15:57 UTC) fallisce all'85% (`PUBLISHING_DOCUMENTS`) con:
  ```text
  final_job V2 trailing segment "segment-0091" needs 2 more frames but source "4b631c0d..." has no spare frames
  ```
- `garlasco-impronta-33-20261214-r10` (16:10:56 UTC) fallisce nello stesso punto con:
  ```text
  final_job V2 trailing segment "segment-0091" needs 3 more frames but source "4b631c0d..." has no spare frames
  ```
- Il codice interessato è in `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:320-420`, dove è già stata aggiunta la telemetria (`required_end_frame`, `video_end_frame`, `source_in_us`, `source_duration_us`, `asset_duration_us`, `asset_frames`, `fps`).

---

## 2. Causa radice nel codice (quantizzazione accumulata + arrotondamento AAC)

Ispezionando `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:325-413` e `484-536`:
1. **Troncamento cumulativo (`floor`) sui segmenti video:**
   - Alla riga 489: `endFrame := FinalJobFrameAtUS(overlay.EndUS, fpsNum, fpsDen)` usa il troncamento al frame intero inferiore (*floor*) per non chiedere a un singolo artifact un frame parziale che non contiene.
   - Su un longform con **80–100 segmenti** (es. `segment-0091`), ogni confine fra segmenti/overlay che non cade su un multiplo esatto di `1_000_000 / 24 = 41.666,666... µs` può perdere frazioni di frame che, sommate lungo la timeline o all'ultimo taglio, creano uno scarto di 1–2 frame rispetto alla durata totale.
2. **Espansione della durata audio master dovuta al framing AAC (1024 campioni a 48kHz):**
   - L'encoder AAC aggiunge **priming delay + padding finale** al multiplo di 1024 campioni (~21,33 ms per frame AAC; 2 frame AAC + encoder priming ≈ 42–64 ms = **1–2 frame video a 24fps**!).
   - Quando `neededFrames` viene calcolato dalla durata del file AAC finale (e arrotondato per eccesso `ceil` alla griglia 24fps), il risultato supera la somma dei frame video renderizzati di **2 o 3 frame**.
3. **Limiti dell'attuale gestione in coda (`final_job_compiled_plan.go:380-412`):**
   - Se `missing == 1`, il compilatore accetta il final-frame hold del muxer (o assorbe 1 frame in un precedente `StockPoolSlot`).
   - Se `missing >= 2`, fallisce `fail-closed` perché l'ultimo asset (`4b631c0d...`) è consumato fino all'ultimo frame (`available == 0`).

**Perché NON bisogna alzare la tolleranza a 3–5 frame:**
Alzare `if missing <= 3` maschererebbe un reale bug di sincronizzazione A/V e potrebbe introdurre desincronizzazione o black-frame/freeze visibili sul Master remoto (che valida rigidamente `timeline_frames == plan_duration_frames`).

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Finché il compilatore video ragiona in microsecondi troncati per scena e il master audio è misurato **dopo** il padding AAC senza quantizzazione condivisa alla griglia video, qualsiasi longform con 50–100 segmenti potrà riprodurre lo scarto di 2–3 frame all'85%.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Diagnostica esatta delle due sorgenti di scarto (PCM vs AAC vs somme video)
1. Estendere la telemetria del dry-run/compilatore (`final_job_compiled_plan.go` e `final_job_plan_dry_run.go`) registrando in modo strutturato:
   - `pcm_master_duration_us` (durata del master PCM *prima* dell'encode AAC);
   - `aac_master_duration_us` (durata del file AAC *dopo* l'encode, letta da `ffprobe` — il delta `aac - pcm` isola esattamente il padding AAC);
   - `sum_scene_declared_us` vs `sum_video_rendered_frames * frame_us` (il delta isola il drift cumulativo di `FinalJobFrameAtUS`).

### Fase B — Cambiamento strutturale 1: Griglia video a frame interi come SSOT della timeline
1. **Quantizzazione alla sorgente (`scenetimeline.ResolveScenes` / `audio/canonical_timeline.go`):**
   - Passare `outputFPS = (fpsNum, fpsDen)` (es. `24/1`) al risolutore della timeline canonica.
   - Ogni scena non-fissa (voce/epilogo/stock) viene arrotondata a un **numero intero di frame video** (`scene.FrameCount = ceil(audio_us * fpsNum / (1_000_000 * fpsDen))`, `scene.DurationUS = FinalJobFrameStartUS(scene.FrameCount, fpsNum, fpsDen)`).
   - I cursori cumulativi `TimelineStartFrame` e `TimelineEndFrame` vengono calcolati **per somma intera di frame** (`nextFrame += seg.FrameCount`), MAI convertendo avanti e indietro tra microsecondi floating/interi troncati (`FinalJobFrameAtUS(endUS) - FinalJobFrameAtUS(startUS)`), che introduce errori ±1 frame su confini non divisibili per 24.
2. **Contratto di render delle clip localizzate:**
   - Quando `PipelineGen` chiede un render di scena al worker remoto (`LocalizeInput`), passare `TargetFrameCount` (o `DurationUS` già multiplo esatto della griglia 24fps) e certificare che l'artifact prodotto contenga **esattamente** `FrameCount >= TargetFrameCount` (mai 1 frame in meno!).

### Fase C — Cambiamento strutturale 2: Allineamento del master audio alla griglia video (zero drift AAC)
1. **Target esatto del master audio:**
   - La durata target del master audio è **definita dalla somma dei frame video della timeline canonica** (`video_total_us = FinalJobFrameStartUS(video_total_frames, fpsNum, fpsDen)`), verificando prima che `pcm_audio_end_us <= video_total_us` (con eventuale padding di silenzio PCM fino a `video_total_us` se l'audio è più corto di qualche millisecondo).
2. **Gestione esplicita del priming/padding AAC:**
   - Calcolare `neededFrames` nel final job dalla **durata certificata della timeline canonica / PCM** (che è già esatta sul reticolo 24fps), e passare esplicitamente al muxer Master `audio_trim_duration_us = video_total_us` (o usare l'edit-list/trim MP4 standard `elst` / `-shortest` governato dal video certificato), anziché lasciare che 2 frame di silenzio di padding AAC gonfino `neededFrames` di +2/+3 frame oltre la fine reale del parlato e del video!
3. **Caso limite su clip fissa finale (`segment-0091` non-stock):**
   - Se l'ultima scena del video è una clip fissa (non `StockPoolSlot`) con `FrameCount` fisico leggermente inferiore al parlato residuo di 1–2 frame, **intercettarlo nel preflight/dry-run locale** prima del submit al Master, oppure appendere un micro-tail certificato (o un frame di chiusura/fade) esplicitamente modellato nel piano — mai arrivare all'85% per poi scoprire `has no spare frames`.

### Fase D — Regression test completi
1. Aggiungere in `internal/capabilities/scripts/finaljob/final_job_frame_coverage_diagnostics_test.go`:
   - Test con **92 segmenti** a 24fps con durate non multiple di `41666 µs` + master AAC con `+52ms` di padding encoder: verificare che `video_end_frame == required_end_frame` (delta 0, massimo 1) e **zero** errori `needs 2/3 more frames`.
   - Test con vero buco di copertura (es. scena mancante di 500ms / 12 frame): verificare che continui a fallire `fail-closed` (nessun allentamento di tolleranza!).

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Il calcolo della timeline finale usa segmenti a frame interi (`TimelineStartFrame`, `FrameCount`) e il piano non viene più sovrascritto dalla durata audio; il test a 92 segmenti verifica l'assenza di accumulo oltre 1 frame. (`final_job_compiled_plan.go`, `final_job_frame_coverage_diagnostics_test.go`)
- [x] Il padding AAC (40–65ms) non aumenta artificialmente `neededFrames` oltre la durata certificata della timeline PCM/video. (`finalJobAudioContainerPaddingToleranceUS = 65_000`; `FinalAudio.DurationUS` conserva la durata container ma piano e copertura restano canonici)
- [x] Test di regressione a 92 segmenti + padding AAC passa con scarto ∈ {0, 1} frame; un buco reale (≥2 frame di contenuto mancante) continua a fallire fail-closed. (`TestFinalJobCompiledPlanIgnoresAACPaddingForVideoCoverage92Segments`, `TestFinalJobValidateVideoCoverageRejectsRealTwelveFrameGap`; `go test ./internal/capabilities/scripts/finaljob -count=1` verde)
- [ ] Verifica live su longform da 35–45 minuti (Ep.01 canarino + rerun equivalente a `impronta-33`): `PUBLISHING_DOCUMENTS` supera l'85% e consegna l'MP4 con `abs(audio_duration - video_duration) <= 1 frame` misurato da `ffprobe`. (bloccata: richiede deploy e render reale)
