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

1. `FFMPEG_PATH` del servizio punta al build dichiarato stabile (`/usr/bin/ffmpeg`)
   oppure a `bin/ffmpeg-nvenc/ffmpeg`, e il valore è lo stesso che la wrapper
   documenta.
2. Un test/check di preflight (`preflight-e2e.sh`) verifica che
   `$FFMPEG_PATH -version` non sia il build 7.0.2-static noto.
3. Il taglio di sezione via `yt-dlp --download-sections` non produce `-11` con
   la configurazione del servizio.

## 5. Evidenza

- `/proc/2040/environ` → `FFMPEG_PATH=/usr/local/bin/ffmpeg`.
- `ffmpeg -version` → `7.0.2-static`.
- Riproduzione sopra: `ffmpeg exited with code -11`.
- `scripts/yt-dlp-pipeline:92-95` (commento sul build segfaultante).

## 6. Chiusura

Il drop-in ora pinna `bin/ffmpeg-nvenc/ffmpeg` (8.1.4), l'unico build che
soddisfa entrambi i vincoli:

| Binario | Versione | Gate ≥5.0 | Section cut |
|---|---|---|---|
| `/usr/bin/ffmpeg` | 4.4.2 | rifiutato | stabile |
| `/usr/local/bin/ffmpeg` | 7.0.2-static | ok | SIGSEGV (-11) |
| `bin/ffmpeg-nvenc/ffmpeg` | 8.1.4 | ok | ok |

1. **Config**: il drop-in installato
   (`/etc/systemd/system/pipelinegen.service.d/50-stock-toolchain.conf`) e la
   sua fonte versionata `ops/systemd/50-stock-toolchain.conf` puntano a
   `bin/ffmpeg-nvenc/ffmpeg` + `bin/ffmpeg-nvenc/ffprobe`. Il servizio
   (`systemctl is-active pipelinegen`) è `active` e `/ready` risponde 200.
2. **Preflight**: `scripts/preflight-e2e.sh::check_ffmpeg` rifiuta
   esplicitamente `7.0.2-static` con messaggio dedicato.
3. **Live**: lo stesso comando del §1 con la configurazione del servizio
   produce un file da 4,00 s senza `-11`:

```text
$ FFMPEG_PATH=$PWD/bin/ffmpeg-nvenc/ffmpeg PIPELINEGEN_ALLOW_OLD_YTDLP=1 \
    scripts/yt-dlp-pipeline --download-sections '*10-14' \
    -f 'bv*[height<=480]+ba' -o /tmp/probe-dl.mp4 \
    'https://www.youtube.com/watch?v=V4H6Qh-x25k'
...
frame=  200 fps=0.0 q=-1.0 Lsize=     512KiB time=00:00:04.00 ...
[download] 100% of  512.18KiB in 00:00:01
exit=0
```

Il 403 descritto al §3 non si è presentato: il percorso DASH del run stock non
passa dal fetch HLS che lo produce.
