# Fury vs Joshua — analyst clips (2026-12-14)

Destinazione: `Clip/Boxe/Tyson Fury/TysonFuryAj` (`1Vyr9l8m8CZYPsV9FR8GQK3HP3UWRVAiy`), piatta.
Endpoint: `POST /api/clips/process` (job `youtube_clip.extract`).

Fonte del piano: `plan.analysts.json` (analisti con >= 25k iscritti, ultimo match
Fury vs Joshua del 12/12/2026, Cardiff, vittoria di Joshua per majority decision).

| Video | Canale | Job | Segmenti | Esito |
|---|---|---|---|---|
| `_H2bpSPDFsI` | Froch On Fighting (227k) | `job_1797234735356260550_bb53bf5d` | 18 | SUCCEEDED |
| `ENQsFnmvzXE` | talkSPORT Boxing (326k) | `job_1797234735381013460_ac708e7b` | 18 | SUCCEEDED |
| `RQfDoAyp4a8` | Boxing Life (198k) | `job_1797234735406557446_138aca3e` | 19 | SUCCEEDED |

Totale: 55 segmenti, 55 asset, 55 file. Nessuna finestra duplicata dentro i
payload. Delivery `terminal: true` su tutti e 3 i job (Drive e indice allineati).

Cartella dopo il batch: 115 file (60 preesistenti + 55 nuovi), ~878 MB.

Rigenerare i payload dal piano:

```bash
python3 ops/jobs/tysonfuryaj_fulldec_20261214/build_payloads.py
bin/payloadlint -dir ops/jobs/tysonfuryaj_fulldec_20261214
```

Nota: `scripts/validate-clips-destination.sh` risponde
`DESTINATION_OUTSIDE_CANONICAL_ROOT` perche' confronta con il root `Rap`
(`1Csce...`) invece del root `Clips` (`1t_Szw...`). La catena reale e'
`TysonFuryAj < Tyson Fury < Boxe < Clips`, quindi la destinazione e' corretta.
