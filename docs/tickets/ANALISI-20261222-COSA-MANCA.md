# Analisi ticket — 22/12/2026 ~19:30 UTC

**Stato:** REPORT · 44 ticket locali aperti/aggiornati oggi · nessun ticket chiuso solo per test verde
**Ambito:** solo `refactored`; GitHub `Marcuss-ops/VeloxEditiingg` ha **0 issue nuove e 0 aggiornate oggi** (5 umbrella aperte: #48, #46, #45, #40, #37).

[Indice generale](00-INDEX.md) · [Wave VS](perf-generation-speed-20261222/00-INDEX.md) · [Wave CP](clip-persistence-20261222/00-INDEX.md) · [Wave JF](job-failures-20261222/00-INDEX.md)

## 1. Fotografia delle tre wave aperte oggi

| Wave | Ticket | Quasi risolti | Veramente chiusi | Bloccati |
|---|---:|---|---|---|
| [VS — velocità generazione](perf-generation-speed-20261222/00-INDEX.md) | 26 (15 P0, 9 P1, 2 P2) | 21 `PRONTI` (codice+test eseguiti) + VS-10 `PARZIALE` | 0 | VS-07, VS-09, VS-11, VS-25 |
| [CP — persistenza clip](clip-persistence-20261222/00-INDEX.md) | 14 (8 P0, 4 P1, 2 P2) | 12 `IMPLEMENTATI` + CP-14 `PARZIALE` | CP-13 (commit `77ce91a57`) | — |
| [JF — failure dei job](job-failures-20261222/00-INDEX.md) | 4 (2 P0, 2 P1) | JF-01, JF-02, JF-04 `RISOLTI` in codice | 0 live | JF-03 `PARZIALE` |

Regola di chiusura comune: **codice + test di regressione + prova live** (job ID, metriche, SHA distribuito). `PRONTO`/`IMPLEMENTATO` non equivale a `CHIUSO`.

## 2. Verifica live eseguita in questa analisi

- `/health`: `release_sha` **`c3d320e6e`**, build `19:03:34Z`, avvio `19:03:53Z`, `git_dirty=false`; `/ready` → **200**.
- `3dc96533b`, `3ff228b71` e `c14b6c7bc` sono antenati di `c3d320e6e`: il prerequisito di deploy indicato alle 16:20 dai wave VS/JF è **soddisfatto**.
- Coda `data/jobs/jobs.db.sqlite` dal 22/12: 17 `SUCCEEDED`, 14 `CANCELLED`, 4 `FAILED`, 1 `RUNNING` (`job_1797966384286149173_4350216e`, `argint_02_via_dezza_500_euro_v2`, 70%, creato 19:06Z). Dopo le 19:03Z non risulta alcun job clip canary né un job con i contatori `Completed/Reused/Failed/Total` osservati.
- `make verify-main`: primo tentativo fermato da `/tmp` tmpfs pieno (`no space left on device` in link gcc); con `TMPDIR=/var/tmp/velox-go-build` il gate passa a `verify-unit-fast`, dove 4 test fixture in `internal/capabilities/scripts` (`TestChainSegmentsConformanceFixtureMatchesProducer`, `TestOverlayPlanFixturesMatchRealRustCompiler`, `TestOverlayPlanV2AllFixturesMatchFrozenGoldens`, `TestPhraseScenarioPlansCertifySelection`) e poi `TestRenderAudioPlanReportsPreMixTimingsAndCachesLoudness` in `rustexec` fallivano. Causa radice: i binari Rust in `refactored/bin` (`semantic-engine`, `pipelinegen-muscles`) erano stati ricostruiti alle 19:03 da `BrainRust` `a4ab4cb` (19/11), più vecchi dei goldens e del reporting `loudness_ms`; i binari corretti sono `BrainRust/target/release/*` (21/12). Con `VELOX_RUST_SEMANTIC_ENGINE_PATH` e `VELOX_RUST_MUSCLES_PATH` puntati a quei binari, **`make verify-main` passa integralmente**. Il daemon in produzione usa ancora il binario vecchio: il suo redeploy resta un'azione operativa separata, non eseguita qui.
- `main` locale contiene `77ce91a57` (chiusura CP-13) e il commit di questo report. Il push su `origin/main` è stato eseguito con gli stessi override (`TMPDIR`, due path Rust), senza `--no-verify` e senza toccare i subrepo.

## 3. Cosa manca, wave per wave

### VS — 26 ticket, 0 chiusi

Il residuo comune ai 21 ticket `PRONTI` è la sola **evidenza live**: job ID e metriche reali dopo il deploy. Per i quattro blocchi restano azioni specifiche:

- **VS-07**: `preflight --gate` e benchmark `d2` con 30 clip, 1/2/3 lane, stessi carichi; riportare frame/s, p95, VRAM peak e video/ora. Serve finestra senza job attivi.
- **VS-09**: timer Vulkan per passaggio su 20 clip reali con binary Chronon strumentato; decidere se il collo è encode, overlay o canonicalizzazione.
- **VS-11**: popolare `pipeline.native_avcc_sha256` con hash stabile e canary 100 clip senza degrado avcC (serve whitelist certificata, non codice).
- **VS-25**: il deploy è ora ok; resta osservare un job reale con `Completed/Reused/Failed/Total` invece di `render N/5`.
- **VS-10** (`PARZIALE`): attivare `shadow` su 20 clip, provare equivalenza visiva e guadagno ≥10% prima di passare a `on`; dipende da VS-09.
- **VS-24**: generatore event-driven del manifest (`JOB_SUBMITTED` → `FINAL_PLAN_READY` → `DeliveryReceipt`), non riconciliazione manuale.
- Per gli altri `PRONTI`: replay Sauce 01 (185 placement / ≤40 render), hit cross-episodio con SHA finali uguali, recupero post-failure Fredo, `SUBTITLE_TRANSLATOR_UNAVAILABLE` in <1s, `WINDOW_BUDGET_SHORTFALL` prima del fan-out, gate con `enqueued=0`, finalizzatore al posto di `watch_local_job.py`, ricevuta Drive con file ID, canary 33 download e MP4 con hash/report unico.

### CP — wave APERTA, 13/14 da provare

- **CP-14 (P0, `PARZIALE`)**: ambiente PostgreSQL isolato con trace `CommitTxRaw`/`metadata_json`, replay dei sei batch, canary reale 5–10 clip con `extract.calls` costante e zero duplicati, `clips_finalize.py --dry-run` → `changed=0`, `clips_verify.py --inventory-scope batch_subset` → `issues=0`. La riproduzione deterministica parziale (`cp14_certification_replay_test.go`) è verde ma non basta.
- **CP-01…CP-12 (`IMPLEMENTATI`)**: mancano le prove operative fuori repo — `media-backend-status`, dry-run di `patch-asset-metadata-batch`, `clips_batch.py run/resume/verify`, heartbeat reale e rigenerazione `state.json`. CP-13 è chiuso (`77ce91a57`).
- Non bisogna riscrivere i sei batch storici: gli hash registrati nel 00-INDEX della wave restano la baseline.

### JF — 3 `RISOLTI` in codice, 0 chiusi live

- **Comune a JF-01/02/04**: confermare su un job reale post-deploy che non compaiano più retry identici; i codici `VISUAL_SOURCE_DURATION_UNVERIFIED`, `FROZEN_PLAN_CHANGED`, `SOURCE_FRAME_GRID_MISMATCH` devono avere evidenza con job ID.
- **JF-03 (`PARZIALE`)**: eseguire la procedura già pronta sul Master 51 — job usa-e-getta con `final_job=true`, annullamento del job remoto con motivo `cancelled by job owner`, verifica di `REMOTE_JOB_CANCELLED` e di un solo evento terminale sul padre. Non rilanciare i tre job del 21/12 e non toccare il job `RUNNING`.

## 4. Ordine operativo consigliato

1. Far finire il job `argint_02` senza restart né cambi di `gpu_lanes`: è l'unica attività viva e può fornire la prima prova post-deploy.
2. Aprire il canary CP (5–10 clip nuove) con trace PostgreSQL isolata: è il gate che sblocca 13 ticket.
3. Eseguire la prova live JF-03 sul Master 51 e raccogliere i job ID per JF-01/02/04.
4. Osservare i contatori SG-41/VS-25 e poi i replay VS in finestre dedicate; VS-07/09/11 restano fuori finché non c'è finestra GPU/strumentazione/whitelist.
5. Ridistribuire i binari Rust corretti in `refactored/bin` (oggi `a4ab4cb`) e riavviare i daemon: i test passano con `BrainRust/target/release`, ma la produzione non è ancora allineata.
6. Tenere fuori dal commit: `attempts.jsonl` (effetto collaterale test), `enrichclips` (binario), `ops/jobs/malanga_interviste_20261222/submit.py` (costante rilevata da gitleaks) e `.freepi/`.

## 5. Lavoro operativo di oggi già consegnato ma non ancora versionato

Batch [Orsini/Travaglio](../../ops/jobs/orsini_travaglio_20261222/MANIFEST.json): 4/4 `DELIVERED_TO_DRIVE`, report con MD5/SHA-256, linked Drive e `delta_ms` ≤ 35 ms. I quattro report e il manifest sono inclusi in questo commit diretto su `main`; le modifiche ai payload Travaglio riflettono la rimozione richiesta di bloom/glitch (solo scanlines). Nessun subrepo è stato toccato.
