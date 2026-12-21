# Ingest YouTube: staging gate 3, cut 1080p, Whisper serializzato, 2 job in parallelo

**Status:** ACCEPTED (misurato; chiusura = A/B live, non autorizzato qui)
**Priority:** P1 (142 clip = 104:21 su 8 job)
**Area:** youtube / jobs / worker capacity
**Observed:** 2026-12-05
**Jobs:** `job_1796455885418604919_0b4c2e3b`, `job_1796456139891452753_20e4450f`,
`job_1796456865252369275_5b719742`, `job_1796457531000891050_43dafb4e`,
`job_1796459584642095965_0bb0ceba`, `job_1796460715220682557_cb570629`,
`job_1796461530516346622_92b69284`, `job_1796461973761945403_278c28b2`

> **Correzione rispetto alla prima stesura.** La misura completa degli 8 job
> corregge la lettura del batch 1: `MaxParallel: 2` del profilo `content` non
> limita il fan-out dei clip (misurato **3,70 lane su 4**); riguarda i figli
> `asset.text.materialize`. I limiti reali sono staging (gate 3 + costo per
> blocco), cut 1080p libx264 e gate Whisper a 1 slot.

## Sintesi

Otto job, 142 clip, **104:21** di wall:

- **staging 57:28 (55,07%)**, **fan-out 46:39 (44,70%)**, altro 0:14 (0,23%);
  staging + fan-out = **99,77%** del wall. `queue_wait_ms = 0`,
  `blocked_ms = 0`, `active_ms = wall_time_ms`.
- 100 blocchi di sezione, **1.020,9 MiB** scaricati, **0,30 MiB/s** aggregati:
  lo staging non è banda, è costo per invocazione yt-dlp su un gate globale 3.
- **Mirror full-source mai attivo** per un errore di permessi (fix 2026-12-05):
  lo staging 57:28 è il costo del fallback per-section, non il pavimento
  dell'architettura.
- Dentro il fan-out: **cut 96:25** (55,9% del lavoro), **transcript 69:09**
  (40,1%, cumulato, gran parte è attesa del gate ASR), **upload 6:46** (3,9%),
  **commit 0:12** (0,1%). Parallelismo effettivo **3,70 lane su 4**.
- Leve misurate: **NVENC cq30 2,4–2,8× sul singolo clip, ~2,15× a 8 lane**;
  copy-compatible col final-job solo in un handoff uniforme NVENC fixed-GOP,
  **Whisper 4 slot 2,66×** (2,57× nella verifica locale 2026-12-05; attivo sul
  server), **upload 8 lane senza errori**. Con NVENC + Whisper 4, la coppia
  `w83`+`xqU` è stimata a **16:28–17:38** contro 24:31 sequenziale (−28/−33%);
  il batch a **62–68 min** contro 104:21 (−35/−40%). Stime da benchmark di
  componente, non A/B end-to-end; valgono per un batch interamente NVENC
  fixed-GOP, un piano misto ricade su libx264.

## Metodo e fonti

- DB: `data/observability/api_requests.db.sqlite`, tabelle `run_observability`
  e `run_stage_observations`.
- Per ogni job: `youtube.section_staging` e `youtube.segment_fanout` hanno una
  riga; `youtube.cut`, `youtube.transcript`, `youtube.upload`,
  `youtube.commit` hanno una riga per clip. I totali usano `duration_ms`.
- Sequenza e blocchi ricostruiti da span e da `journalctl _PID=2209`;
  `/api/jobs/{id}/full` per il dettaglio. I job sono stati eseguiti **uno alla
  volta**.
- Output: 142 clip, 6.598 s, **1.216,8 MiB** su Drive, tutte `INDEXED`.
- Mappa video → job:

| Video | Job |
|---|---|
| `0hQRF2jXjOA` | `job_1796455885418604919_0b4c2e3b` |
| `qzVsTXQveN8` | `job_1796456139891452753_20e4450f` |
| `w83j2bzCZ0Q` | `job_1796456865252369275_5b719742` |
| `zFwhy16WEDg` | `job_1796457531000891050_43dafb4e` |
| `XUDruCUOIP0` | `job_1796459584642095965_0bb0ceba` |
| `xqUHX9QWUeI` | `job_1796460715220682557_cb570629` |
| `mItO0UrNnSM` | `job_1796461530516346622_92b69284` |
| `FL_tFDGVETE` | `job_1796461973761945403_278c28b2` |

## Evidenza — batch 1 (4 video, 65 clip)

Batch 1 (`ops/jobs/mafia_saggezza_20261205/queue.log`), un video alla volta:

| Video | Clip | Wall | s/clip |
|---|---:|---:|---:|
| `0hQRF2jXjOA` | 13 | 254 s | 19,5 |
| `qzVsTXQveN8` | 18 | 725 s | 40,3 |
| `w83j2bzCZ0Q` | 15 | 665 s | 44,3 |
| `zFwhy16WEDg` | 19 | 1.280 s | 67,4 |
| **totale** | **65** | **48:46** | 45,0 |

I wall sono arrotondati dal `queue.log`; la tabella completa sotto usa i
valori DB e può differire di pochi secondi.

Split interno di `XUDruCUOIP0` (21 clip, 1.125 s) dagli eventi del job:

- download sorgente: 08:33:04 → 08:43:32 = **628 s (56%)**, 10 blocchi;
- estrazione: 08:43:32 → 08:51:49 = **497 s (44%)**.

I figli `asset.text.materialize` (uno per clip) sono una coda separata:
`job_1796460337882563197_77a07df1` è stato **queued alle 08:45:37, claim alle
08:47:35 (118 s di attesa)** per 60 s di lavoro. Non è il fan-out dei clip.

## Misura completa — 8 job, 142 clip

### Per job

| Video | Wall s | Staging s | Fan-out s | Altro s | Blocchi | Clip | MiB | s/clip |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `0hQRF2jXjOA` | 249,4 | 86,8 | 160,4 | 2,2 | 1 | 13 | 23,9 | 19,2 |
| `qzVsTXQveN8` | 724,3 | 417,8 | 304,8 | 1,6 | 13 | 18 | 185,9 | 40,2 |
| `w83j2bzCZ0Q` | 664,9 | 367,4 | 295,5 | 2,0 | 12 | 15 | 150,7 | 44,3 |
| `zFwhy16WEDg` | 1.278,8 | 780,0 | 497,1 | 1,6 | 15 | 19 | 114,0 | 67,3 |
| `XUDruCUOIP0` | 1.124,7 | 626,3 | 496,4 | 2,0 | 10 | 21 | 165,8 | 53,6 |
| `xqUHX9QWUeI` | 806,2 | 440,7 | 363,8 | 1,7 | 17 | 19 | 145,0 | 42,4 |
| `mItO0UrNnSM` | 437,7 | 153,6 | 282,5 | 1,6 | 12 | 17 | 16,8 | 25,7 |
| `FL_tFDGVETE` | 975,2 | 575,2 | 398,3 | 1,7 | 20 | 20 | 218,8 | 48,8 |
| **Totale** | **6.261,2** | **3.447,8** | **2.799,0** | **14,4** | **100** | **142** | **1.020,9** | **44,1** |

`Altro` = wall − staging − fan-out: overhead di job, non una stage.

### Fan-out per job

| Video | Cut s (n) | Transcript s (n) | Upload s (n) | Commit s (n) | Fan-out s | Lane eff. |
|---|---:|---:|---:|---:|---:|---:|
| `0hQRF2jXjOA` | 267,7 (13) | 294,3 (13) | 30,8 (13) | 1,0 (13) | 160,4 | 3,70 |
| `qzVsTXQveN8` | 637,5 (18) | 396,3 (18) | 60,6 (18) | 1,6 (18) | 304,8 | 3,60 |
| `w83j2bzCZ0Q` | 576,7 (15) | 447,8 (15) | 48,5 (15) | 1,1 (15) | 295,5 | 3,63 |
| `zFwhy16WEDg` | 1.118,0 (19) | 678,6 (19) | 49,6 (19) | 2,3 (19) | 497,1 | 3,72 |
| `XUDruCUOIP0` | 988,0 (21) | 793,5 (21) | 58,7 (21) | 1,7 (21) | 496,4 | 3,71 |
| `xqUHX9QWUeI` | 746,4 (19) | 557,1 (19) | 53,1 (19) | 1,5 (19) | 363,8 | 3,73 |
| `mItO0UrNnSM` | 601,2 (17) | 398,3 (17) | 42,1 (17) | 1,2 (17) | 282,5 | 3,69 |
| `FL_tFDGVETE` | 849,1 (20) | 582,8 (20) | 62,6 (20) | 1,4 (20) | 398,3 | 3,76 |
| **Totale** | **5.784,6 (142)** | **4.148,6 (142)** | **405,9 (142)** | **11,7 (142)** | **2.799,0** | **3,70** |

`Lane eff.` = (cut + transcript + upload + commit) / fan-out. È una metrica di
scheduling, non di CPU pura: i transcript includono l'attesa del gate ASR.

### Totali per stage

| Stage | Tempo | % wall | Nota |
|---|---:|---:|---|
| Staging | **57:28** (3.447,8 s) | 55,07% | 100 blocchi, gate globale 3 |
| Fan-out | **46:39** (2.799,0 s) | 44,70% | 142 clip, 4 lane per job |
| Altro | 0:14 (14,4 s) | 0,23% | overhead di job |
| **Totale** | **104:21** (6.261,2 s) | 100% | 142 clip |

### Dentro il fan-out: dove va il tempo

| Stage | Lavoro cumulato | % lavoro | Wall eq. 4 lane | % wall | Nota |
|---|---:|---:|---:|---:|---|
| Cut | **96:25** (5.784,6 s) | 55,89% | **24:06** | 23,10% | encode 1080p libx264 |
| Transcript | **69:09** (4.148,6 s) | 40,08% | 17:17* | 16,56%* | cumulato, include attesa gate ASR |
| Upload | **6:46** (405,9 s) | 3,92% | 1:42 | 1,62% | 142 file, 4 lane |
| Commit | **0:12** (11,7 s) | 0,11% | 0:03 | 0,05% | persistenza |
| **Totale** | **172:31** (10.350,8 s) | 100% | **43:08** | 41,33% | 3,70 lane effettive |

\* Il transcript è serializzato dal gate ASR a 1 slot: il valore 17:17 è
l'equivalente a 4 lane, non il tempo fisico. Il lavoro ASR effettivo è stimato
in **~25:48** (142 × 10,9 s, misurato su 8 clip). Il resto è attesa del lock.

### Staging: 100 blocchi, non banda

- **100 blocchi**, 1.020,9 MiB, 3.447,8 s di wall, **0,30 MiB/s** aggregati.
- Tempo servizio blocco ricostruito: **media 81 s**, mediana **77 s**, p90
  **146 s**. Blocchi ≤5 MiB: **46,5 s** medi. Correlazione dimensione/tempo:
  **0,24** → la dimensione spiega poco del tempo.
- `sectionStageConcurrency = 4`
  (`internal/capabilities/youtube/usecase/extraction_staging.go`) mentre il gate
  globale `VELOX_YOUTUBE_GLOBAL_YTDLP_CONCURRENCY` è al default **3**
  (`internal/platform/downloader/youtube_gate.go`). La quarta lane aspetta.
- Nessun evento 429/cooldown nei log del run.
- Se 81 s è servizio effettivo, il gate 3 è usato per ~45:00 su 57:28
  (**~78%**): parte del guadagno di un quarto slot può essere assorbita da gap
  di scheduling. La stima teorica 3→4 lane è −25%, ma va misurata.
- **Root cause del mirror full-source mai attivo (fix 2026-12-05):**
  `/var/cache/pipelinegen` era `root:root 755` e
  `/var/cache/pipelinegen/ytdlp-mirror` non esisteva; il server gira come
  `pierone` (uid 1001) e non poteva crearlo, quindi `mirrorRoot()` falliva e
  ogni blocco seguiva il path per-section. Creata la directory
  `pierone:pierone 0750`, scrittura verificata; `mirrorRoot()` la vede al
  prossimo download senza restart. Il prossimo run non deve più loggare
  `mirror full-source unavailable`; la directory deve popolarsi e lo staging
  deve scendere: **misura da fare**.
- **Soglia single-block (2026-12-05):** lo staging passa `VideoBlockCount`
  (numero di blocchi del video) al downloader; con **1 blocco** il mirror
  full-source è disabilitato e resta il singolo download di sezione, con
  **≥2 blocchi** il mirror è attivo. Prima il mirror veniva tentato anche per
  un video con un solo blocco, dove scaricare l'intera sorgente è una
  pessimizzazione. Test: `TestFullSourceMirrorAllowedByVideoBlockCount`,
  `TestTryDownloadSectionsViaMirror_SingleBlockSkipsFullSource`,
  `TestStageSectionBlocks_*` **PASS**. Il binario in esecuzione non è stato
  ricostruito: la soglia è in sorgente e nei test, non ancora attiva in
  produzione.

Tolleranza merge (stima, dall'analisi dei confini):

| Gap merge | Blocchi | Δ blocchi | Sorgente extra |
|---:|---:|---:|---:|
| 15 s | 100 | — | — |
| 30 s | 90 | −10% | n.d. |
| 45 s | 82 | −18% | n.d. |
| **60 s** | **76** | **−24%** | **+886 s (14:46)** |
| 90 s | 64 | −36% | +1.758 s (29:18) |
| 120 s | 52 | −48% | +2.996 s (49:56) |

60 s è il candidato: −24% di blocchi, costo +886 s di sorgente. Riduce il
numero di invocazioni yt-dlp, non la banda; verificare che i confini dei clip
restino corretti.

## Conclusioni

1. **Lo staging è il collo di bottiglia (55,07%), ma non per banda.** 1.020,9
   MiB in 57:28 = 0,30 MiB/s aggregati; il costo è per invocazione yt-dlp
   (media 81 s/blocco) su un gate globale 3. Il mirror full-source era però
   inattivo per permessi (fix 2026-12-05): 57:28 è il costo del fallback
   per-section, non il pavimento dell'architettura. La quarta lane dello
   staging non aggiunge throughput finché il gate resta 3. Leve: gate 4 (misurare 429) o
   merge tolerance 60 s (−24% blocchi, stima −20% staging).
2. **Il cut è il costo più grande del fan-out (96:25, 55,9% del lavoro;
   ~24:06 di wall equivalente, 23,1% del wall).** È 1080p libx264 su Xeon E3 v2
   senza AVX2; il fan-out gira a 3,70 lane su 4. NVENC cq30 riduce il cut di
   **2,4–2,8×** sul singolo clip (**~2,15× a 8 lane**) con dimensione e qualità
   confrontabili; il clip reale fixed-GOP misura 2,43× media / 2,50× mediana.
   È copy-compatible col final-job solo in un handoff uniforme NVENC fixed-GOP;
   misto o scene-cut → lane canonica e ricodifica (verifica sotto). È la leva
   che libera anche CPU per il parallelismo.
3. **Whisper è il secondo costo (69:09 cumulati, 40,1% del lavoro), ma è
   serializzato dal gate ASR a 1 slot.** Il lavoro effettivo è ~25:48; il resto
   è attesa. Con `VELOX_WHISPER_MAX_CONCURRENCY=4` la trascrizione di 8 clip
   passa da 86,9 s a 32,6 s (**2,66×**); 8 slot non aggiungono throughput e
   usano 7,5 GB di VRAM. È una leva di config a costo quasi zero.
4. **Upload e commit non sono un problema.** 6:46 di lavoro (3,9%) e 0:12 di
   commit; 8 upload concorrenti da 16,3 MB completano in 16,2 s senza errori.
5. **La coda dei job è zero; i video sono stati eseguiti uno alla volta.**
   Due job in parallelo non aumentano il throughput dello staging (gate 3
   condiviso): attaccano solo la sovrapposizione del fan-out. Il pavimento è
   **57:28**. Con NVENC + Whisper 4 la stima è 62–68 min sul batch
   (−35/−40%); con libx264 + Whisper 4, 75–85 min (−19/−28%). La coppia
   `w83`+`xqU` scende da 24:31 a 16:28–17:38 con NVENC (−28/−33%).
6. **`MaxParallel: 2` del profilo `content` non è il limite del fan-out clip.**
   Il fan-out misurato è 3,70 lane su 4; la coda `asset.text.materialize` è un
   effetto separato (118 s di attesa nel batch 1). Non alzare `MaxParallel` per
   “sbloccare” il fan-out: non è quello il collo.
7. **Il pool `youtube_clip.extract` ha 2 worker** (log del server), quindi due
   job possono girare; `VELOX_CONCURRENT_VIDEO_EXTRACTS=4` è la larghezza del
   fan-out per job, non il numero di job.

## Leve misurate (benchmark di componente)

### NVENC vs libx264

**Test precedente** (clip 55 s, 1920×1080, 24 fps, stessi flag canonici
`-profile:v high -level:v 4.0 -bf 0 -refs 1 -flags +cgop -g 48 -keyint_min 48`).

| Encoder | Tempo | Dimensione | SSIM | PSNR |
|---|---:|---:|---:|---:|
| libx264 veryfast CRF 23 | 20,59 s | 17,0 MB | 0,994925 | 45,82 dB |
| **NVENC p6 cq30** | **7,14–7,48 s** | **16,4 MB** | **0,994705** | **47,36 dB** |

A 8 lane (2 job × 4): libx264 **80,89 s**, NVENC **37,63 s** (**~2,15×**);
CPU 1.498% vs 574%; GPU 18,3% media, 47% picco, 2,7 GB VRAM. Qualità
praticamente equivalente
(SSIM −0,02%, PSNR +1,5 dB). Build NVENC pronta in
`refactored/bin/ffmpeg-nvenc/ffmpeg` (FFmpeg n8.1.4, `h264_nvenc`/`hevc_nvenc`/
`av1_nvenc`, `ffprobe` sibling); config candidata `codec: h264_nvenc`,
`preset: p6`, `crf: 30`.

**Clip reale `XUDruCUOIP0` (2026-12-05).** Clip
`data/media/clips/general/yt_XUDruCUOIP0/yt_XUDruCUOIP0_1182_1272_v1_il-confronto-a-rebibbia-tra-giovanni-e-b.mp4`:
90 s, 1920×1080, 24 fps. Taglio `00:10–01:05` = **55 s / 1320 frame**,
video-only come i frammenti final-job. Baseline libx264 canonical
(`-refs 1 -sc_threshold 0 -x264-params scenecut=0:open-gop=0:keyint=48:min-keyint=48`,
color BT.709, timescale 90000); NVENC `p6 cq30` con
`-no-scenecut 1 -strict_gop 1 -forced-idr 1`. Tre run per encoder.

| Encoder | Run 1 | Run 2 | Run 3 | Mediana | Media | Dimensione |
|---|---:|---:|---:|---:|---:|---:|
| libx264 canonical | 17,759 s | 16,315 s | 17,931 s | **17,759 s** | 17,335 s | 9,14 MiB |
| **NVENC p6 cq30 fixed-GOP** | **7,288 s** | **7,101 s** | **7,048 s** | **7,101 s** | **7,146 s** | **7,84 MiB** |

Speedup: **2,43×** sulla media, **2,50×** sulla mediana; **−58,8% / −60,0%**
di tempo. Output NVENC **−14,2%** di dimensione.

| Encoder | SSIM All | PSNR medio |
|---|---:|---:|
| libx264 canonical | 0,996664 | 50,70 dB |
| h264_nvenc p6 cq30 fixed-GOP | 0,995691 | 50,56 dB |

Delta: SSIM **−0,00097** (−0,10% relativo), PSNR **−0,15 dB**. La variante
NVENC senza `-no-scenecut 1` è leggermente più veloce (~7,07 s) ma ha keyframe
ai scene cut e **non è copy-ready**; per il final-job serve la variante fixed-GOP.

#### avcC e passaggio al final-job (verifica 2026-12-05)

- libx264 canonical: avcC `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`,
  GOP chiuso/fisso 48, 1320 frame, start 0, timebase 1/90000.
- NVENC fixed-GOP: avcC `edd633d2b2d339feafc9b42973b3c12862e45559524ecb6321a5469f281251ad`
  (**≠ canonical**), stream contract OK, GOP chiuso/fisso 48, 1320 frame, start 0,
  timebase 1/90000.
- NVENC default (senza `-no-scenecut 1`): avcC `35a3a19f…`, keyframe extra a
  70, 118, …; `gopCloses=false`, il censimento riporta `source_gop_not_closed`.
- `sourceCensus` sul clip fixed: `certifiedFor(own avcC)=true`.
- `finalJobNegotiateIdentity`: handoff **uniforme NVENC** → `edd633d2…`;
  handoff **misto NVENC+libx264** → canonical `7201ce80…`.
- `copyCertifiedWindow`: frammento con avcC `edd633d2…`, 1320 frame, GOP chiuso,
  start 0; `certifyFragment(identity, 1320)` **PASS**.
- Il gate remoto non è stato eseguito in questo repo: serve un handoff reale a
  Master 51. Il gate remoto richiede che tutti gli input condividano lo stesso
  avcC, non che sia il canonico (vedi ticket 2026-12-03).

Verifica eseguita con le funzioni reali del package `finaljob`
(`probeFinalJobFragment`, `sourceCensus`, `finalJobNegotiateIdentity`,
`copyCertifiedWindow`, `certifyFragment`) su clip video-only locali. Test
temporaneo, nessuna modifica al codice di produzione.

**Verdetto.** NVENC non è uno switch globale: è compatibile col final-job solo
se (a) il cut/render NVENC ha GOP chiuso/fisso (`-no-scenecut 1 -strict_gop 1
-forced-idr 1`), (b) tutte le sorgenti dell'handoff condividono lo stesso avcC
NVENC, (c) ogni finestra parte su un confine GOP ed è dentro la sorgente. Un
piano misto o un NVENC con scene cut torna alla lane canonica libx264 e
ricodifica. Il path di cut di produzione (`CutAndNormalize`) rifiuta ancora
`h264_nvenc` prima dell'encode; `NewSegmentPreparer` pinna libx264 per il
fallback. Abilitarlo richiede una lane NVENC esplicita e un run end-to-end.

### Whisper

8 clip da ~60 s:

| Slot ASR | Tempo | Speedup |
|---:|---:|---:|
| 1 (default attuale) | 86,94 s | 1,00× |
| **4** | **32,64 s** | **2,66×** |
| 8 | 31,40 s | 2,77× |

8 slot: 7,5 GB VRAM, GPU 100% di picco. 4 è il sweet spot: quasi tutto il
guadagno, con VRAM inferiore ai 7,5 GB misurati a 8 slot. Il server non
impostava `VELOX_WHISPER_MAX_CONCURRENCY` (default 1); dal 2026-12-05 il
drop-in `scripts/systemd/pipelinegen.service.d/whisper-concurrency.conf` lo
porta a **4**.

Verifica ASR fan-out sul host (2026-12-05), 8 clip locali da 60 s, un processo
per clip, `--language it`, modello già caldo:

| Slot ASR | Tempo | Speedup | Errori |
|---:|---:|---:|---:|
| 1 | 108,11 s | 1,00× | 0 |
| **4** | **42,14 s** | **2,57×** | **0** |

I tempi assoluti non sono confrontabili con la tabella sopra (clip e cache
diverse); il rapporto conferma il guadagno. Il fan-out completo degli 8 job
YouTube non è stato rieseguito: YouTube risponde ancora con il bot check.

### Upload concorrente

8 file da 16,3 MB su Drive:

| Lane | Tempo | Successi | Errori/rate-limit |
|---:|---:|---:|---:|
| 4 | 19,79 s | 8/8 | 0 |
| 8 | 16,15 s | 8/8 | 0 |

Nel batch reale: 142 upload, 6:46 di lavoro, 0 errori. Raddoppiare le lane può
risparmiare meno di 1 minuto sul batch (6:46/4 − 6:46/8): non è la leva
principale.

## 2 job in parallelo — stima

| Scenario | Coppia `w83`+`xqU` | Batch 8 video |
|---|---:|---:|
| Sequenziale misurato | 24:31 (1.471 s) | 104:21 (6.261 s) |
| Parallelo libx264 + Whisper 4 (stima) | 18:24–19:32 (1.104–1.172 s) | 75–85 min |
| Parallelo NVENC cq30 + Whisper 4 (stima) | 16:28–17:38 (988–1.058 s) | 62–68 min |

Risparmio stimato: coppia −20/−25% con libx264, −28/−33% con NVENC; batch
−19/−28% con libx264, −35/−40% con NVENC. **Non è un A/B end-to-end:** sono
proiezioni da benchmark di cut, Whisper, upload e dai tempi per stage.

Condizioni perché la stima regga:

- staging gate 3 invariato (due job non aumentano la banda; il pavimento resta
  57:28);
- `VELOX_WHISPER_MAX_CONCURRENCY=4` (con 1 slot le trascrizioni si
  serializzano e il fan-out dei due job si accoda);
- NVENC cq30 (con libx264 8 cut usano ~15 core + Whisper 4,5 + staging 3–6:
  ~22,5–25,5 core su 24, al limite);
- upload 8 lane (misurato sicuro);
- due job inviati insieme, con destinazione usa-e-getta o local-only.

## A/B proposto

Su 4 video con la stessa forma, più una coppia per il test a 2 job:

1. **Baseline**: gate 3, staging 4, libx264, Whisper 1, un video alla volta.
2. **Gate 4** (`VELOX_YOUTUBE_GLOBAL_YTDLP_CONCURRENCY=4`): guardare 429,
   `yt429Cooldown`, tempo servizio blocco e staging wall. Non alzare lo staging
   a 6 senza questa prova.
3. **Merge 60 s**: −24% blocchi attesi, +886 s di sorgente; verificare i
   confini dei clip e il tempo di staging.
4. **NVENC cq30**: verifica di componente completata il 2026-12-05 (cut, size,
   SSIM/PSNR, avcC, GOP e packet-copy final-job). Resta il run end-to-end su
   Master 51 per certificare l'assemblaggio reale.
5. **Whisper 4**: slot 1 vs 4; misurare transcript, VRAM, GPU e il tempo del
   fan-out.
6. **2 job in parallelo**: stessa coppia sequenziale vs parallela; misurare
   wall, CPU, GPU/VRAM, 429 e fallimenti.
7. **`MaxParallel` del profilo `content`**: solo se si misura la coda
   `asset.text.materialize`; non è il collo del fan-out clip.

Metriche: `run_stage_observations`, `stage_elapsed_seconds`, messaggi
`Downloading source sections: n/N` e `Extracting clips: n/N`, CPU/GPU/VRAM,
429, errori canonical/avcC. Criterio di successo del 2-job: wall < 0,8×
sequenziale, nessun 429, nessun errore avcC, CPU < 90%, VRAM < 12 GB.

## Leva scartata

Ridurre `sectionStageConcurrency` a 3 per “allinearlo” al gate non guadagna
nulla: il quarto blocco oggi non consuma banda, consuma solo uno slot di
scheduler. Il valore va alzato dal lato gate, o lasciato com'è.

## Limiti della misura

- I 2 job sono una **stima** da benchmark di componente; non c'è un A/B
  end-to-end.
- I 69:09 di transcript sono durate cumulate delle stage, non lavoro ASR: il
  gate a 1 slot include l'attesa. Il calcolo effettivo (~25:48) è stimato dal
  benchmark a 1 slot.
- SSIM/PSNR sono misurati contro una sorgente già compressa e con flag
  semplificati rispetto alla ricetta esatta del codec Rust; sono indicativi,
  non un collaudo di qualità.
- Il benchmark upload usa processi admin separati (startup incluso), non il
  publisher in-process.
- NVENC non è ancora attivo in produzione: i gate downstream (avcC/concat) non
  sono stati esercitati.
- Gli 8 job sono stati eseguiti uno alla volta; non ci sono dati reali di
  sovrapposizione tra due job.

## Criterio di chiusura (2026-12-05)

**Stato: APERTO solo su NVENC end-to-end e 2 job.** La seconda tornata
(§ sopra) ha chiuso mirror, cutter ffmpeg, Whisper 4, gate 4 e merge 60 s con
misure reali; restano la lane NVENC (che richiede un handoff reale a Master 51)
e l'A/B a 2 job. Ogni altra leva del ticket ha ora un numero, non una stima.

Verificato **staticamente** sul worktree attuale (le premesse di config, non i
guadagni):

| Premessa del ticket | Verifica |
|---|---|
| Gate globale yt-dlp = 3 | `internal/platform/config/types_external.go:44` (`default:"3"`, env `VELOX_YOUTUBE_GLOBAL_YTDLP_CONCURRENCY`) |
| Staging per sezione a 4 lane, con gate a 3 | `internal/capabilities/youtube/usecase/extraction_staging.go:76` (`sectionStageConcurrency = 4`) |
| `MaxParallel: 2` del profilo `content`, e non è il limite del fan-out clip | `internal/app/workerruntime/profiles.go:88` |
| Whisper serializzato di default, leva a costo zero | `internal/capabilities/cliprender/adapters/whisper_gate.go` (legge `VELOX_WHISPER_MAX_CONCURRENCY`); test `whisper_gate_test.go` verde |
| Esecuzione del fan-out | `go test ./internal/capabilities/youtube/usecase/ -run 'FanOut|Staging|Section' -count=1` → ok |

**Non verificabile da qui** (dichiarato nel ticket stesso, §"Limiti della
misura", qui confermato): il fix di permessi che avrebbe riattivato il mirror
full-source, l'attivazione di Whisper 4 sul server, lo stato NVENC in
produzione e ogni numero di parete. Sono fatti di deployment: senza accesso al
run reale non possono diventare un "verde".

## Seconda tornata — misure eseguite (2026-12-05 12:00–12:32)

Questa tornata ha avuto accesso al deployment: le premesse sopra sono state
verificate e le leve principali misurate. Il deploy è stato rifatto da un
albero pulito con il solo patch della wave; l'identità del binario è
`8b6954c02`, `git_dirty=false`, `/ready` = `ready`.

### Deploy verificato

| Voce | Prima | Dopo |
|---|---|---|
| yt-dlp risolto dal servizio | 2026.08.19 (108 giorni, `stale=true`) | **2026.10.21** (`stale=false`) |
| Binario | `309ec8b33`, `git_dirty=true`, `/ready` 503 `dirty_build` | **`8b6954c02`, `git_dirty=false`, `/ready` 200**; alle 12:55 il landing concorrente ha riavviato su **`d999faba6`**, anch'esso `git_dirty=false` e con lo stesso codice wave |
| Whisper | default 1 slot | **4 slot** (`VELOX_WHISPER_MAX_CONCURRENCY=4`) |
| Ollama | spento | attivo (`/ready` verde) |
| Env obbligatorio nuovo | assente | `PIPELINEGEN_MEDIA_POSTGRES_EMBEDDING_MODEL=intfloat/multilingual-e5-base` (drop-in `media-embedding.conf`) |

L'aggiornamento di yt-dlp è stato fatto nell'install utente che il wrapper
`scripts/yt-dlp-pipeline` risolve (`$HOME=/home/pierone`); il download di
sezione reale funziona di nuovo (il bot check è rientrato).

> **Nota di provenienza.** Durante la tornata HEAD è avanzato da `b1531036c` a
> `d999faba6` (landing del lavoro in-flight di un'altra sessione). Le misure
> sono state eseguite con la build wave `8b6954c02` (`b1531036c` + solo la
> patch mirror/soglia/cutter); alle 12:55 il landing concorrente ha
> ricostruito e riavviato il servizio su `d999faba6` (build 12:52:05,
> `git_dirty=false`), che contiene lo stesso codice wave. Per mirror, soglia
> e cutter le due build sono equivalenti.

### Mirror full-source: A/B sullo stesso set

Video `xqUHX9QWUeI`, 17 blocchi, 905 s di sorgente. Stesso harness
(`cmd/benchstage`), stesso downloader, stesso `FFMPEG_PATH`, 4 lane; nessun
DB/Drive. La baseline "OFF" è stata rimisurata con l'yt-dlp nuovo, quindi è
confrontabile al byte con i rami ON.

| Ramo | Wall | Byte scaricati/scritti | Esito |
|---|---:|---:|---|
| OFF (per-section) | 462,4 s | 145,0 MiB | 17/17 |
| ON cold (full-source da zero) | **442,8 s** | 158,3 MiB | 17/17 |
| ON warm (full-source in cache) | **273,8 s** | 158,3 MiB | 17/17 |

Full source: **342.262.929 B (326,4 MiB)**, scaricato in ~150 s; i 17 tagli
locali sono il resto del wall. La produzione storica (440,7 s) e la baseline
rimisurata (462,4 s) coincidono entro il rumore di rete (+4,9%).

**Verdetto.** A freddo il mirror è **neutro**: −4,2%, e scarica **2,25×** i
byte delle sezioni perché il video è coperto solo per ~36%. Il risparmio di
16 invocazioni yt-dlp è quasi tutto assorbito dai byte extra. A caldo è un
guadagno reale (**−40,8%**), quindi serve per retry, cache e run ripetuti, non
come leva di throughput cold. La frase "il mirror è il pavimento dello
staging" non è supportata dalla misura.

### Root cause del mirror inattivo: `-fps_mode` su ffmpeg 4.4.2

Il fix dei permessi era necessario ma non sufficiente. Il cutter locale del
mirror usava `-fps_mode cfr`, opzione introdotta in ffmpeg 5.1: il binario di
produzione `/usr/bin/ffmpeg` è **4.4.2** e risponde `Unrecognized option
'fps_mode'`. Effetto: il mirror scaricava i 326 MiB, falliva ogni taglio e
rifaceva tutto per-section — il caso peggiore, +326 MiB per nulla.

Fix: `-vsync cfr`, alias accettato sia da 4.4.2 sia da 7.0.2 (verificato con
`ffmpeg -f lavfi -i testsrc ... -vsync cfr`). Dopo il fix il ramo cold passa
17/17 e il caldo 17/17. Test mirati `TestFullSourceMirrorAllowedByVideoBlockCount`,
`TestTryDownloadSectionsViaMirror_SingleBlockSkipsFullSource`,
`TestStageSectionBlocks_*` **PASS**.

### Whisper 4 end-to-end

Job `job_1796473667797249464_7dd9f31b`, 12 clip da 50 s su finestre nuove del
video `xqUHX9QWUeI`, destinazione di test `Clips/_bench_20261205`
(`15CViufK__xpSxYsXOyGD3u2Uqh14CEvD`), mirror caldo, 4 slot ASR.

| Stage | Tempo |
|---|---:|
| Wall | **213,4 s** |
| Staging (12 blocchi) | 138,7 s |
| Fan-out | 74,0 s |
| Cut (12) | 10,2 s (copia) |
| Transcript (12, 4 slot) | 212,4 s cumulati |
| Upload (12) | 38,2 s |
| Commit (12) | 0,8 s |

Esito: **12/12 `processed`, 12 `INDEXED`, 12 con `drive_file_id`**, cartella
test con 12 file. Le trascrizioni partono in gruppi di 4 (12:30:08 →
12:30:26/28, poi il gruppo successivo), quindi i 4 slot sono effettivamente
usati. Fan-out **6,2 s/clip** contro **19,1 s/clip** del baseline (3,1×).

**Caveat.** Il cut è 0,85 s/clip perché il mirror ha già prodotto sezioni
canoniche in staging: il costo di encode è stato spostato lì. Non attribuire
tutto il 3,1× a Whisper; la misura isolata 1 vs 4 slot resta **2,57×**
(108,11 → 42,14 s, 8 clip).

### Conseguenza di progetto: mirror e NVENC sono in conflitto

Il cutter del mirror produce frammenti canonici libx264 (l'avcC del
final-job), quindi **NVENC non è utilizzabile** su quel tratto: abilitare il
mirror come default toglie il 2,4–2,5× di NVENC sul cut. Poiché il mirror cold
è neutro, la scelta ragionevole è:

- **non** abilitare il mirror come leva di throughput cold;
- tenerlo disponibile per retry/cache (dove vale −40,8%);
- tenere la soglia single-block, che evita di scaricare l'intera sorgente per
  un video che ha già una sola sezione;
- perseguire NVENC per il cold, dove il cut resta encode.

La cartella `Clips/_bench_20261205` con le 12 clip di misura è lasciata come
evidenza; va svuotata quando non serve più.

### Gate globale 3 → 4 (A/B staging-only)

Stessi 17 blocchi, stesso harness, `VELOX_YOUTUBE_GLOBAL_YTDLP_CONCURRENCY` a 4.

| Ramo | Wall | Byte | Esito |
|---|---:|---:|---|
| Gate 3 (baseline) | 462,4 s | 145,0 MiB | 17/17 |
| **Gate 4** | **387,7 s** | 145,0 MiB | 17/17 |

**−16,2%**, nessun 429/cooldown nei log della prova. È la leva cold più solida
misurata in questa tornata (meglio del mirror cold). Da confermare su più video
prima di cambiare il default di produzione: il gate è globale e protegge l'IP,
quindi un singolo run senza 429 non basta a certificarlo.

### Merge 15 s → 60 s (A/B staging-only)

| Ramo | Blocchi | Sorgente | Wall | Byte | Esito |
|---|---:|---:|---:|---:|---|
| 15 s | 17 | 905 s | 462,4 s | 145,0 MiB | 17/17 |
| **60 s** | **11** | **1.186 s** | **613,9 s** | **184,3 MiB** | **10/11** |

**+32,8% di wall e +27% di byte** (la sorgente coperta passa da 905 a 1.186 s,
+31%): il costo dello staging è proporzionale ai
secondi scaricati, non alle invocazioni, per questa forma di workload. Il
blocco fallito (`00:22:48-00:23:48`) è un `Please sign in` transitorio, non un
429; con blocchi più grandi un singolo fallimento espone più segmenti al
fallback per-section. **Leva scartata**: la stima −20% non è confermata.

### Stato delle leve dopo la seconda tornata

| Leva | Esito misurato | Azione |
|---|---|---|
| Mirror cold | −4,2% (neutro) | non usarlo come default di throughput |
| Mirror warm | −40,8% | utile per retry/cache |
| Gate 4 | −16,2% | candidato cold; confermare 429 su più video |
| Merge 60 s | +32,8% | **scartata** |
| Whisper 4 | 2,57× isolato; fan-out 74 s su 12 clip | attivo |
| NVENC | 2,4–2,5× di componente | conflitto col mirror; serve lane end-to-end |
| 2 job in parallelo | solo stima | non misurato |

Restano fuori da questa tornata: la lane NVENC end-to-end (Master 51), l'A/B
2 job e la pulizia della cartella test.

### Aggiornamento 21/12 — map encode p1/p3/p6

Benchmark con gli stessi flag della map profile (`h264_nvenc -gpu 0 -tune hq
-rc vbr -cq 15 -b:v 0`, GOP fisso 48) su 14 s reali estratti dal mirror
`SySsrVAyYR8` (1280×720@25), 3 run per preset con job concorrenti: p1 3,09 s,
p3 3,34 s, p6 3,55 s di mediana; qualità vs sorgente p6 SSIM 0,995881 /
50,79 dB, p3 0,995681 / 50,59 dB, p1 0,995394 / 50,35 dB; dimensione 18,9 /
19,1 / 19,8 MB. L'`avcC` del campione è identico per i tre preset.
**Decisione:** non cambiare preset: il −6/−13% di wall non compensa la perdita
qualitativa e il rischio di ricertificazione. `native_avcc_sha256` resta intatto.
