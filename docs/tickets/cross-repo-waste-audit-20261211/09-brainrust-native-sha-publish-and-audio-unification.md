# 09 — BrainRust: pubblicare hashing SHA nativo e unificare i percorsi audio (copy-first & single-pass)

**Data:** 2026-12-11  
**Priorità:** **P1** (push 4 commit locali non pubblicati + rimozione doppie decodifiche, MP3 intermedi e 5 processi FIFO audio)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #12 + audit §10.1)  
**Repo & Revisione verificata:** `BrainRust` `HEAD=07caec130d` (`origin/main=91da1ca2da`, **4 commit locali non pushati** + 2 file dirty in `overlay-compiler`)  
**File esatti:**
- `BrainRust/pipelinegen-muscles/src/hash.rs` (righe 18–65)
- `BrainRust/pipelinegen-muscles/src/audio_copy.rs` (righe 18–44)
- `BrainRust/pipelinegen-muscles/src/transform_mux.rs` (righe 64–79, 122, 154–157)
- `BrainRust/pipelinegen-muscles/src/transform_operations.rs` (righe 150–158, 214–225, 243–250, 287–300, 332–414)
- `BrainRust/pipelinegen-muscles/src/cut.rs` (righe 306–315)
- `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs` (righe 38–53, 138–151, 304–314, 414–521)
- `BrainRust/pipelinegen-muscles/src/render_audio_execution/render_context.rs` (righe 25–159, 397)
- `BrainRust/pipelinegen-muscles/src/render_audio_execution/loudness.rs` & `loudness_cache.rs` (righe 29–54, 78–85, 129–150)  
**Stato:** SHA nativo `CHIUSO-CODICE (UNPUSHED + TEST GAP)`; Audio unificato `APERTO`

---

## 1. Sintomo & spreco misurato

### Parte A — Hashing SHA nativo (`hash.rs`)
Su `origin/main` (`91da1ca2da`), `sha256_file` e `sha256_bytes` continuano a lanciare `Command::new("sha256sum")` (anche per hashare 40 byte di extradata in memoria!). Il fix esiste già in locale nei commit `6aa25b4..07caec1` (`sha2 = "0.10"`, streaming 64 KiB + buffer diretto), ma **non è ancora pushato su `origin/main`** e **non ha test unitari diretti** su `hash.rs`.

### Parte B — Percorsi audio frammentati e ricodifiche ripetute (§10.1)
La verifica riga per riga di `pipelinegen-muscles` ha rivelato **6 sprechi audio concreti ancora aperti**:
1. `audio_copy::is_canonically_compatible()` è chiamato **solo** in `transform_mux.rs:122`: in altri **6 punti** (`normalize`, `cut_and_normalize`, `generate_proxy`, `trim`, `cut_one`, `render_audio_plan` singolo clip 0 dB) un audio già AAC-LC 48 kHz stereo viene comunque decodificato e ricodificato!
2. `configure_remove_silence` (`transform_operations.rs:287-300, 350-414`) decodifica l'intero voiceover **due volte** (`silencedetect` → null + `silenceremove`) ed emette un **MP3 lossy intermedio** (`libmp3lame -q:a 2`), che `render_audio_plan` decodifica una **terza volta** per ricodificarlo in AAC!
3. Su **qualsiasi** piano con sovrapposizione (praticamente tutti i video con BGM o SFX), `linear_plan()` ritorna `false` → vengono creati fino a 4 named pipe `mkfifo` + **4 processi FFmpeg producer** che scrivono raw `pcm_f32le` + **1 quinto processo FFmpeg consumer** con AAC single-threaded (e la codifica AAC parallela a segmenti `segmented.rs` viene disattivata!).
4. Ogni evento in `render_audio_plan` apre un `-i path` separato e riapplica `aresample=48000,aformat=channel_layouts=stereo` (`render_context.rs:91-93`, `render_audio_execution.rs:481-483`, `segmented.rs:198-202`): un SFX ripetuto 15 volte o una BGM in loop viene decodificato e ricampionato 15 volte!
5. `loudness_cache.rs:78-85, 129-150` indicizza la cache `volumedetect` per `(path, size, mtime_ns)` invece che per SHA-256 del contenuto → cache miss ogni volta che la stessa BGM viene stagionata in un altro path/run!
6. `render_context.rs:397` esegue `probe_audio` sul master AAC finito e `transform_mux.rs:64-79` lo riproba una seconda volta.

---

## 2. Evidenza verificata nel codice

- **SHA nativo in `HEAD` (`07caec130d`):** `pipelinegen-muscles/src/hash.rs:41-65` usa `sha2::Sha256`, `BufReader<File>` da 64 KiB, `encode_digest` 64 hex lowercase, 0 chiamate a `Command::new("sha256sum")`. Manca `#[cfg(test)] mod tests` in `hash.rs`.
- **Unconditional AAC re-encode:** `transform_operations.rs:150-158` (`configure_normalize`), `214-225` (`configure_cut_and_normalize`), `243-250` (`configure_generate_proxy`), `332-346` (`configure_trim`), `cut.rs:306-315` (`cut_one`), `render_context.rs:25-33, 76-159`.
- **Remove silence 2-pass + MP3:** `transform_operations.rs:299` (`-c:a libmp3lame -q:a 2 -ar 48000 -ac 2`) + `352-362` (`silencedetect`).
- **FIFO 5-process fan-out:** `render_audio_execution.rs:138-151` (`linear_plan`), `304-314` (`Command::new("mkfifo")`), `414-521` (`EncodeRun::start`, `STEM_FANOUT=4`, `-c:a pcm_f32le -f f32le`).
- **Loudness cache non content-addressed:** `loudness_cache.rs:78-85` usa `(path, size, mtime_ns)`.

---

## 3. Causa radice

1. I 4 commit di performance (`6aa25b4..07caec1`) sono rimasti solo locali su `main` senza push su `origin/main` (e ci sono 2 file dirty estranei in `overlay-compiler/src/editorial_plan_v2/planner/`).
2. Le singole operazioni audio sono cresciute come comandi FFmpeg separati invece di passare da una policy comune `AudioPlanMode::{CopyDirect, SinglePassMix, SegmentedParallelMix}` e da sorgenti deduplicate.

---

## 4. Procedura completa di risoluzione passo per passo

### Fase A — Consolidare e pubblicare SHA nativo (`hash.rs` + push `6aa25b4..07caec1`)

1. Isolare i 2 file dirty in `overlay-compiler` (`editorial.rs`, `tests/core.rs`) in un commit o branch dedicato (non mescolarli con il consolidamento di `pipelinegen-muscles`).
2. In `BrainRust/pipelinegen-muscles/src/hash.rs`:
   - Aggiungere `#[cfg(test)] mod tests` con test diretti per:
     - `sha256_bytes(b"")` == `"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"`;
     - `sha256_file` su file vuoto, file piccolo (< 64 KiB) e file multi-chunk (> 200 KiB, es. 256 KiB + 13 byte) verificando identità con digest noto e 64 hex lowercase;
     - `sha256_file` su path inesistente → errore tipizzato;
     - `is_lower_sha256` su valido, uppercase (false), lunghezza 63/65 (false), caratteri non hex (false).
3. Eseguire i gate CI (`cargo fmt --check`, `cargo clippy`, `cargo test --workspace --locked`, `structural_budget.py`, `dead_code_census.py`), poi pushare `BrainRust` `main` su `origin/main` e aggiornare il manifest binari in `refactored` (`make verify-rust-binary`).

### Fase B — Fast-path `copy` per sorgenti audio già canoniche

1. Estendere `audio_copy.rs` con un helper unico `can_stream_copy_audio(probe: &AudioStreamInfo, filter_needed: bool) -> bool` che restituisce `true` quando `!filter_needed && is_canonically_compatible(probe)` (AAC-LC, 48 kHz, stereo, start PTS compatibile).
2. Applicarlo nei 6 siti oggi bloccati su re-encode:
   - `transform_operations.rs` (`configure_normalize`, `configure_cut_and_normalize`, `configure_trim`) e `cut.rs` (`cut_one`): quando `probe` conferma audio già canonico e non è richiesta alcuna modifica volume/filtro/trim sub-frame, emettere `-c:a copy` invece di `-c:a aac -ar 48000 -ac 2`.
   - `render_audio_execution/render_context.rs:25-33`: aggiungere un fast-path `single_passthrough_copy`: se il piano ha esattamente 1 evento, 0 dB, nessuna automazione, nessun BGM/SFX, `source_in == 0`, durata allineata e sorgente già AAC-LC 48 kHz stereo con PTS 0, copiare/remuxare con `-c:a copy` senza `amix`/`alimiter`/re-encode!

### Fase C — Eliminare il doppio passaggio + MP3 lossy in `remove_silence`

In `transform_operations.rs:287-300, 350-414`:
1. Sostituire l'output intermedio MP3 (`libmp3lame`) con **AAC-LC canonico (`-c:a aac -b:a 192k -ar 48000 -ac 2` in `.m4a`)** oppure PCM/FLAC lossless temporaneo se seguito immediatamente da `render_audio_plan` nello stesso job — evitando doppia compressione lossy (MP3 → AAC) e permettendo il copy-through quando non serve ulteriore mixing.
2. Quando la mappa dei silenzi non è richiesta dal caller (o è derivabile dagli intervalli rimossi), evitare il pass separato `silencedetect` + `ffprobe` o fonderli in un solo passaggio di analisi/taglio.

### Fase D — Compattare il mixing sovrapposto (dedup sorgenti + riduzione processi FIFO + loudness SHA)

1. **Deduplica degli input `-i` per path/SHA** in `render_context.rs`, `render_audio_execution.rs` e `segmented.rs`:
   - Costruire una tabella `input_index_by_path: HashMap<PathBuf, usize>` così ogni file sorgente (es. stesso SFX usato 15 volte o BGM in loop) viene aperto **una sola volta** (`-i file`) e duplicato nel grafo filtri tramite `asplit=N` (dopo un solo `source_normalize`), evitando N decode + N `aresample`.
2. **Rimuovere il fan-out `mkfifo` per piani piccoli/medi e abilitare finestre parallele anche con BGM/SFX**:
   - Quando il numero di stem sovrapposti è modesto (es. `<= 16` input unici), eseguire un **unico processo FFmpeg** con `filter_complex` diretto invece di 4 producer + 4 named pipe + 1 consumer PCM.
   - Per master lunghi (`>= 180 s`) con BGM/SFX sovrapposti, estendere `segmented.rs` per tagliare ogni finestra `W_k` con il sottoinsieme degli eventi che intersecano `W_k` (inclusa la slice BGM con il gain/ducking della finestra), così anche i video longform con BGM beneficiano dell'encode AAC parallelo a segmenti già esistente (`segmented.rs`) senza costruire un nuovo scheduler!
3. **Cache loudness content-addressed (`loudness_cache.rs:78-85`)**:
   - Calcolare chiave usando `sha256_file` (ormai in-process e velocissimo!) oppure `(sha256_if_known | (size, partial_head_tail_hash))` al posto di `(path, size, mtime_ns)`, rendendo la cache immune a spostamenti/staging di BGM identiche.
4. **Eliminare il doppio `ffprobe` tra `render_context.rs:397` e `transform_mux.rs:64-79`**:
   - Propagare lo struct `AudioProbeResult` certificato nel manifest/receipt di `render_audio_plan` così `mux_audio_copy` riusa i fatti già verificati quando SHA e size del file coincidono.

### Passo 5 — Cosa NON fare

- **NON** creare un secondo scheduler audio parallelo: estendere `segmented.rs` già committato (`1a590d9`).
- **NON** bypassare `is_canonically_compatible()` sul percorso `-c:a copy`: un AAC con sample rate != 48000 o mono o ADTS raw deve continuare a essere normalizzato.

---

## 5. Piano di test e comandi di verifica esatti

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/BrainRust
cargo fmt --all -- --check
cargo clippy --workspace --all-targets --locked -- -D warnings
cargo test -p pipelinegen-muscles --locked
cargo test --workspace --locked
python3 tools/structural_budget.py --check
python3 tools/dead_code_census.py --check
```

Test specifici da aggiungere in `pipelinegen-muscles`:
- `hash::tests::{sha256_bytes_empty_and_known, sha256_file_empty_small_and_multichunk, is_lower_sha256_strict}`.
- `audio_copy`: test per `cut_one`/`configure_trim`/`render_audio_plan` passthrough che asserisce `-c:a copy` su sorgente AAC 48k stereo e `-c:a aac` su MP3/mono/44.1k.
- `render_audio_plan`: piano con 10 istanze dello stesso SFX → argomenti FFmpeg contengono **1 sola** occorrenza di `-i <sfx_path>` + `asplit=10`.
- `loudness_cache`: stessa BGM copiata in due path diversi con `mtime` diverso → **cache hit** (0 invocazioni `volumedetect`).
- Benchmark su master 20 minuti con voiceover + BGM + 10 SFX: confrontare wall time, numero processi FFmpeg e byte PCM scritti prima/dopo.

---

## 6. Criteri di accettazione

- [ ] Commit `6aa25b4..07caec1` + unit test `hash.rs` pushati su `BrainRust` `origin/main` e verificati da `make verify-rust-binary` in `refactored`.
- [ ] Zero `Command::new("sha256sum")` su `origin/main`.
- [ ] Audio già canonico usa `-c:a copy` nei 6 siti individuati senza ricodifica inutile.
- [ ] `remove_silence` non produce più MP3 lossy intermedi.
- [ ] Sorgenti ripetute deduplicate per `-i` + `asplit`; `loudness_cache` content-addressed; niente doppio `ffprobe` tra `render_audio_plan` e `transform_mux`.
- [ ] `cargo test --workspace --locked`, `clippy`, `structural_budget` e `dead_code_census` verdi.

---

## 7. Rischi e rollback

- **Rischio:** un taglio `-c:a copy` su un confine non allineato a un frame AAC (1024 sample = 21,33 ms) può introdurre uno scarto di durata > tolleranza `50 ms`.  
  **Mitigazione:** attivare `-c:a copy` solo quando `source_in == 0` e durata intera oppure quando il trim è allineato al frame/entro tolleranza, mantenendo la verifica `probe_audio` sulla durata finale.
- **Rollback:** i passi Fase A (SHA push), Fase B (copy), Fase C (`remove_silence`) e Fase D (dedup/segmented) sono 4 commit indipendenti e reversibili singolarmente.
