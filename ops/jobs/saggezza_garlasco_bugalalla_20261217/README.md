# Batch saggezza_garlasco_bugalalla_20261217 — Bugalalla Crime, ultimi video Garlasco

## Ambito

- Canale **Bugalalla Crime** (`UCPc806nmf91jkptTvXFvpkg`): i **6 video Garlasco più recenti** (12–17/12/2026), 77 segmenti (50 interview, 13 hook, 14 micro), profilo copyright `zoom_percent:5, mirror:true, old_tv_audio:true`.
- Cartella Drive padre: `Clips/Saggezza/Garlasco Bugalalla` `1nWWcHiA2UKWwQJttjiJp3dWKAsjK1UNK` (figlia di `Clips/Saggezza` `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`); subfolder per video `20261217-clips-<vid>`.
- Trascritti: 6/6 ORIGINAL `it` (auto_caption), 544–1673 cue a video.

## Esiti

- **6/6 job `SUCCEEDED`** con delivery Drive completa e indicizzazione completa; verify canonico `output/verify-result.json` con scope `batch_subset`: **0 issue** (VERIFY=0).
- Nota: i video del canale avevano già asset `yt_<vid>_*` INDEXED da elaborazioni precedenti (es. 33 per `SEe2YzbubDQ`, 48 per `h8KXeCYZAZQ`); con scope `full_folder` l'inventario li segnala come 'segmenti inattesi' — sono storico, non problemi della batch. Scope `batch_subset` li tratta come `surrounding_assets`.

## Video

| video | data | durata | segmenti | job | subfolder Drive |
|---|---|---|---|---|---|
| `-7UEXYVauyo` | 20261217 | 36m59 | 12 | `job_1797536651800535972_7d8f5866` | `folder=1iyQsj1uobstcpO6cXRxUnPpcbWHgGCjA` |
| `DB45rwbWUGY` | 20261217 | 63m21 | 12 | `job_1797536653814297125_14b20c57` | `folder=1-CM1h8AZ_VrCtF_1nB5Yro-QnO6GQNS7` |
| `SEe2YzbubDQ` | 20261216 | 31m47 | 17 | `job_1797536659855288765_ca28c79e` | `folder=13actREP0_YnKtF9orWKekG-VA1Rlt8CZ` |
| `KY2REyCqGBI` | 20261215 | 72m39 | 12 | `job_1797536657841004540_c0b25470` | `folder=1pT0VpZ2qyZs_FOFkbTysVwOb5VVg-4ql` |
| `GNxDNM72Hk4` | 20261214 | 54m26 | 12 | `job_1797536655825490003_cd8d77c1` | `folder=1tM7pGO-IZzgIwrgZl-C2NDfXjzLnJDSl` |
| `h8KXeCYZAZQ` | 20261214 | 58m35 | 12 | `job_1797536661865929570_0a340279` | `folder=1nhO3kaQJStFWBELmHj8w8AxZ8fOi-2R9` |

## Comandi

```bash
./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py --job-dir ops/jobs/saggezza_garlasco_bugalalla_20261217 --fallback-audio --retry-failed
python3 ops/jobs/saggezza_garlasco_bugalalla_20261217/gen.py
python3 ops/jobs/saggezza_garlasco_bugalalla_20261217/build_payloads.py --allow-low-coverage --override-reason '...'
./scripts/with-velox-auth python3 ops/jobs/saggezza_garlasco_bugalalla_20261217/submit.py
./scripts/with-velox-auth python3 ops/jobs/saggezza_garlasco_bugalalla_20261217/wait_all.py  # o ops/tools/clips_wait.py --job-dir ...
./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/saggezza_garlasco_bugalalla_20261217 --sources ops/jobs/saggezza_garlasco_bugalalla_20261217/sources.json --drive --inventory-scope batch_subset
```

## Note

- Pesi salienti dedicati al caso Garlasco in `gen.py` (Sempio, Poggi, Stasi, Garofano, Lovati, Bruzzone, De Rensis, impronta, asciugatrice, depistaggio, intercettazioni, perquisizione, revisione, Le Iene, 13 agosto…).
- Copertura: override registrato per i payload con `COVERAGE_INSUFFICIENT` (durate 31–73 min, bucket da 10 minuti non applicabile).
- Nessun commit/push; nessun riavvio servizio (pid 2124, sha `964d26bf…`). `/tmp` al 100%: esecuzioni con `TMPDIR=/var/tmp`.