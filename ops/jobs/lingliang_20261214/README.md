# Ling Liang — clip extraction 2026-12-14

Destinazione: `Clip/Crime/LingLiang` (`1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR`), piatta.
Endpoint: `POST /api/clips/process` (job `youtube_clip.extract`).

| Video | Job | Segmenti | Esito |
|---|---|---|---|
| `Ze2BUew3bH4` | `job_1797232442465404530_a2650bca` | 14 | SUCCEEDED |
| `FVopVXj7ZNw` | `job_1797232442493727268_dc0d9384` | 11 | SUCCEEDED (10 asset: hook 2 e micro 3 condividono la finestra 01:51-02:03) |
| `PSSEGppab7o` | `job_1797232442512894731_2aac3749` | 11 | SUCCEEDED |
| `Ed7oBaMNu2w` | `job_1797232442533918374_195e84c6` | 24 | SUCCEEDED |

Totale: 60 segmenti, 59 asset unici, 60 file (~353 MB) nella cartella. Delivery
`terminal: true` su tutti e 4 i job (Drive + indice chiusi).

Rigenerare i payload:

```bash
python3 ops/jobs/lingliang_20261214/build_payloads.py
bin/payloadlint -dir ops/jobs/lingliang_20261214
```

`payload.FVopVXj7ZNw.json` contiene due segmenti con la stessa finestra
(`00:01:51`-`00:02:03`, Hook 2 e MicroClip 3): l'ID clip è deterministico, quindi
Drive ha due file con lo stesso nome di asset e suffisso slug diverso.
