# RP-01 — Il render locale costa 45 minuti per un longform: libx264 software e 2 lane

**Stato:** APERTO (passo 1 applicato, misura da fare; passo 2 NVENC da provare)
**Priorità:** P0
**Area:** `ops/jobs/*/build_payloads.py` → `output.render.render_concurrency`;
`config.yaml` → `video.codec`; `localized_render` (ffmpeg)

## Sintomo

Ogni longform da ~24 minuti di narrazione occupa ~45 minuti di wall. Il tempo non
dipende dal modello, dal TTS o dall'assemblaggio: **quasi tutto è il render delle clip**.

## Evidenza misurata (job `job_1798128186628371962_bacfaaf4`, 2026-12-24)

`GET /api/jobs/job_1798128186628371962_bacfaaf4/full` → `timing`:

```
wall_ms                 2,706,606  (45,1 min)
bottleneck_stage        localized_render   97,9 %
critical_path:
  localized_render      2,649,400 ms
  voiceover                31,500 ms
  post_writer_finalize     10,900 ms
  remote_final_job          9,300 ms
  persistence                  200 ms
```

49 render unit (4 intro + 45 post): `2649,4 s / 49 = 54,1 s` di wall per clip.
Con `render_concurrency=2` ogni clip occupa **~108 s di lane**.

### Perché è lento: chi encode e con cosa

Al boot del server (`/tmp/pipelinegen_server.log`, 17:02:54):
```
registerClipRender: … "encoder":"libx264","preset":"veryfast","crf":23,
"profile_width":1920,"profile_height":1080,"profile_fps_num":24,"profile_fps_den":1
```
`config.yaml` (video):
```yaml
codec: "libx264"
preset: "veryfast"
crf: 23
encoder_threads: 4
```
Il commento in `config.yaml`:
> GPU-required clip encoding: an NVENC runtime failure is terminal.
> Use libx264 explicitly when CPU encoding is desired.

Quindi si è scelto **esplicitamente** l'encoding CPU. La macchina ha una RTX A4000
(16 GB) e `bin/ffmpeg-nvenc/ffmpeg` espone `h264_nvenc`; durante il render la GPU
sta al 40% (memoria 10,9/16,3 GB).

### Benchmark encoder (clip reale 1920×1080@24, 35 s, solo encoding)

Comando:
```bash
f=scratch/assets/0211c3d281f0c87c471e8b9f16217f2e49a750518d61d565b5a26a97b12f58ab/source.mp4
ffmpeg -i "$f" -c:v libx264 -preset veryfast -crf 23 -threads 4 -an out_x264.mp4
./bin/ffmpeg-nvenc/ffmpeg -i "$f" -c:v h264_nvenc -preset p4 -rc vbr -cq 23 -b:v 0 -an out_nvenc.mp4
```
| Encoder | Tempo | Bitrate file (35 s) |
|---|---:|---:|
| libx264 veryfast crf23 threads4 | **9,23 s** | 4,3 MB |
| h264_nvenc p4 cq23 | **3,50 s** | 8,6 MB |

`h264_nvenc` è **2,6× più veloce** ma produce un file più grande a parità di CQ; da
ricalibrare (cq più alto / vbr) se si adotta.

### Perché il guadagno NVENC sul totale sarà minore

`localized_render` per ogni clip esegue: decodifica del sorgente, resize al
`foreground_scale_percent` (92), sfondo sfocato (`blur_source`, 16 px su 1080p),
burn dei sottotitoli (libass), quindi encode. L'encode è solo una parte del costo: la
forecast realistica del solo NVENC è **~30-40% in meno sul render**, non 2,6×.

## Causa radice

1. **Payload** — `render_concurrency=2` era il valore in tutti i builder dei longform
   (`ops/jobs/geopolitica_10ep_20261224/build_payloads.py`,
   `ops/jobs/wack100_5ep_20261224/build_payloads.py`), mentre `config.yaml` dichiara
   `overlay_render_concurrency: 6` e un budget di "6 lanes × 4 thread = 24" core.
2. **Config** — `video.codec: "libx264"` (CPU) su una macchina con GPU NVENC sprecata.
3. `encoder_threads: 4` × 2 lane = 8 thread su 24 → CPU sotto-utilizzata durante il
   render (verificare con `top`/load durante un job).

## Soluzione

### Passo 1 — concorrenza (APPLICATO 2026-12-24, misura in corso)

Nei due builder:
```python
'render_concurrency': 6,   # era 2
```
Payload rigenerati (`geopolitica_10ep_20261224`, `wack100_5ep_20261224`).
`payloadlint` ok. Effetto: le 49 clip sono smistate su 6 lane → atteso ~3× sul render
(45 → ~15 min). **Da misurare sul primo episodio che parte dopo la modifica**
(ep02 geopolitica, in coda).

Rischio da verificare: 6 × (decode + blur + libass + x264) su 24 thread; se il blur
o libass saturano la CPU si vedrà sul job e si ripiegherà su 4.

### Passo 2 — NVENC (da provare, non applicato)

```yaml
# config.yaml (video)
codec: "h264_nvenc"
preset: "p4"
```
Poi restart e render di una clip di misura; controllare:
- qualità percepita vs libx264 crf23;
- dimensione file (col cq alto) e smalto del delivered;
- eventuali differenze di certificazione (avcC / cache cold);
- che `bin/ffmpeg-nvenc/ffmpeg` sia effettivamente usato dal renderer (log
  `registerClipRender`).
Revert immediato a `libx264` se qualcosa non torna.

### Passo 3 (opzionale) — il blur come sospetto

Se dopo i passi 1-2 il render resta >10 min/episodio, profilare per clip:
- `blur_source` a 16 px su 1080p è un filtro pesante; provarlo a 8 px o `none`;
- confrontare il tempo di render con/senza `burn` dei sottotitoli.

## Criteri di chiusura

- Un longform completo arriva a **≤ 20 min** di wall.
- Il timing del job mostra `localized_render` sceso di almeno 2×.
- Nessuna regressione di qualità del video consegnato.

## Postille

- **2026-12-24 17:14** — coda geopolitica avviata (`/tmp/geo_queue.log`): ep01 v2 in
  corso (`job_1798132014420606699_7c8ae957`, render 34/49, concurrency 2 in volo),
  poi ep02…ep10 uno alla volta con `render_concurrency=6`. Wack100 ep01
  (`job_1798132348579899756_b34b9514`) in render con concurrency 2 (submit
  precedente alla modifica).
- **2026-12-24 17:21** — benchmark libx264 vs NVENC eseguito (9,23 s vs 3,50 s su 35 s
  1080p24). Da decidere il passo 2 dopo la misura del passo 1.
- **2026-12-24 17:30** — stato coda: geo ep01 v2 a render 36/49 (concurrency 2, partito
  prima del cambio), wack100 ep01 in render. Nessun episodio con `render_concurrency=6`
  è ancora partito: la prima misura sarà geo ep02, dopo la fine di ep01 v2.
- **2026-12-24 17:36** — **ep01 v2 SUCCEEDED** (`job_1798132014420606699_7c8ae957`, 17:06:54→17:30:54):
  **wall 24,0 min** con `localized_render` **1.386 s** (96,2%) contro i 2.649 s di v1 →
  **~2× più veloce anche con concurrency 2**. Causa: la rimozione degli effetti pesanti
  (bloom/glitch/chromatic aberration/scanlines) e il foreground 92 invece di 75 riducono
  il costo per clip da 54 s a ~28 s. Quindi il guadagno visto finora è del *payload*, non
  della concorrenza.
  - ep02 è stato rifiutato dal circuit breaker (job precedente `16:53` `FROZEN_PLAN_CHANGED`
    durante `COMPILING_AUDIO`): payload cambiato, risottometterò con
    `--ack-previous-failure` a fine coda.
  - ep03 (`job_1798133473394795026_eb21ddeb`, concurrency 6) è in render: prima misura
    reale della concorrenza.
- **2026-12-24 17:40** — - geo_ep03_taiwan_pacifico_chip_20261224 RUNNING 77% (render 26/49 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep03_taiwan_pacifico_chip_20261224.generate-20261224T173108Z" | }
- **2026-12-24 17:45** — - geo_ep03_taiwan_pacifico_chip_20261224 RUNNING 81% (render 38/49 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep03_taiwan_pacifico_chip_20261224.generate-20261224T173108Z" | }
- **2026-12-24 17:50** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 40% (voiceover 1/45)
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 17:55** — giro di modifiche look/durata richiesto dall'utente sui 10 geopolitica:
  `foreground_scale_percent` 92→**85**, blur sfondo 16→**12**, `tts_rate` **1.1x**, BGM
  `bgm6` gain −32→**−26** dB (duck −28), durata clip per episodio portata da ~24/26 min a
  **30,5–32,6 min** con riempimento multi-clip (fino a 3 per segmento, `BUFFER=1.55`),
  `max_duration_ms` 4000000. Causa della durata "23 min": la timeline ha 91 scene (45
  VOICEOVER senza video + 45 post-segment clip): il contenuto video reale è la somma
  delle clip (1.398 s = 23:18). `payloadlint` ok, preflight ok su 9/10 (ep03 occupato).
  ep04 (`job_1798134648928853202_c0e519a5`) è partito con il payload nuovo (80 placement,
  render 2/80 alle 17:53, concurrency 6). Coda di rilancio pronta (`/tmp/geo_redo_queue.sh`):
  a fine coda ep04→ep10 rilancia ep02 (ack), poi ep01 e ep03 con suffisso Drive "v3 30min".
  Wack100 ep01 (`…b34b9514`) ancora in render con il payload vecchio (43 min): da rifare.
- **2026-12-24 18:05** — rete di sicurezza attivata prima di lasciare la macchina:
  `/tmp/watchdog.py` ritenta ogni 5 min i job `geo_ep*`/`wack100*` FAILED (max 2 tentativi,
  con `--ack-previous-failure`), `/tmp/after_all.sh` rilancia Wack100 ep01 col payload nuovo
  (pool esteso a 140 clip / 2.630 s con 7 query ANN → 1.801 s di clip = 30,0 min, preflight ok),
  postilla automatica attiva. Stato: ep04 in render con payload nuovo (80 placement, 6 lane).
- **2026-12-24 17:55** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 71% (render 8/80 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 18:00** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 74% (render 22/80 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 18:05** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 77% (render 41/80 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 18:11** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 82% (render 64/80 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 18:16** — - geo_ep04_riarmo_europa_si_vis_pacem_20261224 RUNNING 84% (render 76/80 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep04_riarmo_europa_si_vis_pacem_20261224.generate-20261224T175042Z" | }
- **2026-12-24 18:21** — - geo_ep05_medio_oriente_hormuz_20261224 RUNNING 70% (render 4/68 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T181831Z" | }
- **2026-12-24 18:26** — - geo_ep05_medio_oriente_hormuz_20261224 RUNNING 76% (render 29/68 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T181831Z" | }
- **2026-12-24 18:31** — - geo_ep05_medio_oriente_hormuz_20261224 RUNNING 79% (render 41/68 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T181831Z" | }
- **2026-12-24 18:36** — - geo_ep05_medio_oriente_hormuz_20261224 RUNNING 82% (render 56/68 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T181831Z" | }
- **2026-12-24 18:41** — - geo_ep05_medio_oriente_hormuz_20261224 RUNNING 84% (render 66/68 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T181831Z" | }
- **2026-12-24 18:46** — - geo_ep06_guerra_ibrida_bigtech_20261224 RUNNING 74% (render 25/81 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep06_guerra_ibrida_bigtech_20261224.generate-20261224T184251Z" | }
- **2026-12-24 18:51** — - geo_ep06_guerra_ibrida_bigtech_20261224 RUNNING 80% (render 58/81 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep06_guerra_ibrida_bigtech_20261224.generate-20261224T184251Z" | }
- **2026-12-24 18:56** — - geo_ep06_guerra_ibrida_bigtech_20261224 RUNNING 83% (render 75/81 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep06_guerra_ibrida_bigtech_20261224.generate-20261224T184251Z" | }
- **2026-12-24 19:01** — - geo_ep07_russia_impero_geografia_20261224 RUNNING 73% (render 15/72 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep07_russia_impero_geografia_20261224.generate-20261224T185949Z" | }
- **2026-12-24 19:06** — - geo_ep07_russia_impero_geografia_20261224 RUNNING 77% (render 34/72 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep07_russia_impero_geografia_20261224.generate-20261224T185949Z" | }
- **2026-12-24 19:11** — - geo_ep07_russia_impero_geografia_20261224 RUNNING 82% (render 62/72 (cache 0, fail 0))
  - wack100_arresto_20261224 RUNNING 70% (render running)
  - coda: "idempotency_key": "geo_ep07_russia_impero_geografia_20261224.generate-20261224T185949Z" | }
- **2026-12-24 19:26** — **video geopolitica sbagliati: causa trovata e corretta.** Due difetti
  del payload: (1) le code `post_segments` avevano **2 clip** e la seconda veniva trimmata
  (es. 33 s + 6 s): il render risolveva però la clip intera (33 s + 34 s = 67 s) mentre
  l'audio della coda copriva solo la prima (33 s) e la timeline dichiarava 39 s → si vedeva
  una clip muta sopra l'audio di un'altra; (2) la scena VOICEOVER mostrava **la stessa clip**
  che poi andava in onda muta. Ora: **1 clip originale per coda, durata intera**, e un
  **b-roll muto diverso** (1–3 clip) legato alla scena voiceover. Aggiunto fallback cross-autore
  per la clip primaria (≥ stima TTS) e prune dei duplicati in coda all'epilogo.
  Tutti i 10 payload: `payloadlint` ok, preflight `ok=true`, 45 code da 1 clip, 48–49 min
  stimati. Tutto il resto (coda, watchdog, postille) fermato e riavviato: nuova coda
  `/tmp/geo_queue2.sh` ep01→ep10 (`job` ep01 inviato 19:25:22Z, Drive `- v2 clip originali`).
- **2026-12-24 19:30** — - geo_ep01_ucraina_tregua_20261224 RUNNING 73% (render 12/49 (cache 0, fail 0))
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 19:31** — **pulizia pool clip**: 450 code pescavano da **131 clip** con una
  clip ripetuta 30 volte. Ora la scelta è a punteggio (uso globale, autore del segmento,
  durata) su tutto il catalogo: **211 clip distinte**, massimo riuso 11 (era 30), 0 clip
  sotto i 20 s. Verificato via `/api/assets/operator/assets` che tutte le 490 clip del
  catalogo hanno parlato (`has_speech=true`). `payloadlint` ok; preflight ok su 9/10
  (ep01 occupato dal job in corso, in coda un redo `ep01_redo.sh` con suffisso Drive
  «v3 clip varie»). ep02→ep10 usano già il pool distribuito.
- **2026-12-24 19:35** — - geo_ep01_ucraina_tregua_20261224 RUNNING 82% (render 41/49 (cache 0, fail 0))
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 19:40** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 73% (render 11/49 (cache 0, fail 0))
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 19:42** — **ep01 (19:25) FAILED al finalize**: `open .../data/finalize-staging/
  .staging/.partial/art_cas_...tmp: no such file or directory`. Causa: il timer
  `pipelinegen-scratch-gc.timer` (19:37, ogni 6 h) spazza `finalize-staging` con
  `sweepGCFiles`, che **rimuove anche la directory radice** quando si svuota; il finalize
  successivo non la ricrea. Fix in `cmd/velox/gc.go`: (1) `finalize-staging` entra in
  `sharedRunScratchTarget` (saltata con un run attivo), (2) dopo lo sweep la radice viene
  ricreata se manca. Binario ricompilato (19:41), dir ricreata a mano. ep02 ripartito
  19:38 (15/49 alle 19:42); ep01 verrà rifatto da `/tmp/geo_ep01_redo.sh` a fine coda.
- **2026-12-24 19:45** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 77% (render 24/49 (cache 0, fail 0))
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 19:50** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 82% (render 41/49 (cache 0, fail 0))
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 19:55** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 85% (render completed)
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 20:00** — - nessun job attivo
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 20:05** — - nessun job attivo
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 20:10** — - nessun job attivo
  - coda: post_writer_finalize: 6.348s (0.6485485813766025%) | CERTIFIED_SUMMARY job_id=job_1798138796090702813_d704d191 duration_video_s=3253.008 duration_audio_s=3253.008 
- **2026-12-24 20:18** — - None QUEUED 0% 
  - geo_ep03_taiwan_pacifico_chip_20261224 RUNNING 77% (render 25/49 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep03_taiwan_pacifico_chip_20261224.generate-20261224T201215Z" | }
- **2026-12-24 20:29** — - geo_ep01_ucraina_tregua_20261224 RUNNING 83% (render 78/83 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep01_ucraina_tregua_20261224.generate-20261224T202439Z" | }
- **2026-12-24 20:34** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 85% (render 84/84 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep02_usa_cina_terre_rare_20261224.generate-20261224T203246Z" | }
- **2026-12-24 20:42** — - geo_ep03_taiwan_pacifico_chip_20261224 RUNNING 75% (render 27/71 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep03_taiwan_pacifico_chip_20261224.generate-20261224T203938Z" | }
- **2026-12-24 20:47** — - geo_ep03_taiwan_pacifico_chip_20261224 RUNNING 83% (render 62/71 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep03_taiwan_pacifico_chip_20261224.generate-20261224T203938Z" | }
- **2026-12-24 20:52** — - nessun job attivo
  - coda: PROJECT_ALREADY_SUCCEEDED: ri-esecuzione autorizzata project=geo_ep05_medio_oriente_hormuz_20261224 motivo=red | job_1798136317195748124_7544fa7a status=SUCCEEDED completed=2026-12-24T18:42 key=geo_ep05_medio_oriente_hormuz
- **2026-12-24 20:57** — - geo_ep05_medio_oriente_hormuz_20261224 QUEUED 0% (job queued)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T205218Z" | }
- **2026-12-24 21:02** — - geo_ep01_ucraina_tregua_20261224 QUEUED 0% (job queued)
  - geo_ep05_medio_oriente_hormuz_20261224 QUEUED 0% (job queued)
  - coda: "idempotency_key": "geo_ep05_medio_oriente_hormuz_20261224.generate-20261224T205218Z" | }
- **2026-12-24 21:07** — - geo_ep01_ucraina_tregua_20261224 QUEUED 0% (job queued)
  - coda: } | TIMING wall=0s queue=0s bottleneck=unattributed (0%) phases=0
- **2026-12-24 21:13** — - geo_ep01_ucraina_tregua_20261224 RUNNING 72% (render 5/34 (cache 0, fail 0))
  - coda: 21:08:27 poll ep01 job_1798146109399142733_debb5ae8 | 21:08:27 QUEUED 0% job queued
- **2026-12-24 21:18** — - geo_ep01_ucraina_tregua_20261224 RUNNING 75% (render 14/34 (cache 0, fail 0))
  - coda: 21:08:27 QUEUED 0% job queued | 21:13:28 RUNNING 72% render 5/34 (cache 0, fail 0)
- **2026-12-24 21:23** — - geo_ep01_ucraina_tregua_20261224 RUNNING 79% (render 23/34 (cache 0, fail 0))
  - coda: 21:13:28 RUNNING 72% render 5/34 (cache 0, fail 0) | 21:18:28 RUNNING 76% render 14/34 (cache 0, fail 0)
- **2026-12-24 21:28** — - geo_ep01_ucraina_tregua_20261224 RUNNING 83% (render 31/34 (cache 0, fail 0))
  - coda: 21:18:28 RUNNING 76% render 14/34 (cache 0, fail 0) | 21:23:29 RUNNING 80% render 23/34 (cache 0, fail 0)
- **2026-12-24 21:33** — - geo_ep02_usa_cina_terre_rare_20261224 RUNNING 73% (render 7/34 (cache 0, fail 0))
  - coda: "idempotency_key": "geo_ep02_usa_cina_terre_rare_20261224.generate-20261224T213011Z" | }
