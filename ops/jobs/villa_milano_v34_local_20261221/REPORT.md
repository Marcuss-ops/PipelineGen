# Villa Milano 01 — finale v34 1.1x (recupero e assembly locale)

- **Job locale origine**: `job_1797867807424997105_350cf54b` (`run_7e6f20c9-42f6-41f5-b9dc-b1dd54b4fbfa`)
- **Job remoto cancellato**: `job_84ddce54e7a699d1` (`CANCELLED` su Master 51 alle `2026-12-21T16:30:47Z`)
- **Esito**: assemblato in locale sul Producer 77 da byte già certificati in `docker-objectstore-1` e caricato su Google Drive come **unico MP4 finale**.

## Verifiche di integrità

- **Asset nell'ObjectStore**: `287/287` HTTP 200 (`286` video + `1` audio finale).
- **Frammenti video scaricati**: `286/286`, `467,113,052` byte (`445.5 MiB`), `sha_bad=0`, `size_bad=0` rispetto a `segment_prep.windows[segment-0000..0285]`.
- **Uniformità stream (`ffprobe`)**: `286/286` `h264 High 1920x1080 yuv420p 24/1`, `time_base=1/90000`, `0` tracce audio interne.
- **Audio finale**: `aac LC 48000 Hz stereo`, `37,554,837` byte, `2278.840s`.
- **Mux**: `ffmpeg -f concat -safe 0 -c copy -movflags +faststart` in `12s` (`278x`), zero re-encode.
- **Video finale**:
  - `Villa_Milano_01_finale_v34_1.1x_2026-12-21.mp4`
  - Dimensione: `504,957,422` byte (`482 MiB`)
  - Frame totali: `54,693` (`2278.875s` video vs `2278.840s` audio, delta `35 ms`)
  - Decode test (`0–30s`, `1140–1170s`, `2250–2279s`): zero errori
  - PTS monotonicity (`9.5s–10.1s`): passo esatto `1/24s`
  - SHA-256: `ea5dc351fcba92466b005490ca4c6ef05c72890471e893f85fae603e84a29e03`
  - MD5: `295ab48059a610199db30cee4730db21`

## Consegna Google Drive

- **Cartella padre**: `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`
- **Sottocartella creata**: `Villa Milano 01 - finale v34 1.1x - 2026-12-21` (`103yGCSkkoawE3DMx-qnZEw6SUesQeUwj`)
  - https://drive.google.com/drive/folders/103yGCSkkoawE3DMx-qnZEw6SUesQeUwj
- **Unico file caricato**: `Villa_Milano_01_finale_v34_1.1x_2026-12-21.mp4` (`1LBxQ4BUvTaTuyXYgh_v1ca7sLSLa6Ljj`)
  - https://drive.google.com/file/d/1LBxQ4BUvTaTuyXYgh_v1ca7sLSLa6Ljj/view?usp=drivesdk
  - Verifica Drive: `size=504957422` (match esatto), `md5Checksum=295ab48059a610199db30cee4730db21` (match esatto).
- **Script uploader**: `upload_final_mp4.go` (in questa cartella).
