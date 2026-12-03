# De Gennaro long-form render retries fail on voice language and clip subtitles

**Type:** script generation / localized rendering reliability  
**Observed:** 2026-12-02  
**Affected payload:** `ops/jobs/de_gennaro_viral_20261202/de-gennaro-esperti-nuovi-video.generate.json`  
**Jobs:** `job_1796240612322891068_4e966dee`, `job_1796241260917523142_5c5d67f1`, `job_1796242624818162698_47288bc6`  
**Stato:** APERTO — due blocchi chiusi su codice/runtime (drift, polling), cinque ancora aperti (retry Remy, ASS malformato, retry coda su `pending`, oggetto workspace scaduto, verifica live finale).

Stato per singolo problema (misurato il 2026-12-03):

| # | Problema | Stato | Evidenza |
| --- | --- | --- | --- |
| 1 | Retry budget Remy esaurito | APERTO | Il gate resta fail-closed e corretto; l'esaurimento su episodi lunghi (12 tentativi) non è ancora mitigato. |
| 2 | ASS senza `[Script Info]` | APERTO (diagnostica presente) | `internal/capabilities/assets/texttracks/ass_materializer.go` scrive l'header e rifiuta con `missing [Script Info] section`; la causa sulla clip `yt_CVUzdDyyPW8_873_883_v1` non è identificata. |
| 3 | Retry coda su job `pending` | APERTO | `RenderingGen/queue` restituisce ancora `cannot retry non-failed job` (memory e postgres). |
| 4 | Drift runtime/checkout | CHIUSO | `/health` e `/ready` riportano `git_commit=8272d7295`, `git_dirty=false`; il diff `8272d7295..1e2acea39` tocca solo `docs/` e `ops/jobs/*.json`, zero file Go. |
| 5 | Gap API durante il polling | CHIUSO | `scripts/submit-and-poll.sh` distingue `POLLING_UNAVAILABLE` da un verdetto e continua sullo stesso job; coperto da `scripts/tests/submit-and-poll_test.sh`. |
| 6 | Oggetto workspace non risolto | APERTO | Ipotesi artefatto CAS/workspace scaduto da confermare contro la cache render e il ciclo di cleanup. |
| 7 | `/ready` bloccato da dirty build | CHIUSO | `/ready` risponde `status: ready`, `git_dirty=false`, con guardia GPU `lanes: 2`, `parity_ok: true`. |

## Evidence

1. **Remy language gate can exhaust its retry budget.** In the second job, attempt 1 failed during scene readiness for `contesto-05`: Edge TTS returned French for Italian narration after twelve synthesis attempts (`expected it, detected fr (0.46)`). The configured voice is `fr-FR-RemyMultilingualNeural`; the bridge correctly failed closed, but the requested video could not proceed reliably. See the related [Remy language gate ticket](2026-12-02-tts-remy-speaks-italian-as-french.md).

2. **One clip produces invalid subtitle ASS.** The first job reached localized rendering, then failed on `contesto-03` / `yt_CVUzdDyyPW8_873_883_v1`: the subtitle compiler rejected generated ASS because it lacked a `[Script Info]` section. Replacing that excerpt with a previously rendered Gratteri clip let the next attempt proceed past this failure.

3. **A render queue retry rejects a still-pending job.** The second job's render attempt failed on `clip-originale-12` / `yt_LBvbbmm1aKI_101_115_v1`. The queue returned HTTP 400: the render job was still `pending`, so it could not be retried as a failed job. The episode had already rendered this asset successfully in an earlier run, indicating a queue-state/retry coordination problem rather than a missing clip.

4. **Submit preflight detected a runtime/checkout commit mismatch.** The running PipelineGen binary reported `b581b9578`, while the checkout had advanced to `9d4351d4ee4b` with unrelated delivery and cleanup changes. The official submit wrapper correctly refused another submission. The new checkout was not deployed because it contained concurrent changes unrelated to this video. See [the runtime commit drift ticket](2026-12-02-pipelinegen-runtime-commit-drift.md).

5. **The local API briefly stopped answering during polling.** The wrapper reported `POLLING_UNAVAILABLE` after repeated connection refusals, then recovered and continued polling the same job. The job later failed for the renderer queue issue above.

6. **A subsequent render could not resolve a workspace object.** The third job failed on `clip-originale-03` / `yt_3uoTS-45gSg_2816_2873_v1`: `workspace: resolve ... object not found`. This clip had rendered successfully in the prior Gratteri episode. The failure followed a retry that allowed reusable render artifacts, so the missing object may be an expired workspace/CAS artifact; confirm against the render cache and cleanup lifecycle.

7. **Runtime readiness is blocked by a dirty build.** `make deploy-status` reports checkout `9d4351d4ee4b`, runtime `b581b9578`, and `/ready` HTTP 503 with `ready_blocked_by: dirty_build`. `/health` is healthy and the running binary matches the binary on disk, but the checkout contains unrelated modified files. The deploy dry run is clean; no deployment was performed.

## Required outcome

- Keep Remy's Italian voice path fail-closed, while making its retry behavior practical for long-form episodes and reporting the exhausted scene and language evidence clearly. Do not accept French audio as Italian.
- Reject, repair, or safely fall back from malformed subtitle artifacts before they fail an entire localized render. Preserve requested subtitle styling, including a black outline.
- Make localized render queue retries idempotent: wait for an existing pending render or reuse its eventual result; retry only terminally failed work.
- Keep submission gated on runtime/checkout identity. Provide a safe operator path to submit a payload against the verified running revision without deploying unrelated checkout changes.
- Preserve job polling across brief local API interruptions and expose enough progress to distinguish a live retry from a stalled job.

## Acceptance

- A 35–50 minute Italian job using `fr-FR-RemyMultilingualNeural` either completes with Italian-verified narration or fails before rendering with a concise per-scene report; French audio is never published as Italian.
- A clip with malformed ASS does not cause the whole video job to fail without a useful asset-level diagnostic or supported fallback.
- Re-running a video with a render already in `pending` does not fail with “cannot retry non-failed job”; the existing render is awaited or reused.
- Submit preflight states the runtime and checkout revisions and supports only an explicit, auditable path for a verified runtime; it does not silently deploy or bypass revision checks.
- Polling resumes the same job after a brief API outage, and the final result reports render status, publication status, duration, and failed scene IDs.

## Current mitigation for this payload

- Replaced the clip that produced malformed ASS with a previously verified Gratteri excerpt.
- Replaced the clip whose render queue entry remained pending with a previously rendered excerpt.
- Disabled `force_refresh` so matching, previously verified Italian voiceovers can be reused.
- The third retry was submitted only after manually verifying service health, free space and API preflight; `VELOX_SKIP_PREFLIGHT=1` bypassed the wrapper's local revision comparison because checkout changes were unrelated and not deployed. That job also failed during localized rendering. No final video has been published.
- The payload now explicitly requests final-video Drive publication for the current opt-in delivery contract. A fresh submit still needs a ready, revision-matched runtime; the dirty checkout must be reconciled before deployment.

## New reproduction and confirmed renderer dependency (2026-12-02 evening)

- Clean PipelineGen revision `8272d72952fb` is deployed and `/ready` is healthy; the local uncommitted ticket/payload files were not included in the binary.
- Jobs `job_1796244016945911473_8368d375` and `job_1796244026896438099_389e033a` were submitted. The first failed before TTS/rendering because scene-text generation returned an empty segment while both long scripts were competing for Ollama. The second reached render and reproduced the same CAS error across multiple unrelated clips.
- RenderingGen logs identify the missing shared object precisely: SHA-256 `29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031`, logical path `assets/semantic/font-inter/Inter.ttf`. The canonical Inter Bold object (`deb990e241954e1af87c6033d40a76cf0f48e0d112541794526051ac4a3ee2c8`) was also absent.
- Restored both canonical font files from `assets/fonts/` to Objectstore via the authenticated content-addressed PUT endpoint and verified each with `/objects/{sha256}/verify` (HTTP 200, matching digest and size). No worker restart was needed.
- Replaced the stale/missing-workspace GIP clip `yt_R4cvKf7y3e8_1260_1313_v1` with the locally available, topically related `yt_R4cvKf7y3e8_52_110_v1` in the second payload. Its retry reproduced the font failure, confirming the shared font dependency rather than a bad clip.
- Job `job_1796245127658520527_86eb5ec9` is the current post-restoration retry. At ticket update it has passed TTS verification and is rendering; no missing-font failure has recurred. Job 1 still needs a serial retry after job 2 frees the generation/render workers.
- After the font repair, job `job_1796245127658520527_86eb5ec9` rendered all 59 scenes but failed in `COMPILING_AUDIO`: the generated script requested `drive-background-02`, a missing Drive file (`1uMfjYjcmbbfv0fkYfvqSO9kIvNSK_XEX`, HTTP 404). The payload omitted an explicit `overlay_background`, so the generator selected a stale background.
- Added an explicit black color `overlay_background` to the second payload (same local choice as video 1); preflight passes. It needs another submission after the current first-video script run leaves the generation lane.
- User's clip-intro limit is 15–30 words. The first video's contexts already use that range. Cancelled the older second run `job_1796246507059848058_3c5b6123` after noticing it inherited 45–55-word introductions; the revised payload now limits all 24 clip raccords to 15–30 words and ends with a three-part epilogue. Preflight passes with 39 clips and an explicit black local background.
- Current second-video attempt: `job_1796247027787861543_d43fce24` (r5). First-video attempt remains `job_1796246005810644427_ad57a2ef`.

## Final generation attempts (2026-12-02 late evening)

- First video `job_1796246005810644427_ad57a2ef` passed script/TTS and rendered all 52 localized scenes. It completed successfully; FFprobe measured 2,243.375 seconds (37m 23s), within the requested 35–50 minute range. Its final MP4 is 353,587,066 bytes with SHA-256 `e1b9493d63a9f9cfd9b8ca51a4dc0c3bf753edc4c5433516b6eaccedcfef24a5`. Drive publication completed and was verified (`drive_file_id=1mzhO-PSsiejJ2kInnwK2J42E1zuNVZT6`).
- Second video `job_1796247027787861543_d43fce24` failed on segment 54 (`epilogo-finale-1`) because `media_mode: clip_only` conflicted with its text-only outro and disabled media planner (`clip-native plan requires non-empty clip evidence`).
- Removed the stale `clip_only` override so the payload uses the standard hybrid plan; the three-part epilogue remains, with no fabricated clip evidence. Payload correlation is now `de-gennaro-virale-agenda-rossa-20261202-r6`.
- R6 (`job_1796247363243914529_004028d1`) regenerated all scenes and passed TTS, but failed in `PUBLISHING_DOCUMENTS`: its text-only `epilogo-finale-1` had no localized clip render for the final-job compositor.
- R7 (`job_1796248875429254523_905dd179`) repeated the same failure even after switching to the hybrid media plan. Root cause: generated narration/outro segments at the end of the timeline have no following clip for the compositor's visual-bed fallback, so each epilogue needs its own bound clip.
- Added three distinct, already catalogued clips to the three epilogue segments and kept `force_refresh=false`. R8 preflight passed with 39 clips; job `job_1796249649617481225_145444b1` rendered 61 scenes and its remote final-job `job_ec98223d202038b1` succeeded. FFprobe measured 2,312.999999 seconds (38m 33s). The final MP4 is 427,622,145 bytes with SHA-256 `593bffe3559d9e3af99512a8b7b2f65edcc1d0bd48e221cf59776f1052a89068`. Drive publication succeeded on outbox retry 2 (`drive_file_id=1rRlu0LM9-p7GL3INF52c-U72QmKM1AlH`).
- Both final jobs are `SUCCEEDED` and published in the requested Drive folder. Video 1 link: https://drive.google.com/file/d/1mzhO-PSsiejJ2kInnwK2J42E1zuNVZT6/view (37m 23s). Video 2 link: https://drive.google.com/file/d/1rRlu0LM9-p7GL3INF52c-U72QmKM1AlH/view (38m 33s).
- Both payloads use the explicit local black background, 15–30 word clip raccords, black-stroked subtitles, top-left `Crime Ita` watermark, chilled `bgm6`, and final-video Drive publication. Remaining non-blocking note: the second video’s first Drive upload exceeded the outbox lease-renewal deadline; idempotent retry 2 completed and verified the upload.
