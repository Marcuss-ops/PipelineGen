# 06 — Un solo profilo video canonico ed extradata (`avcC`) cross-repo (5 componenti + mappe)

**Data:** 2026-12-11  
**Priorità:** **P0** (causa principale della doppia codifica Chronon → RenderingGen x264 e dei rifiuti tardivi di packet copy)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #10)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `027a1a03bb` (`internal/kernel/media/canonical_video.go`)
- `BrainRust`: `07caec130d` (`pipelinegen-muscles/src/encoder.rs`, `probe.rs`, `protocol/certification.rs`, `render_stock_canonical_executor.rs`, `transform_assemble.rs`)
- `Chronon3d`: `41b605b007` (`include/chronon3d/media/video/canonical_x264.hpp`, `apps/chronon3d_cli/utils/video/native_av_encoder_*.cpp`, `src/media/video/encode/native_av_sink.cpp`)
- `RenderingGen`: `a0c414ed85` (`renderinggen/internal/processor/canonical_encode.go`, `canonical_profile.go`, `canonical_receipt.go`, `media/profile.go`, `config.yaml`)
- `VeloxEditiingg`: `0f9c77c9c1` (`shared/contract/canonical_video_stream_signature.go`, `video_assemble_copy.go`, `media_packet_muxer.cpp`)
- `ChrononPlugin`: `6d9c98ecc3` (`plugins/maps/src/map_plate_render_encoder.cpp`)  
**Stato:** `APERTO`

---

## 1. Sintomo & spreco misurato

Tutti i componenti convergono nominalmente su `velox-avc1-high40-ref1-bt709-v1` (`CanonicalVideoExtradataSHA256 = 7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`), ma **oggi quasi ogni overlay V3 e clip V1 continua a pagare una doppia codifica** (Chronon encode → verifica → secondo encode CPU `libx264` in `RenderingGen`), e esistono **drift reali** tra i 6 componenti che impediscono il fast-path `Encode canonico → Receipt → Packet copy`:

1. In `RenderingGen`, `canonicalSingleSessionEnabled = false` (`canonical_profile.go:44`) e `native_avcc_sha256: []` (`config.yaml:141`), quindi ogni output Chronon paga la ricodifica x264 post-render.
2. In `Chronon3d`, `NativeAvEncoder::output_media_facts()` (`native_av_encoder_lifecycle.cpp:419-423`) **azzera `stream.codec_config_sha256`** sul fast path in-process, impedendo a `RenderingGen` di usare il receipt per saltare ffprobe/re-encode anche quando l'encode era già canonico!
3. In `Chronon3d`, `NativeAvEncoder` (CLI/daemon) e `NativeAvSink` (libreria) **divergono** sui parametri H.264 non canonici (`refs=1`, `level=40`, `SAR=1:1`, `CLOSED_GOP`, `video_time_base=1/90000`).
4. In `BrainRust`, `VELOX_ASSEMBLY_READY_V2` (`protocol/certification.rs:162-211`) ha 4 bug concreti di certificazione e `render_stock_canonical_executor.rs` salta le verifiche bitstream/avcC di `probe::validate_output` + duplica `-video_track_timescale 90000`.
5. In `ChrononPlugin`, `map_plate_render_encoder.cpp:35-91` omette `-video_track_timescale 90000` e non verifica `kCanonicalAvcCSHA256`.

---

## 2. Evidenza verificata nel codice

| Componente | File & righe esatte | Stato verificato |
|---|---|---|
| **SSOT hash canonico** | `VeloxEditiingg/shared/contract/canonical_video_stream_signature.go:16,21`<br>`RenderingGen/renderinggen/internal/media/profile.go:154`<br>`Chronon3d/include/chronon3d/media/video/canonical_x264.hpp:29-45`<br>`refactored/internal/kernel/media/canonical_video.go:20-73` | Tutti fissano `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a` (`libx264 veryfast crf=23 refs=1 high 4.0 yuv420p g=48 bf=0 +cgop scenecut=0:open-gop=0:keyint=48:min-keyint=48 bt709/tv 1/90000`). |
| **Chronon3d receipt fast-path vuoto** | `Chronon3d/apps/chronon3d_cli/utils/video/native_av_encoder_lifecycle.cpp:419-423` + `src/media/video/output_contract.cpp:377-381` | `stream.codec_config_sha256.clear()` cancella l'hash `avcC` sul fast path anche se `canonical_x264_avcc_bytes()` lo calcola già in-process! |
| **Chronon3d divergenza Encoder vs Sink** | `native_av_encoder_open_negotiate.cpp:186-199`, `open_start.cpp:109-111` vs `src/media/video/encode/native_av_sink.cpp:343-365, 406-411` | `NativeAvEncoder` non-canonical (incluso `h264_nvenc`) omette `refs=1`, `level=40`, `SAR=1:1`, `CLOSED_GOP`, `weighted_pred=1`, `video_time_base={1,90000}`. |
| **RenderingGen ricodifica sempre** | `canonical_profile.go:44`, `config.yaml:141`, `canonical_encode.go:91-156`, `canonical_receipt.go:45-93` | Il fast path receipt (`receiptCertifiesCanonicalIdentity`) esiste già, ma `canonicalSingleSessionEnabled=false` e `native_avcc_sha256: []` forzano x264 post-render. |
| **BrainRust drift V2 + stock executor** | `BrainRust/pipelinegen-muscles/src/protocol/certification.rs:162-211`<br>`probe.rs:468, 498-500`<br>`transform_assemble.rs:236`<br>`render_stock_canonical_executor.rs:214, 282-283, 361-418` | `certification.rs` richiede `video_level == "4.1"` (vs `4.0`), lowercase `"high"` (vs ffprobe `"High"`), `closed_gop == true` mentre `probe.rs:468` legge `stream.closed_captions` (!); `probe.rs:498-500` hasha il testo ASCII `audio_extradata` invece dei byte hex decodificati; `render_stock_canonical_executor` salta i check bitstream di `probe::validate_output` e passa `-video_track_timescale 90000` due volte. |
| **ChrononPlugin map encoder** | `ChrononPlugin/plugins/maps/src/map_plate_render_encoder.cpp:35-91` | Manca `-video_track_timescale 90000` e manca verifica `kCanonicalAvcCSHA256`; il ramo NVENC omette `setsar=1` e `weighted_pred`. |
| **Worker 57 packet copy** | `VeloxEditiingg/RemoteCodex/native/video-engine-cpp/src/services/media_packet_muxer.cpp:250-266` + `video_assemble_copy.go:471` | Confronto byte-per-byte `source.extradata == target.extradata` + `CanonicalVideoExtradataSHA256` singolo letterale. |

---

## 3. Causa radice

1. Esiste un hash condiviso (`7201ce80…`), ma manca una **definizione versionata unica esportata come fixture/contratto** con test automatici di parità su tutti e 6 i repository (inclusi `BrainRust` e `ChrononPlugin`).
2. `Chronon3d` non popola `codec_config_sha256` nel receipt in-process, spezzando il ponte `Chronon3d → RenderingGen` (`receiptCertifiesCanonicalIdentity`).
3. `canonicalSingleSessionEnabled` è stato spento per una regressione di wall-time 6,9× in `libx264` single-session (CPU thread contention / pipeline stall sul daemon Chronon3d), lasciando attiva la doppia codifica.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Consolidare la specifica versionata e le fixture comuni (`velox-avc1-high40-ref1-bt709-v1`)

Definire un unico file manifesto JSON di riferimento (versionato in `VeloxEditing/contracts/video-profile-v1.json` e testato dai test cross-repo esistenti di `VeloxEditiingg/shared/contract/canonical_video_stream_signature_crossrepo_test.go`, `PipelineGen`, `RenderingGen`, `Chronon3d`, `BrainRust`, `ChrononPlugin`) contenente:
- `profile_revision`: `"velox-avc1-high40-ref1-bt709-v1"`
- `codec`: `"h264"`, `encoder`: `"libx264"`, `preset`: `"veryfast"`, `crf`: `23`, `refs`: `1`, `profile`: `"high"`, `level`: `"4.0"`, `b_frames`: `0`, `gop`: `48`, `closed_gop`: `true`, `fps`: `"24/1"`, `timebase`: `"1/90000"`, `sar`: `"1:1"`, `pix_fmt`: `"yuv420p"`, `color`: `tv/bt709/bt709/bt709`, `avcc_sha256`: `"7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a"`, `audio`: `aac-lc 48000 Hz stereo` (o video-only per V3).

### Passo 2 — Popolare `codec_config_sha256` nel receipt fast-path di `Chronon3d` e allineare `NativeAvEncoder`

1. **`Chronon3d/apps/chronon3d_cli/utils/video/native_av_encoder_lifecycle.cpp:419-423`**:
   - Invece di `stream.codec_config_sha256.clear()`, calcolare in-process `canonical_x264_avcc_bytes(codec_->extradata, codec_->extradata_size)` (o raw `avcC` se già MP4-framed) → SHA-256 hex lowercase e scriverlo in `stream.codec_config_sha256`.
   - Rimuovere l'esenzione in `src/media/video/output_contract.cpp:377-381` così `receipt.media.codec_config_sha256` è **sempre** presente e verificabile da `RenderingGen/canonical_receipt.go:45-64` senza lanciare `ffprobe`.
2. **`Chronon3d/apps/chronon3d_cli/utils/video/native_av_encoder_open_negotiate.cpp:186-199` & `open_start.cpp:109-111`**:
   - Allineare i parametri bitstream di `NativeAvEncoder` a quelli di `NativeAvSink` (`level=40`, `refs=1`, `SAR=1:1`, `AV_CODEC_FLAG_CLOSED_GOP`, `video_time_base={1,90000}`) quando si produce un deliverable assembly, evitando che le due implementazioni emettano `avcC` diversi.
3. **Analisi e risoluzione della regressione 6,9× di `canonical_x264` single-session** (prerequisito per riaccendere `canonicalSingleSessionEnabled` in `RenderingGen/canonical_profile.go:44`):
   - Profilare `NativeAvEncoder` con `--encoder-profile canonical_x264` verificando se il rallentamento 6,9× derivi da: (a) lettura sincrona GPU→CPU `RGBA32F → YUV420P` sul thread principale del render invece che su ring asincrono di download + `libx264` con thread pool dedicato (`threads` attualmente default, `open_negotiate.cpp:386-399`, che può oversubscribere 24 core tra più worker); (b) blocco della sessione calda NVENC.
   - Riattivare `canonicalSingleSessionEnabled = true` in `RenderingGen` **solo** dopo benchmark live che provi `single-session wall <= (NVENC render + post x264 re-encode wall)` con `avcC == 7201ce80…` certificato nel receipt.

### Passo 3 — Correggere i 4 bug di certificazione in `BrainRust` (`pipelinegen-muscles`)

1. **`BrainRust/pipelinegen-muscles/src/probe.rs`**:
   - Riga 468: **NON** mappare `stream.closed_captions` in `MediaMetadata.closed_gop`! Rimuovere quel mapping errato e derivare `closed_gop` dalla vera verifica GOP chiuso (zero B-frame + keyframe IDR su griglia `0, 48, 96…`, coerente con `validate_output`).
   - Righe 498–500: calcolare `audio_extradata_sha256` tramite `hash_ffprobe_extradata(value)` (decodificando l'hex dump di ffprobe nei byte reali `AudioSpecificConfig`) esattamente come `video_extradata_sha256`, non su `value.as_bytes()`.
2. **`BrainRust/pipelinegen-muscles/src/protocol/certification.rs:162-211`**:
   - Riallineare `VELOX_ASSEMBLY_READY_V2` al contratto reale (`video_level == "4.0"`, confronto case-insensitive `eq_ignore_ascii_case("high")` per `video_profile`, oppure ritirare V2 se privo di consumatori — verificare con `git grep VELOX_ASSEMBLY_READY_V2` cross-repo).
3. **`BrainRust/pipelinegen-muscles/src/render_stock_canonical_executor.rs`**:
   - Righe 214, 282–283: rimuovere il flag `-video_track_timescale 90000` duplicato (già emesso da `encoder.rs:117-118`).
   - Righe 361–418 (`validate_final_output`): delegare le verifiche bitstream/profile/level/refs/b_frames/time_base/SAR/color/avcC direttamente a `probe::validate_output()` così lo stock cutter applica **esattamente** lo stesso cancello dell'assembler.

### Passo 4 — Allineare `ChrononPlugin` map encoder

In `ChrononPlugin/plugins/maps/src/map_plate_render_encoder.cpp:35-91`:
- Aggiungere `-video_track_timescale 90000` al ramo canonico `libx264` (coerente con `canonical_video.go:71` e `encoder.rs:117`).
- Esporre opzionalmente un test di parità che codifica una mini-mappa 48 frame e verifica `extradata_sha256 == 7201ce80…` via `ffprobe -show_data_hash sha256`.

### Passo 5 — Regola ferrea su NVENC (cosa NON fare)

- **NON attivare `h264_nvenc` in produzione né popolare `native_avcc_sha256` indiscriminatamente.**
- Come confermato da `perf-clips-20261210/06` (`3bfc8edd…`/`02dd5a97…` vs `7201ce80…`), NVENC produce un `avcC` incompatibile con `libx264` e il muxer C++ del Worker 57 (`media_packet_muxer.cpp:250-266`) impone uguaglianza **byte-per-byte** di `extradata` tra tutti i segmenti del piano.
- Una eventuale seconda lane NVENC certificata può esistere **solo** per piani **100% omogenei** (tutti i segmenti — stock, overlay, clip — sulla stessa identità `avcC` misurata sull'hardware target) e **solo** dopo aggiornamento coordinato di `VeloxEditiingg/shared/contract`, Worker 57 `video_assemble_copy.go`, `RenderingGen/media/profile.go` e `PipelineGen/kernel/media`. Finché non è dimostrata la parità end-to-end, un solo encode `libx264` canonico è sempre meglio di NVENC + ricodifica CPU.

---

## 5. Piano di test e comandi di verifica esatti

```bash
# 1. Cross-repo avcC parity test in VeloxEditiingg
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/shared
go test -race -count=1 -v ./contract -run 'CrossRepo|CanonicalVideo'

# 2. BrainRust probe, certification & stock executor tests
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/BrainRust
cargo test -p pipelinegen-muscles --locked

# 3. RenderingGen canonical encode & receipt fast-path tests
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen/renderinggen
RENDERINGGEN_SKIP_GPU_E2E=1 go test -race -count=1 -v ./internal/processor -run 'TestCanonicalize|TestNeedsCanonical'
RENDERINGGEN_SKIP_GPU_E2E=1 go test -race -count=1 ./internal/media

# 4. Chronon3d native encoder & receipt contract tests
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d
ctest --test-dir build/chronon/linux-video-test --output-on-failure -R "canonical_x264|native_av|receipt"

# 5. ChrononPlugin map encoder test
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/ChrononPlugin
ctest --test-dir build-native-maps --output-on-failure -R "maps_map_plate_render_test"
```

---

## 6. Criteri di accettazione

- [ ] `Chronon3d` popola sempre `receipt.media.codec_config_sha256` in-process (non vuoto sul fast path) e `RenderingGen` salta sia `ffprobe` sia il re-encode quando `receipt.media.codec_config_sha256 == 7201ce80…`.
- [ ] `BrainRust` elimina il bug `closed_captions -> closed_gop`, hasha i byte binari `audio_extradata`, riallinea/ritira `VELOX_ASSEMBLY_READY_V2`, elimina il flag timescale duplicato e unifica `validate_final_output` su `probe::validate_output`.
- [ ] `ChrononPlugin` emette `-video_track_timescale 90000` e passa il test di parità `avcC == 7201ce80…`.
- [ ] Un solo encode canonico verificato senza attivazione indiscriminata di NVENC; benchmark A/B documentato prima di qualsiasi riattivazione di `canonicalSingleSessionEnabled`.

---

## 7. Rischi e rollback

- **Rischio:** un cambio ai parametri di `NativeAvEncoder` altera l'`avcC` generato in `Chronon3d` su profili non canonici usati da test di regressione.  
  **Mitigazione:** applicare l'allineamento di `NativeAvEncoder` solo al profilo canonico/assembly-ready e proteggere con test `canonical_x264_verify_extradata()` fail-closed prima dell'apertura del muxer.
- **Rollback:** i fix di `BrainRust`, `ChrononPlugin` e del receipt `Chronon3d` sono isolati per repository e reversibili per singolo commit senza impattare il contratto wire.
