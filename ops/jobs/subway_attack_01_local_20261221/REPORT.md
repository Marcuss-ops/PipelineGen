# Subway Attack 01 — Jacky Liang v16 (assembly locale e consegna Drive)

- **Job locale origine**: `job_1797871913392702501_549d5538`
- **Job remoto associato**: `job_3c0bb74541229036` (ancora `RUNNING` su Master 51 dopo 180s senza consegna al momento dell'upload locale)
- **Payload pulito**: `ops/jobs/batch_20261219/payloads-clean-20261221/subway-attack-01-jacky-liang-v16.generate.json`

## Correzioni al payload rispetto a `payloads-clean-20261220/`

- Aggiunto `epilogo-finale` in `media_plan.post_segments` (15 clip uniche certificate dello stesso episodio, `401s`).
- Corretta lingua da `en` a `it` sia su `item.language`/`output.languages` sia su `audio.voiceover_languages` (il testo era in italiano), e `tts_rate` da `-25%` a `1.0x`.
- Rimossi blocchi in inglese ripetuti 5 volte dentro `epilogo-finale` (`1346 → 495` parole pulite).

## Verifiche di integrità

- **Asset video**: `108/108` `h264 High 1920x1080 yuv420p 24/1`, `time_base=1/90000`, `0` tracce audio interne, `sha_bad=0`, `true_mismatches=0` (11 clip cached con tag container `derived` `+92` byte).
- **Audio finale**: `aac LC 48000 Hz stereo`, `17,429,483` byte, `sha_ok=True`, `2347.958000s`.
- **Video finale**:
  - `Subway_Attack_01_Jacky_Liang_v16_2026-12-21.mp4`
  - Dimensione: `496,018,242` byte (`473 MiB`)
  - Frame: `56,351` (`2347.958333s` video vs `2347.958000s` audio, **delta `0,33 ms`**)
  - Decode test (`0s`, `1100s`, `2320s`): zero errori
  - MD5: `ab5b5eb1525f3c0f6d1d79cb93124512`
  - SHA-256: `33e632c336620b968640c721d63e8ffe077d8912bd33cd92261b98b6ab0844f1`

## Consegna Google Drive

- **Sottocartella**: `Subway Attack 01 - Jacky Liang v16 - 2026-12-21` (`17lg69f2NfwmcqZhOf6HO_sYzgdUrgp2R`)
  - https://drive.google.com/drive/folders/17lg69f2NfwmcqZhOf6HO_sYzgdUrgp2R
- **Unico file caricato**: `Subway_Attack_01_Jacky_Liang_v16_2026-12-21.mp4` (`1j5u28ra6ppF8FnjZ_FgGJB2Sy-C9Tv7f`)
  - https://drive.google.com/file/d/1j5u28ra6ppF8FnjZ_FgGJB2Sy-C9Tv7f/view?usp=drivesdk
  - Verifica Drive: `size=496018242` (match esatto), `md5Checksum=ab5b5eb1525f3c0f6d1d79cb93124512` (match esatto).
