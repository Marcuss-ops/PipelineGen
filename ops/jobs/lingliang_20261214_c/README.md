# Ling Liang — clip extraction batch 3 (2026-12-14)

Destinazione: `Clip/Crime/LingLiang` (`1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR`), piatta.
Endpoint: `POST /api/clips/process` (job `youtube_clip.extract`).

| Video | Job | Segmenti | Esito |
|---|---|---|---|
| `DVZfTnNtLis` | `job_1797233313583954117_127702e5` | 20 | SUCCEEDED |

20 segmenti, 20 asset, 20 file. Nessuna finestra duplicata. Delivery
`terminal: true` (Drive 20/20, indice 20/20). Cartella dopo questo batch:
127 file, ~667 MB.

Rigenerare il payload:

```bash
python3 ops/jobs/lingliang_20261214_c/build_payloads.py
bin/payloadlint -dir ops/jobs/lingliang_20261214_c
```
