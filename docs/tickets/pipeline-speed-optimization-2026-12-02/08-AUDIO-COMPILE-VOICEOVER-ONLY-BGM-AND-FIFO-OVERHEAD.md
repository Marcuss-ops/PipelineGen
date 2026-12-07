# Ticket 08 — `audio_compile` impiega 52.5s per `voiceover_only` (inietta BGM+ducking e usa multi-FIFO FFmpeg raw PCM)

**Data:** 2026-12-02  
**Priorità:** P1 — oggi nascosto da `overlay_render`, ma diventa il **nuovo collo di bottiglia** appena i Ticket 01/06/07 portano `overlay_render` sotto i 50s  
**Stato:** COMMITTATO E DISTRIBUITO SUL PRODUCER (2026-12-07 11:35 UTC) — round trip FIFO e BGM fantasma eliminati (`mix_ms = 0`) **e encode parallelo a segmenti implementato**: 19m10s in **6,9 s** (era 39,1 s con una passata, 52,5 s all'apertura del ticket). Go in `refactored/` con `22ee66ac2` (`kernel/audio/render_contract.go`, `platform/media/rustexec/protocol.go`), corsia Rust in `BrainRust/` con `1a590d9` (incluso `render_audio_execution/segmented.rs`). Il Producer è ricostruito da `7bcf421c7` e `bin/pipelinegen-muscles` da BrainRust `9177f42` (`worktree_dirty=false`). Resta la verifica live su un job Totti.
**Impatto reale:** **da 52,5 s a 6,9 s** sul piano lineare (−45,6 s, 7,6×); il target `≤ 8 s` è raggiunto, il vecchio `≤ 5 s` no (floor dell'encoder).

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

## 4. Misura 2026-12-07

Il codice era già stato chiuso il 2026-12-04 (`d0fe623`
`perf(audio): render linear plans in one ffmpeg pass`), insieme alla
soppressione della BGM implicita (`applyBackgroundMusicSelection` esce su
`MixVoiceoverOnly`, coperto da `builder_bgm_mix_policy_test.go`) e a
`eval=frame` quando la traccia ha automazioni
(`volume_eval_mode`). Mancava la misura end-to-end e la chiusura dei criteri.

Misure su questo host (24 vCPU, FFmpeg 7.0.2 nativo, 2026-12-07):

| Caso | Esito |
|---|---|
| Piano **lineare** 19m10s, `voiceover_only` (5 scene da 230 s) | wall **39,1 s**, `aac_encode_ms` **38,9 s**, `mix_ms` **0**, `prepare_ms` 16 ms, **29,4×** realtime |
| Encode AAC nativo isolato, 60 s di tono | 2,29 s (~26×) |
| Encode AAC nativo isolato, 19m11s di silenzio | 10,4 s (~110×: il silenzio costa meno del parlato) |
| `-aac_coder fast` sullo stesso input | **6,04 s vs 2,29 s**: più lento, non adottato |
| Encode **parallelo a segmenti** (4×300 s in parallelo + concat `-c copy`) | 1200 s in **13,7 s** (~88×), durata 1200,021 s (+21 ms di priming per boundary) |

Conclusioni:

- Il target `≤ 5 s` presupponeva ~250× realtime. L'encoder AAC nativo è
  single-thread e gira a **26–29×** su questo host: 19 minuti di parlato non
  possono scendere sotto **~39 s** con una sola passata. Il criterio è stato
  corretto, non aggirato.
- Lo spreco vero descritto dal ticket è eliminato: niente FIFO, niente
  round-trip PCM, niente traccia BGM su `voiceover_only`, **un solo encode**
  (`audio_encode_passes = 1`).
- L'unica strada per `≤ 8 s` è l'encode a segmenti in parallelo (13,7 s
  misurati a 4 segmenti, ~7 s a 8). Non è stata implementata: introduce
  priming/padding per boundary (i +21 ms misurati) e oggi `audio_compile` è
  ancora coperto da `overlay_render`. Va ripresa quando (e se) il ticket 01/07
  porta `overlay_render` sotto i 40 s.

Test aggiunti in `BrainRust/pipelinegen-muscles/tests/render_audio_plan.rs`:

- `render_audio_plan_linear_plan_skips_the_stem_fanout` — guardia
  anti-regressione: un piano lineare non deve tornare sul fan-out a stem
  (`audio_encode_passes == 1`, `mix_ms == 0`, durata pinnata).
- `render_audio_plan_longform_linear_benchmark` — benchmark 19m10s eseguibile
  con `--ignored --nocapture`, stampa le fasi misurate senza far fallire la CI
  su un host carico.

Verifica eseguita: `cargo test -p pipelinegen-muscles --test render_audio_plan`
→ 6 PASS + 1 ignored; benchmark eseguito a mano con l'output sopra.

## 5. Encode parallelo a segmenti (2026-12-07)

Il single-pass lasciava 39 s di encoder seriale. La nuova corsia in
`pipelinegen-muscles/src/render_audio_execution/segmented.rs` divide lo
**stesso** master in finestre uguali, le codifica ognuna in un processo ffmpeg
proprio e unisce i pacchetti AAC con uno stream copy.

Quando si attiva:

- solo piani **lineari** (nessun evento sovrapposto) e con guadagni
  **statici**: un'automazione è valutata sul clock della finestra, quindi
  spezzarla sposterebbe il fade;
- master ≥ **180 s** (sotto, il costo di avvio e join supera il guadagno);
- fino a **16 finestre** da ~72 s; le finestre dipendono solo dalla durata del
  master, quindi due render identici producono lo stesso SHA-256.

Correttezza:

- **seek per input** (`-ss` prima di `-i`): una finestra tardiva non decodifica
  i minuti che scarta. Senza, la sedicesima finestra di una timeline da 17
  minuti decodificherebbe 16 minuti a vuoto e il guadagno svanirebbe;
- ogni catena è ritagliata sulla finestra con offset di sorgente e delay
  relativi, stessa aritmetica in ms del grafo esistente;
- il join usa `-t <master>` per buttare il priming accumulato: 16 finestre
  misurano **+18 ms** sul contratto, dentro la tolleranza di ±40 ms del probe;
- `audio_encode_passes` resta **1**: ogni campione è codificato esattamente una
  volta e il join è una copia di pacchetti. Il nuovo campo
  `audio_encode_segments` riporta la finestra (16), attraversa
  `rustexec` e arriva a `audio_metrics` come `audio_encode_segments`;
- un fallimento è tutto-o-niente: le altre finestre vengono uccise e reaped,
  ogni temporaneo è tracciato e rimosso, nessun master parziale è pubblicato.

Misure (host 24 vCPU, FFmpeg 7.0.2):

| Caso | Prima | Dopo |
|---|---|---|
| Master lineare 19m10s | 39,1 s (single-pass) | **6,87 s**, 16 finestre, 167,5× |
| Master lineare 4 min | — | 4 finestre (test) |
| Durata pubblicata 19m10s | 1150,000 s | 1150,018 s (+18 ms) |
| Determinismo | — | due render → SHA-256 identico (test) |
| Binario release, protocollo NDJSON (master 4 min) | — | 3,4 s, `audio_encode_segments=4`, `passes=1`, `mix_ms=0`, durata 240,011 s |

Nota sulla misura: l'host durante la sessione ha toccato load average 45 su 24
vCPU (build concorrenti). Lo stesso render da 4 minuti è passato da 8,7 s a
3,4 s senza cambiare codice: il benchmark `--ignored` va eseguito su host
quieto, altrimenti misura la contesa e non la corsia.

Qualità del confine: un test su un tono continuo spezzato in 3 encode
indipendenti e riunito ha mostrato lo stesso salto campione-campione del
single-pass (`0,005`) sui due confini — nessun click introdotto dalla giunzione.

Test aggiunti:

- unit: `plan_segments_splits_a_long_master_into_contiguous_windows`,
  `plan_segments_keeps_short_masters_in_one_encode`,
  `segment_chain_clips_to_the_window_and_seeks_into_the_source` (quest'ultimo
  ha trovato un bug reale: confrontavo tempo-sorgente e tempo-timeline);
- integrazione: `render_audio_plan_longform_linear_plan_encodes_in_parallel_segments`
  (4 finestre, SHA-256 stabile su due render),
  `render_audio_plan_short_linear_plan_stays_single_pass`,
  benchmark `render_audio_plan_longform_linear_benchmark` che ora asserisce
  `audio_encode_segments == 16` e **wall < 8 s**.

Limiti dichiarati:

- i piani con BGM sovrapposta (r17b, 012a213c) restano sul fan-out a stem: la
  corsia parallela vale per la forma `voiceover_only` senza sovrapposizioni,
  che è quella prodotta dopo il fix della BGM implicita;
- i confini possono cadere dentro una frase; la misura non mostra click, ma il
  master non è bit-identico a un single-pass (decisioni dell'encoder
  indipendenti per finestra). È deterministico tra render;
- serve distribuire il nuovo `bin/pipelinegen-muscles` (build release
  verificata) perché la produzione usi la corsia.

## 6. Test e Criteri di Accettazione

1. **Benchmark in `BrainRust/pipelinegen-muscles/tests/render_audio_plan.rs`:**
   - [x] Test con audio sintetico da 19 minuti: nessuna BGM, piano lineare,
     **un solo encode** e `mix_ms = 0`; la misura (39,1 s, 29,4×) è registrata
     sopra e il test eseguibile è `render_audio_plan_longform_linear_benchmark`.
   - [x] `total_ms <= 8.000 ms` senza BGM: **6.865 ms** misurati con 16
     finestre parallele (il vecchio `≤ 5.000 ms` resta irraggiungibile: floor
     dell'encoder, non del mix).
   - [x] Determinismo: due render dello stesso piano → SHA-256 identico.
   - [ ] Path BGM + ducking `<= 8.000 ms`: non coperto da questa corsia (il
     piano con BGM resta sul fan-out a stem); richiede lo stesso split sul
     ramo con automazioni, da fare quando `overlay_render` scende sotto i 40 s.
2. **Unit test Go (`builder_test.go`):**
   - [x] Un payload `voiceover_only` non riceve `bgm3` da
     `ApplyEditingAssetPolicy` (`builder_bgm_mix_policy_test.go`). Un
     `background_music[]` esplicito resta onorato.
3. **Verifica live su job Totti da ~19 minuti:**
   - [ ] `audio_compile / rust / audio_render` ≤ 45 s (da 52,5 s) e nessuna
     traccia BGM nel piano: richiede un job di produzione, non eseguibile in
     questa sessione.
