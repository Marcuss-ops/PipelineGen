# 05 — Il servizio punta a un `ffmpeg` che la wrapper documenta come segfaultante

**Data:** 2026-12-10
**Priorità:** P2 (riprodotto SIGSEGV su un taglio di sezione; il run stock usa
la stessa macchina ma un formato diverso, quindi oggi non si rompe)
**Area:** environment del servizio (`FFMPEG_PATH`), `scripts/yt-dlp-pipeline:89-96`,
`internal/platform/downloader`
**Stato:** CHIUSO (2026-12-10, vedi §6)

---

## 1. Cosa è successo

L'ambiente del processo `pipelinegen` (PID 2040) contiene:

```text
FFMPEG_PATH=/usr/local/bin/ffmpeg
FFPROBE_PATH=/usr/local/bin/ffprobe
```

`/usr/local/bin/ffmpeg` è `ffmpeg version 7.0.2-static`. Lo stesso wrapper
`scripts/yt-dlp-pipeline` contiene il commento che lo dichiara inadatto:

```text
# In this deployment /usr/bin/ffmpeg is the stable distro build;
# /usr/local/bin/ffmpeg 7.0.2 segfaulted on YouTube HLS section cuts.
```

Riproduzione manuale con la configurazione del servizio:

```text
$ FFMPEG_PATH=/usr/local/bin/ffmpeg PIPELINEGEN_ALLOW_OLD_YTDLP=1 \
    scripts/yt-dlp-pipeline --download-sections '*10-14' -f 'bv*[height<=480]+ba' \
    -o /tmp/probe-dl.mp4 'https://www.youtube.com/watch?v=V4H6Qh-x25k'
[info] V4H6Qh-x25k: Downloading 1 format(s): 605+140-1
[info] V4H6Qh-x25k: Downloading 1 time ranges: 10.0-14.0
[download] Destination: probe-dl.mp4
ERROR: ffmpeg exited with code -11
```

`-11` è `SIGSEGV`. Con `FFMPEG_PATH=/usr/bin/ffmpeg` lo stesso comando non
segfaulta (fallisce più avanti con un 403 sulla sorgente, vedi §3).

## 2. Causa

La wrapper antepone la directory di `FFMPEG_PATH` al `PATH` solo se la variabile
è presente **nell'ambiente del chiamante**; il servizio la eredita da systemd e
la passa a ogni download. Il valore configurato contraddice il commento che
descrive il build stabile da usare (`/usr/bin/ffmpeg`).

## 3. Nota sul secondo errore

Con `/usr/bin/ffmpeg` il taglio di sezione arriva a `HTTP error 403 Forbidden`
sulla URL `videoplayback` audio. Non è lo stesso difetto: è il noto problema di
PO token/URL scaduto quando `ffmpeg` fetcha la sezione HLS al posto di
`yt-dlp`. Nel run stock il percorso usato è DASH (`f399`/`f137`), quindi non si
è manifestato; va tenuto presente se si cambia il selettore di formato.

## 4. Criterio di accettazione

1. `FFMPEG_PATH` del servizio (cutter) punta al build dichiarato stabile e
   `YTDLP_FFMPEG_PATH` (muxer di yt-dlp) a un build senza SIGSEGV; i valori
   sono gli stessi che la wrapper documenta.
2. Un test/check di preflight (`preflight-e2e.sh`) verifica che nessuno dei due
   consumer usi il build 7.0.2-static noto (rifiutato esplicitamente per
   `YTDLP_FFMPEG_PATH`, dove produce `-11`).
3. Il taglio di sezione via `yt-dlp --download-sections` non produce `-11` con
   la configurazione del servizio.

## 5. Evidenza

- `/proc/2040/environ` → `FFMPEG_PATH=/usr/local/bin/ffmpeg`.
- `ffmpeg -version` → `7.0.2-static`.
- Riproduzione sopra: `ffmpeg exited with code -11`.
- `scripts/yt-dlp-pipeline:92-95` (commento sul build segfaultante).

## 6. Chiusura (2026-12-10)

**Stato: FIXED con authority separata per consumer (prova live).**

Il vincolo non è "un solo ffmpeg", ma un build giusto per consumer:

| Consumer | Authority | Build | Vincolo |
|---|---|---|---|
| Cutter Go/Rust (gate di boot ≥5.0) | `FFMPEG_PATH` | `/usr/local/bin/ffmpeg` 7.0.2-static | bitstream certificato; non cambiare |
| Muxer di `yt-dlp` (`--download-sections`) | `YTDLP_FFMPEG_PATH` | `/usr/bin/ffmpeg` 4.4.2 | nessun SIGSEGV (`-11`) sulle sezioni HLS |

- Il primo tentativo (FFMPEG_PATH globale → `/usr/bin/ffmpeg`) è stato
  respinto dal gate di boot (`4.4.2 < 5.0`) e, con
  `bin/ffmpeg-nvenc/ffmpeg` (8.1.4), il taglio stock ha fallito la
  validazione canonica H.264: il cutter Go/Rust è certificato sul build
  7.0.2 e non va cambiato.
- Split definitivo: `FFMPEG_PATH=/usr/local/bin/ffmpeg` resta il build del
  cutter; il nuovo `YTDLP_FFMPEG_PATH=bin/ffmpeg-nvenc/ffmpeg` (8.1.4) è il
  build che la wrapper antepone al PATH di yt-dlp (il consumer che segfaultava
  sulle sezioni HLS: anche il 4.4.2 di `/usr/bin` va in SIGSEGV su
  `4C6p1AY95yg`, vedi incident-2026-12-10/01). Drop-in versionato:
  `scripts/systemd/pipelinegen.service.d/50-stock-toolchain.conf`.
- `preflight-e2e.sh` rifiuta il 7.0.2-static solo per
  `YTDLP_FFMPEG_PATH`, non per il cutter.
- Prova live: con `YTDLP_FFMPEG_PATH=bin/ffmpeg-nvenc/ffmpeg` il taglio
  `--download-sections '*10-14'` chiude `RC=0` (nessun `-11`); un job stock
  completo con il cutter su 7.0.2 chiude `SUCCEEDED`.
