# 05 — NVENC nel cutter: terza identità `avcC`, binario dedicato, semaforo sessioni

**Data:** 2026-12-10
**Priorità:** **P1** — 1,65× misurato su 1080p60, fino a ~3× su 24/30 fps
**Area:** `BrainRust/pipelinegen-muscles/src/{cut.rs,encoder.rs,config.rs}`,
`internal/platform/media/rustexec/`,
`internal/kernel/media/certified_video_identity.go`,
`internal/platform/config/video.go`, `config.yaml`
**Stato:** APERTO — **la premessa "stessa identità di Chronon3d" è stata
smentita dalla misura** (vedi §3).

---

## 1. Stato attuale

- Il cutter usa `/usr/local/bin/ffmpeg` **7.0.2**, che non ha NVENC né CUDA
  (verificato: `ffmpeg -encoders | grep nvenc` → vuoto).
- `bin/ffmpeg-nvenc/ffmpeg` **8.1.4** ha `h264_nvenc`, `hevc_nvenc`, `av1_nvenc`.
- Il ticket stock 05 ha già stabilito che **8.1.4 non produce l'`avcC`
  canonico libx264** (`7201ce80…`): il cutter certificato resta 7.0.2. Non si
  può quindi sostituire `FFMPEG_PATH` globalmente.
- Il registro `internal/kernel/media/certified_video_identity.go:30-41`
  accetta due identità: `7201ce80…` (libx264) e `fee62853…` (NVENC fixed-GOP
  di Chronon3d/RenderingGen).
- Il benchmark dell'analisi riporta `35a3a19f…` per `ffmpeg-nvenc` con i flag
  del cutter, ma **non** con gli argomenti di produzione completi.

## 2. Evidenza: cosa produce davvero il binario 8.1.4

Misura eseguita il 2026-12-10 su `testsrc2=1920x1080@60`, 2 s, con gli
argomenti completi del cutter (`-preset p1`, High 4.0, `-bf 0`, GOP 48 chiuso,
`-refs 1`, bt709/tv, `-video_track_timescale 90000`), hash dell'`avcC`
(payload, non del file):

| Variante | `avcC` SHA-256 | SHA-256 file (3 run) |
|---|---|---|
| libx264 canonico (7.0.2) | `7201ce80a2b2b32a0c1a89501851099f…` | stabile |
| NVENC `-rc vbr -cq 23` (flag di produzione attuali) | **`d188d02a7cd9dbd5a4c41085871d6b54a8cee1e8856373281f844e5f59fa6d8a`** | `5ae7b34d9da876c6…` stabile su 3/3 |
| NVENC `-rc constqp -qp 23 -async_depth 4 -surfaces 8` (tuning Chronon3d dai log) | `7e303f2172d63f34e158ac52…` | stabile |
| NVENC benchmark dell'analisi | `35a3a19f…` | non riprodotto con i flag completi |
| Chronon3d / RenderingGen fixed-GOP | `fee62853c6f6e500c24bf2b83b4c0f7b…` | non riprodotto |

**Conclusione:** con `ffmpeg` 8.1.4 su questo host/driver non si ottiene né
l'identità di Chronon3d né quella del benchmark manuale. Il `35a3a19f…`
probabilmente veniva da un comando senza `-profile/-level/-bf/-g/colore`.
L'ideale "stessa identità fra clip, stock e overlay" **non è raggiungibile**
con due encoder diversi; la strada realistica è certificare la lane ffmpeg
come **terza identità**.

## 3. Le due strade, in ordine

### Strada A (da tentare prima, costo basso): far coincidere i flag con Chronon3d

1. Estrarre dal binario/log di RenderingGen i parametri esatti:
   `rc=constqp preset=p1 async_depth=4 nvenc_surfaces=8 qp=23` (già noti dai
   log).
2. In `encoder.rs`, ramo NVENC, provare quei parametri **mantenendo** High 4.0,
   GOP 48, `bf=0`, `refs=1`, bt709/tv, timescale 90000. Misurare l'`avcC` su 3
   clip reali da 60 s, 3 run ciascuna.
3. Se l'hash diventa `fee62853…`, la lane è già nel registro e servono solo:
   routing del binario, gate di output lane-aware, semaforo. Fermarsi qui.
4. Se non coincide (esito atteso dopo la misura §2), passare alla strada B.

### Strada B (realistica): certificare `d188d02a…` come terza identità

1. **Misurare la stabilità** del hash di produzione su 3 sorgenti reali
   (Sauce/OTF) × 3 run, con gli argomenti esatti di `encoder.rs` invocati dal
   binario Rust (non da una CLI ricostruita a mano). Il valore misurato in §2
   è `d188d02a7cd9dbd5a4c41085871d6b54a8cee1e8856373281f844e5f59fa6d8a`;
   se su una sorgente reale cambia, la strada B si chiude e NVENC non si
   attiva.
2. Aggiungere al registro:

   ```go
   {
       ExtradataSHA256: NVENCFfmpegVideoExtradataSHA256, // d188d02a…
       EncoderRevision: "velox-avc1-high40-nvenc-ffmpeg-v1",
       Label:           "h264_nvenc vbr-cq23 (ffmpeg 8.1.4)",
   }
   ```

   In `internal/kernel/media/canonical_video.go` (o un nuovo
   `nvenc_video.go`) dichiarare la costante e la revisione. Il registro resta
   chiuso: nessun wildcard.
3. **Aggiornare il pacchetto di ricertificazione**
   `perf-garlasco-longform-20261209/02-AVCC-RECERTIFICATION-PACKAGE.md`: la
   matrice passa da 2 a 3 lane; aggiungere la prova end-to-end e la nota che
   `fee62853…` resta la lane di Chronon3d.
4. Aggiornare i test del pacchetto con `-run 'AssemblyReady|NVENC|Extradata|…'`.
   La maggior parte dei gate usa `IsCertifiedVideoExtradata`, quindi eredita la
   nuova voce; i punti da verificare esplicitamente sono:
   - `internal/kernel/media/assembly_contract.go` (`ValidateExact`);
   - `internal/platform/media/assemblyready/facts.go`;
   - `internal/capabilities/script/handler_preflight_extradata.go`;
   - `internal/capabilities/cliprender/adapters/cliprender_publisher.go`;
   - `internal/capabilities/scripts/finaljob/final_job_overlay_stream_wire.go`;
   - `internal/platform/postgres/media/operator_inventory_queries.go`
     (usa `CertifiedVideoExtradataList()`);
   - `internal/capabilities/mediaexec/cut_mode_resolver.go`;
   - `internal/platform/media/finaljob/identity.go`;
   - `internal/capabilities/scripts/renderqueue/overlay_render_cache.go`.
5. **Gate di output lane-aware.** `verifyCanonicalVideoOutput`
   (`video_processor.go:269-299`) oggi accetta solo `7201ce80…` perché
   certifica l'output di `CutAndNormalize`. Va parametrizzato:

   ```go
   func (p *VideoProcessor) verifyEncodedVideoOutput(ctx, path, expected string) error
   ```

   - lane libx264 → `expected = CanonicalVideoExtradataSHA256`;
   - lane NVENC → `expected = NVENCFfmpegVideoExtradataSHA256`.

   **Non** usare `IsCertifiedVideoExtradata` qui: accetterebbe una regressione
   della ricetta come output canonico.
6. **Gate stock.** `video_processor_cut.go:31-40` rifiuta ogni codec diverso da
   `libx264` e ogni preset diverso da `veryfast`. Aprire la lane NVENC solo se
   il ticket è chiuso:

   ```go
   switch {
   case codec == libx264 && preset == veryfast:
   case codec == h264_nvenc && preset == p1:
   default: errore
   }
   ```

   e rimuovere l'override incondizionato in
   `internal/app/wiring/wire_stock_pipeline.go:277`
   (`stockMediaConfig.Policy.Codec = CanonicalStockEncoderCodec`), sostituendolo
   con il valore risolto dalla config (`video.codec` o un nuovo
   `video.stock_codec`) **solo** per la lane NVENC. Il default resta libx264.
7. **Routing del binario.** Il Rust riceve `ffmpeg_path` nella richiesta. Go deve
   avere due executor/processor:
   - canonico: `/usr/local/bin/ffmpeg` 7.0.2 (libx264);
   - NVENC: `bin/ffmpeg-nvenc/ffmpeg` 8.1.4 (solo h264_nvenc).

   Aggiungere `video.nvenc_ffmpeg_path` (env `VELOX_NVENC_FFMPEG_PATH`) e
   selezionare il path in base al codec. Non usare mai 8.1.4 per libx264:
   produrrebbe un `avcC` non canonico (ticket stock 05).

## 4. Semaforo NVENC (obbligatorio prima di alzare la concorrenza)

Il test dell'analisi con 6 sessioni NVENC simultanee mentre Ollama e Chronon3d
giravano ha prodotto 4 fallimenti su 6 con `exit 254` (allocazione sessione).
Non è un problema di CPU: è un limite di sessioni/risorse GPU.

Implementazione consigliata, cross-process:

1. In Rust, un semaforo a file lock (stesso pattern di
   `transcribe_detect_lang._asr_concurrency_slot`) con
   `VELOX_NVENC_MAX_SESSIONS=2` e
   `VELOX_NVENC_LOCK_DIR=/tmp/velox-nvenc-slots`.
2. Acquisire lo slot **attorno all'intera invocazione FFmpeg** di un job NVENC,
   sia in `cut_batch` sia in `cut_and_normalize`, non attorno alla creazione del
   processo soltanto.
3. Classificare `exit 254` / `OpenEncodeSessionEx failed` come
   `NVENC_SESSION_UNAVAILABLE`, ritentare **una volta** dopo jitter 0,5–2 s
   dentro lo slot; poi fallire con errore tipizzato. Nessun fallback silenzioso
   a CPU.
4. Non contare gli slot NVENC nel `max_parallel_cuts` software: sono due
   semafori indipendenti. Con `max_parallel_cuts=3` e 2 slot NVENC, il terzo job
   aspetta lo slot, non parte.
5. Configurare `decode_accelerator: none` per la lane NVENC: il decode CPU +
   NVENC è il percorso più veloce su questo host (11,20 s contro 24,3–27,5 s
   con `-hwaccel cuda`). Non attivare `-hwaccel cuda` per il decode.

## 5. Benchmark e qualità

Su una sorgente 1080p60 reale da 60 s:

| Pipeline | Wall misurato (analisi) | CPU |
|---|---|---|
| ff7 CPU dec + x264 | 18,47 s | 827% |
| ff8 CPU dec + NVENC p1 | 11,20 s | 584% |
| ff8 `-hwaccel cuda` + NVENC | 24,3–27,5 s | — |

Ripetere con la lane certificata e gli argomenti finali. Aggiungere:
PSNR/SSIM contro l'output libx264 su 10 clip; SSIM ≥ 0,98 è la soglia proposta
(da confermare con il prodotto). Verificare che l'`avcC` resti stabile su 3 run
e che 6 job concorrenti con semaforo 2 non producano `254`.

## 6. End-to-end (prima di chiudere)

- [ ] Job di 3 clip con `video.codec: h264_nvenc` e final job
      `video.assemble.copy.v1`.
- [ ] `ffprobe` di ogni segmento e del master: stesso `codec_config_sha256`,
      timebase 90000, GOP uniforme, PTS 0.
- [ ] Nessun `PACKET_COPY_FAILED`; receipt `verification.status=pass`.
- [ ] Playback del master: nessun flash verde/arcobaleno.
- [ ] Piano misto (clip NVENC + stock libx264) → fallback alla lane canonica,
      un solo `avcC`.
- [ ] `wall` del pass canonico < 2.000 ms per clip da 46 s (remux) o 0 se già
      canonico.

## 7. Rollback

```yaml
video:
  codec: "libx264"
```

e restart. Il registro può restare a 3 lane: accettare una sorgente NVENC in
più non cambia il comportamento della lane canonica. Per disabilitare il
semaforo: `VELOX_NVENC_MAX_SESSIONS=0` (nessun limite) solo in un test
isolato, mai in produzione.

## 8. Rischi

- **Hash legato a driver/ffmpeg.** Un aggiornamento NVENC può cambiare
  SPS/PPS. Rimisurare con `RENDERINGGEN_LOG_CANONICAL_SOURCE=1` o con il probe
  Rust su due render identici; se non è stabile, la lane si chiude.
- **Tre lane = più complessità.** Un piano misto con tre identità ricade sulla
  canonica: il guadagno si perde per quell'assemblaggio. È corretto, ma va
  documentato all'operatore.
- **Qualità NVENC.** CQ 23 non è CRF 23: la curva è diversa. Senza SSIM/PSNR e
  una revisione visiva, il guadagno di tempo non è un guadagno di prodotto.
- **Contesa GPU.** Ollama (embedding/enrich) e Chronon3d condividono la A4000.
  Il semaforo a 2 è il punto di partenza; alzarlo richiede una misura con
  carico reale.
