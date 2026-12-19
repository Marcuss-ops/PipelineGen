# Perf longform Garlasco — ticket 2026-12-09

**Origine:** analisi del job `garlasco-ris-longform-20261209-v2`
(`job_1796817193511570337_bdbe47cf`, payload
`ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v2.generate.json`).
Il job è partito alle **11:53:13Z** e alle **12:16:43Z** era ancora dentro
`scene_ready_wait` con `operation_elapsed=970 s`.

**Perimetro misurato in questo audit:** log live del 2026-12-09 (trascrizione
`journalctl -u pipelinegen`, `-u renderinggen-worker`, `-u chronon3d`), payload
del job, codice di `refactored` e `RenderingGen` citato in ogni ticket.

**Perimetro non misurato qui:** host Master 51 / Worker 57, qualità percettiva
dei video, carico del `embedding_server` oltre il dato riportato (99% CPU),
valori effettivi di `/etc/renderinggen/renderinggen.yaml` e dei drop-in
systemd: sono dati live, non ricavabili dal repository. Ogni ticket distingue
"verificato nel repo" da "misura riportata".

## La diagnosi sbagliata da non ripetere

Il primo sospetto è stato il TTS, perché l'heartbeat diceva
`GENERATING_SCENE_TEXT / scene_ready_wait`. I log smentiscono il TTS:

| Fatto | Misura (log live 2026-12-09) |
|---|---|
| Job v2 avviato | 11:53:13Z |
| Ultima delle 36 voci TTS completata | **12:00:39Z** (≈3–4 s per voce su `tts_edge_server.py`) |
| `scene_ready_wait` bloccato da | 12:00:39Z fino a oltre 12:16:43Z |
| Di cosa era in attesa | `c.renderWg.Wait()` — il fan-out dei render locali `chronon_vulkan` (35 clip unici; il run ha riportato 35/35, da riconciliare con le 65 unità del payload — vedi ticket 03) |
| `lane_wait_ms` per clip | **48.459,1 ms** |
| `render_ms` per clip da 46 s | **48.627 ms** (≈22,7 fps) |
| GPU durante il render | **19% util, 43 W / 140 W, 2,4 GB / 16 GB** |
| Canonicalizzazione post-render | **+15.667 ms** per clip (`wall=15667ms`) |

Quindi: il TTS è costato ~7 minuti, il render locale ha dominato il resto. Il job era all'ultima unità di render (`clip-corpo-30`,
`yt_3L6fqRn2WrA_470_537_v1`): **non va interrotto senza aver prima verificato
che sia già terminale** (`journalctl` e stato job), perché un kill a quel punto
brucia un lavoro quasi finito.

## Ticket di questa area

| # | Ticket | Priorità | Spreco | Evidenza sintetica | Stato |
|---|---|---|---|---|---|
| 01 | [Un solo render alla volta: lane e job slot](01-gpu-lanes-serializzati-producer-renderinggen-chronon.md) | **P0** | Attese | `lane_wait ≈ render`, GPU 19%, live `gpu_lanes=1` e `CHRONON_RENDER_JOB_SLOTS=1`; `render_concurrency` **non** è la leva (vedi ticket) | PARZIALE |
| 02 | [Doppia codifica NVENC → x264 canonico](02-canonical-x264-dopo-nvenc.md) | **P0** | Sovra-elaborazione | `+15,7 s` di x264 per clip dopo un render NVENC da 48 s; `native_avcc_sha256: []` | PARZIALE |
| 03 | ["Render duplicati" e coalescing burn-in](03-render-duplicati-e-coalescing-burn.md) | P1 | Decisione editoriale | 35 clip unici ma **65 unità distinte** (ponte + cutaway): il coalescer non può ridurle; i burn-in restano esclusi | CHIUSO |
| 04 | [Igiene payload: force_refresh, concurrency, Drive](04-payload-force-refresh-concurrency-drive.md) | **P0** (solo payload) | Attese + Sovra-elaborazione | `force_refresh=true` (L5), `concurrency=1` (L65), `render_concurrency=1` (L1816) | CHIUSO (payload) |
| 05 | [Osservabilità di `scene_ready_wait`](05-osservabilita-scene-ready-wait.md) | P2 | Attese (diagnosi) | Un solo heartbeat per tre barrier distinte | CHIUSO |
| 06 | [Costo shader del blur e contesa CPU](06-blur-shader-e-contesa-cpu-embedding.md) | P2 | Sovra-elaborazione | `blur_px=28` full-frame + scanlines; `embedding_server` al 99% CPU | PARZIALE |
| 07 | [Parità slot PipelineGen/RenderingGen](07-pipelinegen-renderinggen-slot-parity.md) | P1 | GPU sottoutilizzata | PipelineGen `/ready` 3/3; RenderingGen `/health` 6 lane e 6 socket sane | APERTO — applicare 6/6 dopo Ep.04 e misurare il canary Ep.05 |

## Ordine di esecuzione consigliato

1. **04** — solo payload, zero codice, effetto immediato sul prossimo run
   (concurrency e `force_refresh`).
2. **01** — è il guadagno più grande (2×–3× sui render) ma richiede di leggere
   davvero la topologia live (socket/daemon) prima di toccare le lane.
3. **02** — elimina ~9 minuti di CPU per video; richiede la ricertificazione
   del contratto di assemblaggio, quindi va dopo 01 (che può cambiare il numero
   di render concorrenti e quindi la coda CPU).
4. **03** — da fare come decisione di prodotto/prima di scrivere codice: per
   questo payload il coalescing non risparmia nulla (vedi ticket).
5. **05** — piccola, ma va prima di qualunque altra ottimizzazione: senza
   heartbeat separati si continua a ottimizzare la fase sbagliata.
6. **06** — A/B separato, nessuna certezza di guadagno senza misura.

## Pareto dello spreco (solo ciò che è misurato)

| # | Spreco | Costo misurato | Ripetizione |
|---|---|---|---|
| 01 | Un render alla volta | `lane_wait 48,5 s` per clip + GPU al 19% | ogni clip |
| 02 | Re-encode canonico | `15,7 s` per clip da 46 s (proporzionale ai frame) | ogni clip |
| 03 | 65 scene visuali (ponte + corpo) | nessun duplicato reale: sono deliverable diversi; il coalescing non li riduce | per edit |
| 04 | `force_refresh` + concurrency 1 | cache fredda + generazione seriale (~5–7 min secondo la trascrizione) | ogni run |
| 06 | Shader blur full-frame | render a 22,7 fps (sotto real-time) | ogni clip con blur |

## Regola di chiusura

Un ticket si chiude solo con: fix committato **e** distribuito, comando di
verifica eseguito, prova allegata nel ticket (sha del commit + output). Un
criterio non raggiungibile resta non spuntato con il motivo scritto accanto —
come già prescrive `audit-lean-180-20261207/00-INDEX.md`.

## Nota sui numeri "live"

Tutti i valori di `/etc`, systemd, `nvidia-smi`, `journalctl` e i tempi per
clip provengono dalla trascrizione dei log del 2026-12-09 e **non** sono stati
ri-eseguiti in questo audit. I ticket che li usano indicano il comando per
ri-misurarli: la prima azione di ogni ticket è rifare quella misura, perché una
configurazione live può essere già cambiata.

## Esito dell'esecuzione 2026-12-09

Modifiche applicate (working tree, non ancora committate):

| Area | Modifica |
|---|---|
| Codice | `scene_ready_coordinator.go`: `waitObserver`/tre barrier, contatori render, ticker 25 s; durata sigillata **prima** del fan-out render |
| Codice | `runner_phase_script.go`: heartbeat `scene_ready_wait_phase` per barrier |
| Test | `scene_ready_wait_observer_test.go`, `scene_ready_duration_seal_test.go` (verdi) |
| RenderingGen | probe avcC gated in `canonical_encode.go` (hash NVENC misurato e stabile) |
| Payload | `…-v3` e `…-v4`: `force_refresh:false`, `concurrency:3`, `render_concurrency:4`, cartelle Drive nuove |
| Live | `chronon3d-b` + `socket_paths` (2) + `gpu_lanes:2` + `RENDERINGGEN_GPU_SLOTS=2` |

Risultato misurato: concorrenza render ≥2 (prima 1), lane_wait 0,1 ms per i job
ammessi, GPU 46% di picco, VRAM < 6 GB, nessun OOM. Restano aperti: GPU >50%,
lane_wait p50 <30% quando i job superano le lane, allowlist avcC (pacchetto
pronto e testato: [02-AVCC-RICERTIFICATION-PACKAGE.md](02-AVCC-RICERTIFICATION-PACKAGE.md);
resta la prova end-to-end sul Master) e A/B `effects`/`grid` (richiede render
overlay).

**Vedi anche:** [ticket 16 dell'incidente 2026-12-09](../incident-2026-12-09/16-run-bruciate-20261209-analisi-e-rimedi.md)
— analisi delle 17 run `script.generate` della sessione Saviano/Garlasco
(14 fallite, >3h20m sprecate) con il rimedio passo-passo dei difetti di
preflight, word-count, copertura visuale, concorrenza longform e tooling.
