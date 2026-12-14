# Ling Liang — clip extraction batch 2 (2026-12-14)

Destinazione: `Clip/Crime/LingLiang` (`1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR`), piatta.
Endpoint: `POST /api/clips/process` (job `youtube_clip.extract`).

| Video | Job | Segmenti | Esito |
|---|---|---|---|
| `FvKQIMLX_Fg` | `job_1797232884889015123_a965eb62` | 27 | SUCCEEDED |
| `6MmR_cxZFUM` | `job_1797232884907421867_27114687` | 10 | SUCCEEDED (9 asset: Hook 3 e MicroClip 2 condividono 01:40-01:50) |
| `xVHjV3YFEPs` | `job_1797232884932930259_be0b1a43` | 10 | SUCCEEDED |

Totale batch: 47 segmenti, 46 asset unici, 47 file. Delivery `terminal: true` su
tutti e 3 i job. Cartella dopo il batch: 107 file, ~592 MB.

Rigenerare i payload:

```bash
python3 ops/jobs/lingliang_20261214_b/build_payloads.py
bin/payloadlint -dir ops/jobs/lingliang_20261214_b
```
