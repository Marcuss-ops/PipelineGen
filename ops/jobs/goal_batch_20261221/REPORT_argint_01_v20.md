# Argint 01 — Ricostruzione Indagine v20 (audio completo + sottotitoli bruciati)

- **Job locale origine**: `job_1797882439018818885_f8dabaaa`
- **Job remoto associato**: `job_e8bc444e0b9203bc` (`RUNNING` su Master 51 al momento della consegna locale, senza MP4 consegnato)
- **Payload**: `ops/jobs/batch_20261219/payloads-clean-20261221/argint-01-ricostruzione-indagine-v20.generate.json`

## Verifiche di integrità

- **Frammenti video**: `228/228`, `sha_bad=0`, `h264 1920x1080 24/1`.
- **Audio finale**: `39,851,125` byte, `132,132` bps, `2412.791s`, **`silencedetect`: 0 intervalli / `0.00s` di silenzio**.
- **MP4 finale**: `Argint_01_Ricostruzione_Indagine_v20_2026-12-21.mp4`
  - Dimensione: `745,228,917` byte (`710.7 MiB`)
  - Frame: `57,907` (`2412.791667s` video vs `2412.791000s` audio, **delta `0.67 ms`**)
  - `silencedetect` sull'MP4 finale: **`0` intervalli**
  - Decode test (`0s`, `1200s`, `2380s`): `OK`
  - Sottotitoli bruciati: **verificati visivamente** su frame `15s` e `120s` (`inter_bold`, box `#7C2D12`)
  - MD5: `13b04b89d4f4586516a9f2731b26cef3`
  - SHA-256: `3038019981b1345b1771631bcfe4947a61371dbca9bf97e5ed2304064bfe7a19`

## Consegna Google Drive

- **Sottocartella**: `Argint 01 - Ricostruzione Indagine v20 - 2026-12-21` (`1hEKtG2gk6HcUSly-8buWMbORF3yDmFj4`)
  - https://drive.google.com/drive/folders/1hEKtG2gk6HcUSly-8buWMbORF3yDmFj4
- **Unico file caricato**: `Argint_01_Ricostruzione_Indagine_v20_2026-12-21.mp4` (`1VJKgJS83mrQU489THppiiguH-aOWzbpn`)
  - https://drive.google.com/file/d/1VJKgJS83mrQU489THppiiguH-aOWzbpn/view?usp=drivesdk
  - Verifica Drive: `size=745228917` (match esatto), `md5Checksum=13b04b89d4f4586516a9f2731b26cef3` (match esatto).
