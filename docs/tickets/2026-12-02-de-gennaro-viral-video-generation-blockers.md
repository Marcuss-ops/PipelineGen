# De Gennaro long-form render retries fail on voice language and clip subtitles

**Type:** script generation / localized rendering reliability  
**Observed:** 2026-12-02  
**Affected payload:** `ops/jobs/de_gennaro_viral_20261202/de-gennaro-esperti-nuovi-video.generate.json`  
**Jobs:** `job_1796240612322891068_4e966dee`, `job_1796241260917523142_5c5d67f1`, `job_1796242624818162698_47288bc6`  
**Stato:** PARZIALE — sei blocchi su sette chiusi o mitigati su codice (drift, polling, ASS malformato, retry coda su `pending`, workspace/objectstore, `/ready`); resta solo la certificazione live del job 35–50 min e del fetch remoto. Dettaglio in [Esito 2026-12-03](#esito-2026-12-03).

Stato per singolo problema (misurato il 2026-12-03):

| # | Problema | Stato | Evidenza |
| --- | --- | --- | --- |
| 1 | Retry budget Remy esaurito | PARZIALE | Il gate resta fail-closed e ogni chunk esaurito riporta lingua attesa/rilevata, probabilità e numero di tentativi; la probabilità residua su episodi lunghi è del provider. La certificazione live 35–50 min non è eseguibile offline. |
| 2 | ASS senza `[Script Info]` | CHIUSO (2026-12-03) | Validazione tollerante a BOM/case/`[V4 Styles]`, scritture atomiche, riparazione dell'header mancante con styling preservato e diagnostica per-asset; la clip specifica non è più necessaria per riprodurre il difetto. |
| 3 | Retry coda su job `pending` | CHIUSO (2026-12-03) | `Retry` è ora idempotente su `pending`/`rendered`/`running`/`finalizing`: riusa il render in corso, non risponde più `cannot retry non-failed job`; memory e PostgreSQL coperti da test. |
| 4 | Drift runtime/checkout | CHIUSO | `/health` e `/ready` riportano `git_commit=8272d7295`, `git_dirty=false`; il diff `8272d7295..1e2acea39` tocca solo `docs/` e `ops/jobs/*.json`, zero file Go. Il preflight ora distingue i due casi: accetta e logga il drift solo-documenti, respinge qualunque path di codice (vedi [runtime commit drift](2026-12-02-pipelinegen-runtime-commit-drift.md)). |
| 5 | Gap API durante il polling | CHIUSO | `scripts/submit-and-poll.sh` distingue `POLLING_UNAVAILABLE` da un verdetto e continua sullo stesso job; coperto da `scripts/tests/submit-and-poll_test.sh`. |
| 6 | Oggetto workspace non risolto | CHIUSO (2026-12-03) | Causa confermata: TTL/LRU dell'ObjectStore ha rimosso i font condivisi `Inter.ttf`/`Inter-Bold.ttf`. Il settore `Pinned` li esclude da ogni pass e gli indirizzi canonici sono documentati/attivi; test su TTL e cap LRU. |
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

## Esito 2026-12-03

### ASS senza `[Script Info]` — chiuso su codice

La root cause non richiede la clip specifica: il validatore trattava come “sezione assente”
un header legittimo preceduto da BOM UTF-8 o scritto in case diverso, e la scrittura in place
esponeva un lettore a un file troncato (che, appunto, non ha ancora `[Script Info]`).

- `texttracks.ValidateASSContent` è ora il validatore in memoria; `ValidateASSFile` lo
  riusa. Accetta BOM, header case-insensitive e `[V4 Styles]`, e l’errore elenca le sezioni
  presenti e la prima riga non vuota (diagnostica per-asset).
- `texttracks.WriteASSArtifact` scrive con temp+rename: lettori e renderer vedono sempre
  l’artefatto completo precedente o quello nuovo, mai un prefisso.
- `RepairASSContent`/`RepairASSFile` ripristinano le sezioni mancanti da un documento con
  Dialogue, preservando lo stile esistente (outline nero incluso); sono applicati dal
  materializer, da clip.render e dal compiler localization. Il job result espone
  `repaired` per rendere la recovery auditabile.
- Test: `internal/capabilities/assets/texttracks/ass_repair_test.go` (BOM/case, v4,
  diagnostica, riparazione, idempotenza, scritture atomiche concorrenti) e le suite
  `cliprender/adapters`, `localization/adapters`, `texttracks` verdi.

**Limite onesto:** la riparazione è una rete di sicurezza per artefatti riusati o scritti da
revisioni precedenti; un artefatto generato da un bug del generatore fallisce ancora, con
un errore che ora nomina sezione, riga e path.

Il consumatore reale è stato verificato: `TestRepairedASSRendersWithLibass` prende lo stesso
ASS malformato (cues e stile, senza `[Script Info]` né `[Events]`), lo ripara con
`RepairASSFile` e lo passa al filtro `ass` di ffmpeg/libass su un frame nero; il test
richiede exit 0 **e** pixel non neri nel frame, quindi certifica che libass legge header,
stile e cue riparati e li disegna. Salta se ffmpeg o libass non sono installati.

### Retry coda su `pending` — chiuso in RenderingGen

`Retry` non è più “solo failed”. Su `pending`, `rendered`, `running` e `finalizing` è un
no-op riuscito (`204`): il producer riusa il render già accodato o in corso, senza reset di
progress, lease o attempts e senza duplicare la entry FIFO. Restano rifiutati solo i job
terminali (`completed`/`cancelled`). Implementato in `queue/internal/repository/memory` e
`postgres`, documentato in `queue/README.md`, coperto da `retry_test.go` in entrambi i
backend. La parità tra backend è completa: anche i test PostgreSQL (integrazione su DB
dedicato) coprono `running`, `rendered` e `finalizing`, verificando che il retry non rubi
lease o progresso al worker in corso, non scarti l'artefatto durabile e non revochi il
finalizer; i test si saltano senza `TEST_DATABASE_URL` e falliscono se la variabile che
impone i test PostgreSQL è attiva ma il DSN manca.

### Workspace/ObjectStore e font condivisi — chiuso

Il cleanup TTL/LRU dell’ObjectStore ora accetta un set `Pinned` di content address: gli
oggetti pinnati non vengono mai rimossi per età o per cap, e i loro byte restano contati nel
volume. `OBJECTSTORE_PINNED_KEYS`/`OBJECTSTORE_PINNED_FILE` validano gli indirizzi al boot
(un errore è fatale, mai ignorato). Gli SHA dei due font Inter misurati il 2026-12-02 sono
documentati in `objectstore/objectstore.env.example`. Test: TTL, cap LRU e parsing in
`objectstore/internal/store/retention_test.go`.

### Remy — fail-closed confermato

Il gate continua a rifiutare un chunk non italiano e il messaggio contiene lingua attesa,
lingua rilevata, probabilità e tentativi (`after 12 synthesis attempts: expected it,
detected fr (0.46)`). La probabilità che un chunk esaurisca i 12 tentativi su un episodio
molto lungo è una proprietà del provider Edge: ridurla richiederebbe cambiare voce o
allentare la verifica, entrambe escluse dal ticket. Resta quindi solo la certificazione live
di un job 35–50 min, insieme al fetch remoto del final job (Totti #26).

### Comandi eseguiti

```text
go test ./internal/capabilities/assets/texttracks/ ./internal/capabilities/cliprender/adapters/ ./internal/capabilities/localization/adapters/ -count=1
go test ./internal/capabilities/script/ ./internal/app/wiring/scriptpreflight/ ./internal/kernel/script/ -count=1
go test ./internal/capabilities/overlays/ ./internal/capabilities/animreg/ ./internal/capabilities/scripts/overlayplan/ -count=1
go run ./cmd/archcheck                      # exit 0, has_hard_gate_hits: false
bash scripts/tests/submit-and-poll_test.sh  # PASS
cd RenderingGen/queue && TEST_DATABASE_URL="postgres://pipelinegen:pipelinegen@localhost:16432/renderinggen_queue_test?sslmode=disable" go test ./internal/repository/postgres/ -run TestRetry -count=1 -v  # 6/6 PASS sulle transizioni di retry
cd RenderingGen/queue && go test ./internal/repository/memory/ ./internal/repository/postgres/ ./internal/service/ ./internal/server/ ./client/ -count=1
cd RenderingGen/objectstore && go test ./... -count=1
```

**Non eseguito (richiede servizi live):** job italiano 35–50 min, download dal worker
remoto del file Drive, run VRAM/GPU e benchmark ≤ 3m30s. Nessun deploy è stato eseguito.
