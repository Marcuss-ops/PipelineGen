# 01 — `player_client` forzato e ffmpeg 4.4.2: job clip impossibile su 4C6p1AY95yg

**Data:** 2026-12-10
**Priorità:** P1 (blocca l'estrazione di un intero video)
**Area:** `internal/platform/ytdlp`, `internal/platform/downloader`,
`config.yaml`, `scripts/systemd/pipelinegen.service.d/50-stock-toolchain.conf`
**Stato:** **CHIUSO** (fix + test + job live 28/28)

## Sintomo

`POST /api/clips/process` per `4C6p1AY95yg` chiudeva `FAILED` con 28/28
segmenti `video_processing_failed`:

```
ERROR: [youtube] 4C6p1AY95yg: Requested format is not available.
```

I retry passavano da `android_creator` → `web_embedded` → `mweb`, tutti senza
formati. In parallelo il taglio manuale di una sezione andava in
`ffmpeg exited with code -11` con `/usr/bin/ffmpeg` 4.4.2.

## Causa

1. Il downloader forzava sempre `--extractor-args youtube:player_client=...`.
   Per questo video i client forzati non espongono formati; la selezione
   automatica di yt-dlp trova `299+140`.
2. Il muxer di yt-dlp (`--download-sections`, HLS) va in SIGSEGV con ffmpeg
   4.4.2 e con il 7.0.2-static. Il build 8.1.4 completa il taglio.

## Fix

- Nuovo `youtube_player_client_primary` (`VELOX_YOUTUBE_PLAYER_CLIENT_PRIMARY`,
  default `android_creator`). Valore `default`/`auto` → nessun
  `--extractor-args`: yt-dlp sceglie il client.
- `config.yaml`: `youtube_player_client_primary: "default"`.
- Drop-in: `YTDLP_FFMPEG_PATH=.../bin/ffmpeg-nvenc/ffmpeg` (8.1.4).
- Test: `TestCommandBuilder_PrimaryPlayerClientAuto` (default storico resta
  `android_creator`; `default` omette l'override).

## Evidenza

- Job `job_1796894130984439807_fae7384a` → **SUCCEEDED**, stats
  `requested=28 processed=28 skipped=0 failed=0`; delivery
  `uploaded=28 indexed=28 failed=0`; 28 file in
  `Clips/Rap/Sauca Walka`; ricerca media 28 hit.
- Spot-check durate: 50 s, 95 s, 13 s, 17 s.
- `go test ./internal/platform/ytdlp/` e
  `go test ./internal/platform/downloader/` PASS.
- Nota: `go test ./internal/platform/config/` fallisce su due gate
  pre-esistenti e non correlati (`credential_file_gate_test`,
  `loopback_literals_gate_test`).

## Limite

Il valore `default` è globale per il deployment: tutte le estrazioni YouTube
usano la selezione automatica di yt-dlp. I fallback configurati restano
disponibili; per tornare al comportamento storico basta
`youtube_player_client_primary: "android_creator"`.
