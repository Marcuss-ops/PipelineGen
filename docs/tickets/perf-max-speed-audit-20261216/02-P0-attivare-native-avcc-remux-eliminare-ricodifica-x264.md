# 02 — [P0] Attivare `pipeline.native_avcc_sha256` (`remuxCanonicalV3`) ed eliminare 1,81 ore/giorno di ricodifica x264 dopo NVENC

**Data:** 2026-12-16
**Aggiornamento 17/12, 11:21 UTC:** l'allowlist live è tornata vuota
per allineare gli overlay allo stock x264. Misure e procedure aggiornate
nei [ticket 16–20](../risoluzione-20261216/00-INDEX.md#ticket-sul-profilo-video-aggiunti-il-1712).
La procedura storica di attivazione sotto si applica quando l'intero
episodio è stato certificato per la stessa identità NVENC.

**Stato:** DEPLOYATO E ATTIVO (2026-12-16): `pipeline.native_avcc_sha256` contiene l'hash NVENC certificato `fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d`; log startup `renderinggen-worker` conferma `NVENC avcC recertification: 1 allowlisted canonical parameter-set hash(es)`. Fix pix_fmt in `packet_assembler_session.cpp` incluso nel binario Release installato. Fallback x264 mantenuto se l'avcC non matcha. Non eseguito A/B PSNR su plan.json reale. **Aggiornamento 19:20Z:** worker 18:46:41Z con `NVENC avcC recertification: 1` e `chronon report telemetry: false`; nessun render dopo il deploy, quindi il risparmio (5,5–6,6 s/clip pre-deploy, 552 s su 83 clip di malanga 05) va misurato sul primo canary.
**Priorità:** P0 — 1,81 ore CPU sprecate oggi su codice fast-path **GIÀ SCRITTO E TESTATO**
**Area:** `/etc/renderinggen/renderinggen.yaml`, `RenderingGen/renderinggen/config.yaml`, `RenderingGen/renderinggen/internal/processor/canonical_encode.go`, `refactored/internal/kernel/media/certified_video_identity.go`, `Chronon3d` (warning `pix_fmt=cuda`)
**Verdetto rispetto a `perf-waste-20261216/04`:** Il ticket 04 **ha sottostimato questo spreco di 2,1×** (`~3.050 ms/clip` dichiarati vs **`6.445 ms` medi reali**, `p90=10.392 ms`, `max=25.049 ms`) e **non ha segnalato** che il fast-path `-c copy` (`remuxCanonicalV3`) esiste già dal 2026-12-09 ed è semplicemente spento perché `pipeline.native_avcc_sha256: []` è vuoto!

---

## 1. Evidenza forense verificata (2026-12-16)

1. Configurazione live `/etc/renderinggen/renderinggen.yaml:68-69`:
   ```yaml
   pipeline:
     receipt_verify: sample
     native_avcc_sha256: []
   ```
2. Log live `journalctl -u renderinggen-worker --since '2026-12-16 00:00'` (tutti i **1.013** render):
   - `canonical output emitted`: **1.013 su 1.013** (100% ricodificati con `libx264` su CPU!).
   - Fast-path `native_avcc` usato: **0 su 1.013**.
   - Tempi reali misurati oggi su tutti i 1.013 render:
     - `avg = 6.445 ms` (`p50 = 5.264 ms`, `p90 = 10.392 ms`, `max = 25.049 ms`)
     - **Totale oggi = `6.528,4 secondi` = `1,81 ORE` di encode x264 completamente evitabili!**
     - Per un singolo episodio Malanga (83 clip): **`83 × 6,445 s ≈ 535 secondi` (~9 minuti di CPU per episodio**, non 254 s!).
3. Codice già presente in `RenderingGen`:
   - `RenderingGen/renderinggen/cmd/renderinggen/bootstrap.go:311,335-336`: carica `cfg.Pipeline.NativeAVCCSHA256` e logga *"matching artifacts skip the x264 re-encode"*.
   - `RenderingGen/renderinggen/internal/processor/canonical_encode.go:125-192`: se `profile.AcceptsCodecConfig(existing.CodecConfigSHA256)` è vero, esegue `remuxCanonicalV3` (`ffmpeg -c copy -video_track_timescale 90000`, costo **50–150 ms** invece di **6.445 ms**!).
   - Pacchetto di ricertificazione già preparato: [`../perf-garlasco-longform-20261209/02-canonical-x264-dopo-nvenc.md`](../perf-garlasco-longform-20261209/02-canonical-x264-dopo-nvenc.md) e [`../perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md`](../perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md).
4. Warning correlato nei log live di `chronon3d-b` (16:47:34):
   ```text
   [warning] [video] artifact decodable but not copy-eligible — pixel format mismatch: got cuda, expected yuv420p
   ```
   Il fast-check di Chronon legge il formato del decoder HW (`cuda`) invece del formato bitstream (`yuv420p`) sul file appena muxato, generando un falso warning ad ogni clip.

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Passo 0 — Estrarre l'hash `avcC` esatto prodotto dal binario `Release` di Chronon (dopo Ticket 01)
**Importante:** eseguire questo passo **dopo** aver installato il binario `linux-video-release` (Ticket 01) per certificare esattamente l'`avcC` prodotto dal binario di produzione definitivo.
1. Eseguire un render NVENC reale via `chronon3d_cli` (senza canonicalizzazione x264) su una clip Malanga 1920×1080@24fps:
   ```bash
   /usr/local/bin/chronon3d_cli render /tmp/bench-plan.json -o /tmp/nvenc-raw.mp4
   ```
2. Estrarre l'`avcC` (extradata H.264) e il suo SHA-256 usando lo stesso estrattore usato da `RenderingGen` / `refactored/internal/kernel/media/`:
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
   go run ./cmd/media-inspect /tmp/nvenc-raw.mp4   # oppure ffprobe -show_streams -show_data
   ```
   Annotare esattamente:
   - `codec_config_sha256` (64 hex lowercase)
   - `profile` (High / Main), `level`, `pix_fmt` (`yuv420p`), `r_frame_rate` (`24/1`), `closed_gop`, `keyframe_interval` (48).

### Passo 1 — Verificare che la seconda identità NVENC sia nel registro chiuso di `refactored`
1. Aprire `refactored/internal/kernel/media/certified_video_identity.go` e verificare:
   - che il `codec_config_sha256` estratto al Passo 0 sia già presente nella lista certificata (se differisce per versione driver/SDK NVENC, aggiornarlo con il test unitario corrispondente in `internal/platform/media/assemblyready/facts_test.go::TestCertifiedNVENCFactsAreAssemblyReady`);
   - che il contratto di assemblaggio `video.assemble.copy.v1` (`internal/kernel/media/assembly_contract.go`) **non mischi mai** segmenti x264 e segmenti NVENC nello stesso `concat -c copy`:
     - **Regola di ferro (un solo `avcC` per assemblaggio):** tutte le sorgenti video in un `final_job` devono avere lo stesso `codec_config_sha256`.
     - Verificare per i longform Malanga/Garlasco: **tutte** le 83 clip passano dal render localizzato Chronon (quindi 100% NVENC!) oppure ci sono clip stock/intro non renderizzate da Chronon (x264)?
     - **Se esistono segmenti misti** (es. stock x264 + clip localizzate NVENC nello stesso assemblaggio):
       - Opzione A (consigliata): per i segmenti che vanno in assemblaggio con clip NVENC, certificare/normalizzare anche gli stock/intro nello stesso profilo NVENC (oppure farli passare dal remux/render omogeneo).
       - Opzione B: passare un flag per job (`require_x264_canonical: true`) solo quando il piano `final_job` contiene segmenti x264 non-Chronon, mantenendo il remux NVENC a 100 ms su tutti gli episodi omogenei (es. Malanga dove tutti gli 83 segmenti sono renderizzati da Chronon!).

### Passo 2 — Prova E2E `concat -c copy` + verifica player/bitstream (chiusura del pacchetto 2026-12-09)
1. Rendere 3 clip reali consecutive con `chronon3d_cli` (NVENC) e remuxarle con la ricetta `remuxCanonicalV3` (`-c copy -video_track_timescale 90000 -movflags +faststart`).
2. Concatenarle con `ffmpeg -f concat -safe 0 -i list.txt -c copy /tmp/nvenc-concat.mp4`.
3. Verificare fail-closed:
   - `ffprobe`: nessun errore di decode, `pts` monotoni senza salti ai seam, `time_base=1/90000`, `nb_frames` esatto = somma dei 3 segmenti, zero pacchetti corrotti con `ffmpeg -v error -i /tmp/nvenc-concat.mp4 -f null -`.
   - Verifica visiva sui 5 frame attorno a ciascun seam (nessun macroblocking o freeze).
4. Archiviare la prova JSON/log nel pacchetto di ricertificazione.

### Passo 3 — Attivare `pipeline.native_avcc_sha256` su `RenderingGen`
1. In `/etc/renderinggen/renderinggen.yaml` (e nella copia versionata `RenderingGen/renderinggen/config.yaml`):
   ```yaml
   pipeline:
     receipt_verify: sample
     native_avcc_sha256:
       - "<64-hex-sha256-certificato-al-passo-0>"
   ```
2. Riavviare `renderinggen-worker` e verificare nel log di startup:
   ```bash
   sudo systemctl restart renderinggen-worker
   journalctl -u renderinggen-worker -n 60 --no-pager -o cat | grep 'NVENC avcC recertification'
   ```
   Atteso: `NVENC avcC recertification: 1 allowlisted canonical parameter-set hash(es); matching artifacts skip the x264 re-encode`.
3. Verificare nei log di un render reale che `canonical output emitted` sparisca (o scenda a `<150 ms` di solo remux `-c copy`).

### Passo 4 — Eliminare il falso warning `pixel format mismatch: got cuda, expected yuv420p` in Chronon
1. Cercare in `Chronon3d/` la stringa `"pixel format mismatch: got"` (`receipt` / `copy_eligible` check post-encode).
2. Quando il file viene ispezionato dopo la chiusura del muxer, forzare l'ispezione software dei metadati stream (`codecpar->format`, che è `AV_PIX_FMT_YUV420P`) invece di leggere `frame->format` dal decoder NVDEC (`AV_PIX_FMT_CUDA`).
3. Aggiungere test unitario che conferma `copy_eligible=true` senza warning su un MP4 prodotto da `h264_nvenc`.

---

## 3. Criteri di accettazione

- [ ] Hash `avcC` del binario `Release` estratto, certificato e verificato con `concat -c copy` + decode completo senza errori.
- [ ] Regola "un solo `avcC` per assemblaggio" verificata con test su piano omogeneo (100% NVENC) e piano misto (fail-closed o fallback controllato).
- [ ] `pipeline.native_avcc_sha256` popolato in `/etc/renderinggen/renderinggen.yaml` e in `RenderingGen/renderinggen/config.yaml`.
- [ ] Sui render reali: tempo post-render canonicalizzazione scende da **6.445 ms** a **<200 ms** (–95%+, ~1,75 h CPU risparmiate/giorno).
- [ ] Warning `pixel format mismatch: got cuda, expected yuv420p` azzerato.

---

## 4. Rischi e rollback

- **Assemblaggio misto NVENC + x264:** se un episodio mescola clip NVENC e stock x264 nello stesso `concat -c copy`, il gate fail-closed in `finaljob` rifiuterà l'assemblaggio (NON corromperà il video). Gestire prima il caso misto (Passo 1).
- **Cambio driver NVIDIA / FFmpeg:** può cambiare l'`avcC` NVENC; in tal caso `AcceptsCodecConfig` non matcha e ricade in sicurezza sull'encode x264 con log esplicito (nessun fallimento silenzioso).
- **Rollback immediato (< 10 secondi):** rimettere `native_avcc_sha256: []` in `/etc/renderinggen/renderinggen.yaml` e riavviare `renderinggen-worker`.
