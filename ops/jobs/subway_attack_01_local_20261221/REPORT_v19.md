# Subway Attack 01 — Jacky Liang v19 (audio completo verificato, consegna Drive)

- **Job locale origine**: `job_1797879669561824063_ba0f4d69` (`run_1797879670303291867_243bdaba0103`)
- **Job remoto associato**: `job_b55a26352975048e` (`RUNNING` su Master 51 al momento della consegna locale, senza MP4 consegnato)
- **Payload**: `ops/jobs/batch_20261219/payloads-clean-20261221/subway-attack-01-jacky-liang-v19.generate.json`
- **Sostituisce**: `Subway Attack 01 - Jacky Liang v16` (`1j5u28ra6ppF8FnjZ_FgGJB2Sy-C9Tv7f`, affetto da 22,8 min di silenzio a causa del bug `[asilence]`-last in `BrainRust/pipelinegen-muscles`, corretto e reinstallato il 2026-12-21).

## Verifiche di integrità

- **Asset preparati**: `108/108` (`107` video + `1` `final_audio`).
- **Frammenti video**: `107/107`, `378,152,124` byte, `sha_bad=0`, `h264 High 1920x1080 yuv420p 24/1`, `time_base=1/90000`, `0` tracce audio interne.
- **Audio finale**: `pipelinegen-final-audio-6e69b8791ef964216188ca2e0e6d1b763194e3d4e6dce338a1df14db8e8a4b64-146178282.m4a`
  - Dimensione: `38,195,307` byte (`132,223` bps)
  - SHA-256: `f7d44162ccc9d0adff765a1a01b104feeaebd83b273e0e38a223f4baa8592a1a` (match esatto con manifest `index=107`)
  - `silencedetect=noise=-50dB:d=2`: **`0` intervalli / `0.00s` di silenzio**
  - `volumedetect` (14 campioni da `0s` a `2280s`): `mean_volume` tra `-30.8 dB` e `-16.1 dB`
- **MP4 finale muxato**:
  - `Subway_Attack_01_Jacky_Liang_v19_2026-12-21.mp4`
  - Dimensione: `416,801,670` byte (`397.5 MiB`)
  - Video: `55,463` frame, `2310.958333s` vs Audio `2310.958000s` (**delta `0.33 ms`**)
  - `silencedetect` sull'MP4 finale: **`0` intervalli**
  - Decode test (`0–25s`, `1100–1125s`, `2285–2311s`): `OK`
  - MD5: `d6ec616687bffd708984b53b6212f2c8`
  - SHA-256: `c1bead880df81d4aca8ffb9665003e863e20e47dcfc0f0b0459ed539b1f0b785`

## Consegna Google Drive

- **Cartella padre**: `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`
- **Sottocartella**: `Subway Attack 01 - Jacky Liang v19 - 2026-12-21` (`12xvzRYXeX9xyGmbFbdpMb-_qWVow-Igc`)
  - https://drive.google.com/drive/folders/12xvzRYXeX9xyGmbFbdpMb-_qWVow-Igc
- **Unico file caricato**: `Subway_Attack_01_Jacky_Liang_v19_2026-12-21.mp4` (`1w_hQdnoUCph-ShOoyh_ktn3io-wgcA2p`)
  - https://drive.google.com/file/d/1w_hQdnoUCph-ShOoyh_ktn3io-wgcA2p/view?usp=drivesdk
  - Verifica Drive: `size=416801670` (match esatto), `md5Checksum=d6ec616687bffd708984b53b6212f2c8` (match esatto).
