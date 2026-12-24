# Wave RP — Tempo di render dei longform (render localizzato CPU) · 2026-12-24

**Stato:** 1 ticket P0 (RP-01), fix di concorrenza applicato ai builder; NVENC da provare.
**Area:** `ops/jobs/*/build_payloads.py`, `config.yaml` (`video.codec`), renderer locale
(`localized_render`), `internal/capabilities/scripts/finaljob`.

## Diagnosi in una riga

Un longform di 24 minuti di narrazione impiega **45 minuti di wall**, e **44 di quei 45**
sono `localized_render`: 49 clip renderizzate da ffmpeg con encoder **software libx264**
e solo **2 render in parallelo** (`render_concurrency=2`), su una macchina con 24 vCPU e
una RTX A4000 ferma al ~40%.

## Evidenza (job `job_1798128186628371962_bacfaaf4`, ep01 geopolitica)

| Fase | Tempo | Quota |
|---|---:|---:|
| `localized_render` | 2.649,4 s | 97,9% |
| `voiceover` (TTS) | 31,5 s | 1,2% |
| `post_writer_finalize` | 10,9 s | 0,4% |
| `remote_final_job` (assemblaggio) | 9,3 s | 0,3% |
| `script` / `translation` / `persistence` | < 1 s | — |
| **wall totale** | **2.706,6 s (45,1 min)** | 100% |

- Render units: 49 (4 intro + 45 post). `2649,4 / 49 = 54 s` di wall per clip; con
  `render_concurrency=2` significa **~108 s di lane per clip**.
- Config effettiva al boot del server: `encoder: libx264, preset: veryfast, crf: 23,
  1920x1080@24` (`/tmp/pipelinegen_server.log`, `registerClipRender`).
- `config.yaml`: `video.codec: "libx264"`, `encoder_threads: 4`; il commento dice
  esplicitamente *"GPU-required clip encoding: … Use libx264 explicitly when CPU
  encoding is desired"*; `config.production.example.yaml` usa `h264_nvenc`.
- `config.yaml` prevede fino a 6 lane: `overlay_render_concurrency: 6` e
  "6 lanes x 4 threads = 24".
- GPU: RTX A4000 16 GB, utilizzo 40% durante render (mem 10,9/16,3 GB).

### Benchmark encoder (clip reale 1920x1080@24, 35 s, solo encoding)

| Encoder | Wall | Rapporto |
|---|---:|---:|
| `libx264 -preset veryfast -crf 23 -threads 4` | 9,23 s | 1,0× |
| `h264_nvenc -preset p4 -rc vbr -cq 23` (ffmpeg `bin/ffmpeg-nvenc`) | 3,50 s | **2,6×** |

L'encoding non è l'unico costo di `localized_render`: per clip c'è decodifica, resize
al 92%, sfondo sfocato (blur 16 px su 1080p), burn dei sottotitoli (libass) e audio.
Stima realistica del guadagno NVENC sul totale render: **~30-40%**, non 2,6×.

## Soluzione in due passi

1. **Concorrenza (fatto, non ancora misurato live)** — `render_concurrency` da 2 a 6 nei
   builder (`ops/jobs/geopolitica_10ep_20261224/build_payloads.py`,
   `ops/jobs/wack100_5ep_20261224/build_payloads.py`) + payload rigenerati. Atteso
   ~3× sul render (45 → ~15 min).
2. **NVENC (da provare)** — `video.codec: "h264_nvenc"` in `config.yaml`, restart, render
   di una clip di misura. `bin/ffmpeg-nvenc/ffmpeg` supporta `h264_nvenc`; il fallimento
   runtime NVENC è terminale per policy, quindi il cambio va fatto con una prova e
   revert immediato se la quality/certificazione cambia.

## Mappa

| ID | Problema | Priorità | File | Stato |
|---|---|---|---|---|
| [RP-01](RP-01-render-localizzato-cpu-nvenc-concurrency.md) | 45 min per longform: `localized_render` al 97,9%, libx264 CPU, 2 lane | P0 | payload builder + `config.yaml` | APERTO (passo 1 applicato) |

## Prossimi passi
- Misurare un episodio con `render_concurrency=6` (ep02 geopolitica in coda) e
  confrontare minuti/clip.
- Se il guadagno atteso c'è, provare `h264_nvenc` su un canary e decidere.
