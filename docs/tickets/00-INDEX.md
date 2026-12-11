# Indice unico dei ticket — `refactored`

**Aggiornato:** 2026-12-11
**Fonte di verità:** questo file per lo stato; il ticket per l'evidenza.
**Regola di chiusura:** un ticket `RISOLTO` deve contenere uno SHA (o un
comando con output) che lo dimostri. Un ticket senza prova resta `APERTO`.

Gli snapshot (`.r15-build/`, `.pg-fixbuild/`, `.cache/`) non sono fonti:
contengono copie di ticket e non vanno citati.

**Archivio e piano di chiusura:** [CHIUSURA-20261210.md](CHIUSURA-20261210.md)
— 74 ticket archiviati il 2026-12-10: 56 in quattro wave chiuse
(`cleanup-2026-11-24`, `refactor-p0-2026-11-26`, `refactor-audit-2026-11-21`,
`audit-2026-12-05`) e 18 del 2–5 dicembre in
[`archive/2026-12-02-03-05/`](archive/2026-12-02-03-05/). Per ogni ticket
ancora aperto elenca cosa manca, come si chiude e quale prova lo chiude. I
ticket archiviati non contano come lavoro aperto.

**Wave ClipRender stili 2026-12-11:** nuovo indice
[`cliprender-styles-20261211/00-INDEX.md`](cliprender-styles-20261211/00-INDEX.md).
Implementati catalogo stili JSON versionato, override con presenza esplicita,
registro unico dei preset sottotitoli (burn + ASS), endpoint read-only
`GET /api/clips/render/styles`, trim nel payload, normalizzazione audio mono
senza SFX artificiale e policy `destination.drive`
(`none|optional|required`). Restano aperti, con procedura dettagliata, il trim
nativo RenderingGen/Chronon (ticket 05), la matrice maschera Chronon (07),
build-id/archivio prove (08), galleria golden (09), blur/ordine effetti (10) e
il test preesistente del routing immagini (11).

**Aggiornamento 2026-12-11:** tre commit chiudono lavoro che era rimasto nel
working tree: `d177b02c1` (identità Drive e upload in place, durata misurata
dallo stream video, riconciliazione delle durate all'handoff), `6738fb956`
(prewarm cache-only a t=0, split `PREPARE` `on` con fallback seriale) e
`f92d4ac3a` (epoca del renderer nella fingerprint, `execution.force`,
contatori della maschera nel sidecar). Sono commit locali: `main` è 19 commit
avanti a `origin/main`. Restano push, deploy, canary e misure live.

## Aree

| Area | Indice | Stato |
|---|---|---|
| Audit Lean 2026-12-07 | [audit-lean-20261207/00-INDEX.md](audit-lean-20261207/00-INDEX.md) | 1 chiuso (13 con commit `9ef3f0231`, più 09 WONTFIX) + 4 committati e attivi sul Producer (01 `f8a209bfe`, 02 `62106c09d`, 04 `46ff765e1`, speed-wave 08 `22ee66ac2`/BrainRust `1a590d9`) + 1 committato non distribuito (16 `622e0a873`), 2 parziali (07, 12), 5 aperti e 15 in verifica |
| Audit Lean 180 domande 2026-12-07 | [audit-lean-180-20261207/00-INDEX.md](audit-lean-180-20261207/00-INDEX.md) | 7 ticket da misure live del 7/12. **CHIUSI**: **01** P0 `location_kind` (155 immagini, 524 eventi Drive, 0 CHECK su run nuove), **03** (268 righe terminali chiuse, fallimento live con `finished_at`), **04** (450 dead letter replay + 217 immagini riparate + 85 indicizzate), **05** (12.810 embedding `DELETED` potati). **06 PARZIALE**: `remote_final_job` chiuso (5 operation, 183% nominale su run live), resta aperto `ollama/generate`. Restano **02** parziale (probe pre-fan-out fatto, resta il fallback whole-scene) e **07** (482 file Drive, decisione operativa irreversibile) |
| Produzioni 2026-12-06 | [produzioni-20261206/00-INDEX.md](produzioni-20261206/00-INDEX.md) | 03 e 05–27 chiusi nel repo e distribuiti su Master 51 / Worker 57 (`71e2936b`, `1f39a3f5`); 21 chiuso e verificato live sul binario `9d3db8485` (installato 11:51Z) |
| Drive → locale 2026-12-07 | [drive-locale-20261207/00-INDEX.md](drive-locale-20261207/00-INDEX.md) | 01–04 implementati in `cbd857251` (non distribuiti): policy autorevole sulle immagini entità, indice `drive_id → sha256` per le clip, snapshot TTL del pool stock con marker cross-process, clip VidRush intermedie, GC che tiene le cache mentre un run è vivo. 05 implementato in `c4fe57a93` e completato in `dea7ff943`: `output.delivery.drive: required\|optional\|none` (default `required`; `optional` consegna dal Master senza attesa e senza far rientrare il composito sul Producer, `none` non consegna). Verifiche: `make verify-main` verde; restano le misure live |
| ClipRender stili 2026-12-11 | [cliprender-styles-20261211/00-INDEX.md](cliprender-styles-20261211/00-INDEX.md) | **nuovo**: catalogo stili versionato, preset sottotitoli unificati, trim, audio mono, delivery per richiesta. 6 ticket chiusi nel codice; 5 aperti con procedura (trim nativo, maschera Chronon, build-id/archivio, golden, blur/ordine). Un test preesistente del routing immagini resta rosso (ticket 11) |
| Incidente 2026-12-09 (15 ticket) | [incident-2026-12-09/00-INDEX.md](incident-2026-12-09/00-INDEX.md) | **nuovo**: 5 P0 (probe ffprobe, split-brain di processo, build pulita, GOP grid, cache overlay), 9 P1/P2 (preflight, long-form, release tree, Drive/M2M, catalogo, durata, duplicazione testo, ledger, telemetria tempi). Legge `38a9a640f` con 55 file non committati: la bonifica è il primo passo |
| Audit strutturale 2026-12-09 (7 ticket) | [audit-2026-12-09-strutturale/00-INDEX.md](audit-2026-12-09-strutturale/00-INDEX.md) | **nuovo**: piano a 22 attività mappato su codice e ticket esistenti. **A4 chiuso qui**: il preflight ora valuta i cue nella finestra resa (`SOURCE_SUBTITLES_OUT_OF_WINDOW`) e il render fallisce prima del lavoro costoso. A1/A2/A3/A5/A6/C1 verificati nel repo con residuo esterno (deploy, submodule, property test, release); B3/B4/B5/C2/C3/D2/D4/D5 hanno procedura completa e misure da eseguire sugli host |
| Perf longform Garlasco 2026-12-09 | [perf-garlasco-longform-20261209/00-INDEX.md](perf-garlasco-longform-20261209/00-INDEX.md) | **nuovo**: 2 P0 di throughput (lane GPU, doppia codifica NVENC→x264), 1 P0 solo payload (`force_refresh`/concurrency), 1 P1 di decisione editoriale (65 unità di render, coalescing), 1 P2 di osservabilità (`scene_ready_wait`), 1 P2 (blur/CPU). Misure live del job v2 + verifica nel codice; nessuna modifica applicata |
| Perf estrazione 2026-12-10 | [perf-extraction-20261210/00-INDEX.md](perf-extraction-20261210/00-INDEX.md) | **nuovo**: 9 ticket su daemon Whisper, outbox seriale, pin di concorrenza, filtri FFmpeg, NVENC, pipelining stock, staging, identità ASR e `write_summary`. Misure del 2026-12-10: riordino `fps` provato byte-identico; hash NVENC `d188d02a…` misurato e diverso sia da `fee62853…` sia dal `35a3a19f…` del benchmark |
| Perf audit 2026-12-10 (18–30, 32) | [perf-audit-20261210/00-INDEX.md](perf-audit-20261210/00-INDEX.md) | **codice completo**: 18–30 in `HEAD` (`refactored` `6f8b4b9d3`/`0b4d53353`, `VeloxEditiingg` `4509c8be` + `f52a42b5`, `RenderingGen` `a0c414e`, `BrainRust` `6b0409e` + `07caec1`); merge con i fix asset Codex in `integration/20261210` (`f7cdd82ac`, build `3220388458…`). Live: embedding text CUDA + SigLIP 1152d, Chronon B session reuse, manifest globale disattivato; Producer `1d0a19ff9` (mainline `223e7f119` + fix asset Codex, deploy 19:59Z, `/ready` ok, 0 job), RenderingGen `a0c414e` e set BrainRust completo `07caec1` installati e verificati. Restano Master 51/Worker 57 (SSH), manifest BrainRust completo, canary enforce e misure. Il job Belén/Stefano resta aperto: due remote job `CANCELLED` durante `asset_preparation` sul Worker 57, con asset diversi ([incidente 03](incident-2026-12-10/03-remote-final-job-cancelled-asset.md)). `SPLIT_PREPARE` è `on` di default con fallback seriale (`6738fb956`); `-ss` resta una guardia motivata |
| Perf clip/stock 2026-12-10 | [perf-clips-20261210/00-INDEX.md](perf-clips-20261210/00-INDEX.md) | **nuovo**: 7 ticket su Whisper, outbox, concorrenza payload, filtri, stock publish, NVENC e `write_summary`. 01–05 e 07 risolti nel codice (05 da distribuire e misurare su job reale); 06 **chiuso non attivabile**: NVENC produce `3bfc8edd…`/`02dd5a97…`, non `fee62853…`; 08 corregge il metodo di hash `avcC` |
| Accettazione finale 2026-12-10 | [final-acceptance-20261210/00-INDEX.md](final-acceptance-20261210/00-INDEX.md) | **nuovo**: esito dei 7 test finali. **02 PASS** (Rust 187 test, Go tutti i package), **06 PASS** (20/20 clip, un solo `avcC` `7201ce80…`), **01 PASS con fix** (trovato e corretto l'esaurimento cgroup: `TasksMax=64` → 256 e `ffmpeg -threads 2`), **7.4 PASS con fix** (preflight interrogava `/api/workers`, route inesistente: ora 16 PASS / 0 FAIL / 5 SKIP). **03 PASS funzionale** (20/20, 0 failed; latenza 176–207 s al ticket perf-clips 10). **04 PASS funzionale** (18/18, Drive 18/18, indice 54/54; post-delivery 41 s al ticket 12). **05 BLOCCATO**: serve una cartella stock di test (ticket 02 §7). **NVENC**: non applicabile (ticket perf-extraction 05). Soglia ASR portata a 6,0 s (ticket 04, Opzione A) |
| Postmortem Belén/Stefano 2026-12-11 (14 ticket) | [belen-stefano-postmortem-20261211/00-INDEX.md](belen-stefano-postmortem-20261211/00-INDEX.md) | **codice chiuso in `ec003941c`**: PTS marker, certificazione clip, gate entity-images, WPM per lingua + `1.1x`, lock deploy/restart, env CLI e GC marker, size stock catalogo-first. 01/03/07/08/09/10/11/12/13/14 `CHIUSO-CODICE`; 05/06 `RISOLTO-CODICE` da upstream. Restano push, deploy, canary 3/3 e misure live |
| Consolidamento 2026-12-11 (9 ticket) | [consolidation-20261211/00-INDEX.md](consolidation-20261211/00-INDEX.md) | **nuovo**: i problemi incontrati durante l'esecuzione — sessioni concorrenti, `main` non pubblicato, DB media non raggiungibile, binari non tracciati, selftest deploy, ratchet SQL `assetreconcile`, misure live bloccate, merge Velox, `1.1x` ignorato. Ogni ticket: causa, procedura passo-passo, verifica, criteri e rollback |
| Audit trasversale sprechi 2026-12-11 | [cross-repo-waste-audit-20261211/00-INDEX.md](cross-repo-waste-audit-20261211/00-INDEX.md) | verifica delle 32 voci/4 wave sui repository mantenuti (checkout rimossi e publisher sociale su altra macchina esclusi). **Aggiornamento 2026-12-11:** 01/04/08/22 `CHIUSI` nel codice e testati; 02/03 già risolti; 16 Parti A+B+C chiuse; 17 `PARZIALE` (fix GPU solo nel WIP); 18 `PARZIALE` (Parte B rig chiusa con `7b0901c`, resta la Parte A mappe). Restano misure, deploy e canary esterni. |
| Entity-image runtime 2026-12-11 (12 ticket) | [entity-image-runtime-20261211/00-INDEX.md](entity-image-runtime-20261211/00-INDEX.md) | **wave 1 (01–05)**: **01** cache vuota che azzerava le entità (fix + 3 test); **02** cascata PERSON Commons/SearXNG; **03** filtro di riuso allineato e **3 falsi positivi Belén ritirati** (backup 521 MB, `integrity ok`); **04** decisione registrata, 312 non eseguita; **05** payload applicato. **wave 2 (06–12, analisi del 2026-12-11)**: **06** `explicit_only` spegne la lane identità in 13 punti + contraddizione `images=disabled`; **07** linking prima del ritratto (niente `Domenica In portrait`); **08** pool run-scoped e target catalogo; **09** branch CAS non merged e path invertito; **10** due finalità ritratto/contestuale; **11** gate di copertura e contatori; **12** runbook canary. Preflight ancora bloccato dai **21 errori PTS** dei clip stock: restano deploy, normalizzazione stock e canary |
| RenderingGen latenza | `../../../RenderingGen/docs/tickets/pipeline-latency-2026-12-05/` | RG-LAT-01 chiuso (`8c1d5b9` + benchmark di crossover); RG-LAT-02/03 implementati offline, replay live aperto |
| RenderingGen audit 2026-12-05 | `../../../RenderingGen/docs/tickets/audit-2026-12-05/` | tracciato in RenderingGen |
| BrainRust / Chronon3d / VeloxEditiingg | `../../../BrainRust/docs/tickets/`, `../../../Chronon3d/docs/tickets/`, `../../../VeloxEditiingg/docs/tickets/` | VeloxEditiingg pulito e pushato; BrainRust pulito, audio a segmenti committato (`1a590d9`); BR-NEW-07 aperto |

**Piano operativo:** [audit-lean-20261207/PIANO-COMPLETAMENTO.md](audit-lean-20261207/PIANO-COMPLETAMENTO.md)
— per ogni ticket: come risolverlo, come completarlo, verifica, dipendenze e stima.

**Audit a 180 domande (7/12):** [audit-lean-180-20261207/00-INDEX.md](audit-lean-180-20261207/00-INDEX.md)
— nuovo giro *evidence-based* dopo l'audit a 8 categorie: ogni ticket nasce da una misura
sui DB live o dal codice citato, non da una lettura dei ticket precedenti. Il **01** (perdita
attiva di immagini) è corretto e distribuito; la prova end-to-end richiede una run nuova.
**04** e **05** sono chiusi con verifica live sui DB.


## Aperti il 2026-12-07 (produzione Albano)

| Ticket | Priorità | Stato | Prossimo passo |
|---|---|---|---|
| [render long-form bloccato: `PACKET_COPY_FAILED` su asset condiviso `cb391896…`](2026-12-07-render-packet-copy-avcc-asset-condiviso.md) | **P0** | APERTO — 4 job falliti sullo stesso hash con mix e BGM diversi; r4d in `audio_finalize` senza codice; `bgm6.mp3` è un MP4 | normalizzare la copia del Master all'avcC canonico, eviction della cache `cb391896…`, replay r4e |

## Aperti e parziali (audit 2026-12-07)

| # | Ticket | Priorità | Stato | Prossimo passo |
|---|---|---|---|---|
| 01 | [build contention](audit-lean-20261207/01-build-contention-nodo-produzione.md) | P0 | installato sull'host e committato (`f8a209bfe`) | build sempre via `sudo scripts/build-isolated.sh`; resta la prova con payload live |
| 02 | [InstaEdit 429/409](audit-lean-20261207/02-youtube-upload-instaedit-429-409.md) | P0 | committato (`62106c09d`), attivo sul Producer | deploy Master/Worker + replay dei 60 job falliti |
| 03 | [fix non distribuiti](audit-lean-20261207/03-fix-non-committati-non-distribuiti.md) | P0 | wave committata; Producer `f4ca73c961c6` pulito (12:09Z), Master 51 / Worker 57 su `71e2936b` / `1f39a3f5` (9dbb274a), chronon3d `9d3db8485` live (11:51Z) | replay dei job falliti e verifiche live remote |
| 04 | [cache scene_analysis](audit-lean-20261207/04-cache-scene-analysis.md) | P1 | committato e attivo (`46ff765e1`; migrazione 310 applicata) | run reale con 6/6 `cache_hit` |
| 05 | [avcC canonico](audit-lean-20261207/05-avcc-profilo-canonico-unico.md) | P1 | **risolto (2026-12-08)**: rifiuto delle incompatibilità misurate, warning sulle righe non misurate, metrica/alert copy-miss; run `encode=0` con 61/61 segmenti copy e output Drive reale | — |
| 06 | [checkpoint/resume](audit-lean-20261207/archive/06-checkpoint-resume-per-fase.md) | P1 | **chiuso, archiviato**: flag attivi; 105 checkpoint audio; kill-test certificato (retry senza nuove chiamate testo/TTS/traduzione, < 60 s) | — |
| 07 | [preflight dry-run](audit-lean-20261207/07-preflight-dry-run-final-job.md) | P1 | parziale; replay r12–r16: **4/5 rifiutati** (r14 chiuso in `67e3a7088`); r13 è un guasto di provider | `avcC` (05) e sottocartella Drive (12); la rotta non può compilare il piano (l'asset di r12 non è nel payload) |
| 08 | [handoff pre-audio](audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md) | P1 | aperto | separare PREPARE e trasferire una volta |
| 09 | [voce italiana](audit-lean-20261207/archive/09-voce-italiana-nativa.md) | P1 | WONTFIX, **archiviato** | voce fr-FR confermata; gate lingua resta |
| 10 | [retention/TTL](audit-lean-20261207/10-retention-ttl-database.md) | P1 | **risolto (2026-12-08)**: timer osservato alle 03:30:55Z (5 righe, VACUUM `jobs`, `freelist_count=0`), `db-growth.sh --check` ok; resta il trend a 30 giorni | — (monitoraggio) |
| 11 | [pulizia disco](audit-lean-20261207/11-pulizia-disco-artefatti.md) | P2 | **risolto (2026-12-08)**: 120 MB di binari in quarantena, 1,7 GB di parziali rimossi, worktree potato, 65 GB liberi; `/var/tmp/pipelinegen` è staging vivo | — (spool dei job attivi) |
| 12 | [payload/cartella Drive](audit-lean-20261207/12-template-payload-e-cartella-drive-unica.md) | P2 | parziale, committato (`622e0a873`); regola claim applicata: in corso 422, terminale warning (5/5 v30 warn); template + `velox payload render` + nome per SHA (`fda7134ac`) | adozione: rigenerare i 31 payload esistenti dal template |
| 13 | [fonte unica ticket](audit-lean-20261207/archive/13-fonte-unica-ticket.md) | P2 | fatto (`9ef3f0231`), **archiviato** | `make verify-tickets` attivo; snapshot fuori dalle ricerche |
| 14 | [immagini VLM off](audit-lean-20261207/14-verifica-immagini-vlm-off.md) | P2 | rinviato di proposito: decisione prodotto/ML (modello embedding, reference, coda); 0,75 è pinnato e documentato | decidere modello/reference e contratto `image_verification`; nessuna modifica alla selezione senza misura |
| 15 | [Master 51](audit-lean-20261207/15-verifica-master51-remoto.md) | P3 | verifica: il Master è raggiungibile (health 200, :22 aperta), manca la chiave SSH | credenziale SSH, copia del DB, controlli read-only |
| 16 | [canali non pubblicabili](audit-lean-20261207/16-preflight-canali-non-pubblicabili.md) | P1 | deployato (`d1b758a65`) ma **bloccato**: il Master risponde 403 `m2m_scope_rejected`, manca lo scope `social.channels.read` alla chiave M2M | concedere lo scope al Producer sul Master, poi ripetere la prova live |

## Chiusi il 2026-12-07

I ticket chiusi si spostano in [`audit-lean-20261207/archive/`](audit-lean-20261207/archive/):
restano come prova e smettono di contare come lavoro aperto.

| # | Ticket | Prova |
|---|---|---|
| 06 | checkpoint/resume per fase | `go test -run TestDeferredRemoteRenderResumesThroughTheFullLadder ./internal/capabilities/scripts`; `job_checkpoints` 105 righe `stage=audio` |
| 09 | voce italiana (WONTFIX) | decisione di prodotto: voce `fr-FR-RemyMultilingualNeural` confermata; il gate lingua resta |
| 13 | fonte unica ticket | `make verify-tickets` → 19 file OK; script in `verify-foundation`; `.gitignore` di root esclude `.r15-build/`, `.pg-fixbuild/`, `.trash-cleanup-*/` (`git check-ignore -v`) |

Il ticket 02 era elencato qui: i 4 test nuovi e `client.go` (+306 righe) sono
ora committati (`62106c09d`), quindi per la regola di chiusura esce dai non
committati; resta aperto solo per il deploy e il replay.

## Parziali e WONTFIX

| # | Ticket | Stato | Prova |
|---|---|---|---|
| 12 | payload/cartella Drive | parziale | unicità al preflight con la regola claim in corso/terminale; manca il template parametrico |
| 09 | voce italiana | WONTFIX | decisione di prodotto: voce `fr-FR` invariata, l'operatore la trova migliore dell'italiana nativa; il gate lingua resta |
| 11 | pulizia disco | risolto | 120 MB di binari e 1,7 GB di parziali rimossi (2026-12-08); worktree potato; 65 GB liberi; `/var/tmp/pipelinegen` = staging dei job vivi |

## Committati e pushati, non distribuiti (2026-12-07)

Il codice è su `origin/main`, quindi non è più a rischio di `git clean`, ma il
binario in esecuzione è ancora quello precedente: il ticket resta aperto finché
lo SHA distribuito non è registrato su `/health`. La tabella degli aperti sopra
resta la fonte dello stato; qui c'è solo la prova del commit.

| # | Ticket | Commit | Prova |
|---|---|---|---|
| 07 | preflight dry-run | `622e0a873` + `67e3a7088` | `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1` e `-run TestFinalJobPlanReplay -v` verdi (7 test: r12/r14/r15/r16 rifiutati, forma preparata verde, r13 fuori scope, forme r17b/v30 verdi; matrice ~44 ms). La chiusura di r14 (`STOCK_SEGMENT_FRAME_SHORTFALL`) è **nel working tree, non committata**: commit `622e0a873` copre solo il dry-run all'hand-off |
| 10 | retention/TTL completo | `f23690b83` | `go test -count=1 ./internal/platform/sqlite/ ./internal/platform/jobs/local/ ./internal/capabilities/assets/maintenance/` verde; retention su `run_resource_*`/`monitor_enqueue_outbox`/`replay_bundles`, dedupe `coalesced_updates`, 18 tabelle vuote motivate senza `DROP` |
| 12 | payload/cartella Drive | `622e0a873` + `5387378fd` | `go test -count=1 -run 'DriveSubfolder\|PreflightReal' ./internal/capabilities/script` verde (in-flight 422, terminal warning, unknown 422, 5/5 v30 warn) e `-run TestClaimedDriveSubfolder ./internal/platform/sqlite/jobs` verde (il job RUNNING è visibile dal payload) |
| 16 | preflight canali non pubblicabili | `622e0a873` | `go test -count=1 ./internal/platform/veloxsocial ./internal/capabilities/script ./internal/app/wiring/scriptpreflight ./internal/app/modules/script` verde; 5 test sul preflight, 3 sul gate, 7 sul selettore |

Commit di riferimento: `622e0a873` (preflight/final_job), `f23690b83` (jobs),
`9ef3f0231` (indice + gate). Push verificato: `bb1ca5d45..9ef3f0231` su
`origin/main`, hook `verify-main` verde.

## Committati il 2026-12-07, attivi sul Producer (non ancora chiusi)

Il codice è in `HEAD` e il Producer è stato ricostruito da `7bcf421c7`; i
ticket restano aperti solo per la verifica live o per il deploy remoto.

| # | Ticket | Commit e prova |
|---|---|---|
| 01 | build contention | `f8a209bfe`: slice installata e provata (build in `/velox.slice/velox-build.slice/run-…scope`, `exit=0` in 17,69 s), drop-in caricati; restano payload live e prova 24 h |
| 02 | InstaEdit 429/409 | `62106c09d`: `client.go`, `catalog.go`, `wire.go`, `client_test.go` (7 → 11 test) e `RecoveredFromConflict`; `go test ./internal/platform/instaeditpublishing/` verde |
| 04 | cache NER/phrase persistente | `46ff765e1`: migrazione 310 applicata (`schema_migrations` = 310), `semantic cache: persistent store wired`; test `vidrush`, `semanticcache` e `scripts` verdi |
| speed-wave 08 | audio a segmenti | Go `22ee66ac2`, BrainRust `1a590d9`; `audio_encode_segments` in `kernel/audio` e `rustexec`; `pipelinegen-muscles` da BrainRust `9177f42`; 6,87 s su 19m10s |

## Stato live al 2026-12-07 12:30 UTC

| Componente | Stato |
|---|---|
| Producer 77 | `/health` su `f4ca73c961c6`, `git_dirty=false`, build 12:06:12Z, avviato 12:09:16Z (PID 1040444). Include cache NER persistente, InstaEdit, retention e checkpoint. |
| Daemon chronon3d | binario installato 2026-12-07 11:51:02Z (`9d3db8485`), servizio attivo: due render warm consecutivi riusciti (prova nel ticket produzioni 21). |
| Worker RenderingGen | binario installato 2026-12-07 12:25:01Z, servizio attivo: contiene RG-LAT-01/03 e il pin del backend; il replay live delle lane resta aperto. |
| Master 51 / Worker 57 | deploy registrato in VeloxEditiingg `9dbb274a`: Master `1.4.56` / `71e2936b` (digest `e4cbe03e…61c9`), Worker `1f39a3f5` (digest `1f39a3f5…75c4e`), Level-D smoke 11:24Z. Non raggiungibili direttamente da 77 (ticket 15). |
| Disco | 235/319 GB (77%, 71 GB liberi); era 67% alle 08:00. |
| Job di oggi | 1 `script.generate` SUCCEEDED (32,6 min) e 1 FAILED (45,6 min, `PROVIDER_TIMEOUT` in `GENERATING_VOICEOVERS`): entrambi precedono i fix. |

## Problemi incontrati durante l'esecuzione (2026-12-07)

| Problema | Risoluzione | Dove |
|---|---|---|
| Il 409 InstaEdit era descritto come "stessa chiave, stesso corpo" | Semantica corretta: stessa chiave + **corpo diverso**; recupero solo con titolo esatto, target corrispondente e post recente | ticket 02 |
| Due run concorrenti con lo stesso testo facevano stampede sulla cache (4 chiamate su 3 testi) | `singleflight` + double-check nella cache; il test pinna 3 chiamate | ticket 04 |
| Il test di concorrenza assumeva 6 chiamate all'enricher | Aggiornato a 3; l'isolamento per-run resta verificato dal test dedicato e dal completamento di entrambe le run | ticket 04 |
| `build-isolated.sh` usava `$@` della funzione di fallback | Array `CMD` catturato prima; fallback verificato con exit 0 | ticket 01 |
| `media.db` (0 B) e `pipelinegen.db.sqlite` (16 KB, fermo al 18/11) orfani | Quarantena in `/tmp/velox-audit-orphans-20261207/` e rimozione dal repo | ticket 11 |
| La voce italiana è `fr-FR-RemyMultilingualNeural` | WONTFIX: decisione dell'operatore (suona meglio della voce italiana), voce invariata | ticket 09 |

## Come si chiude un ticket

1. Il fix è nel codice committato, non solo nel working tree (il ticket 02 è
   il caso residuo: file modificati e non committati).
2. Il ticket riporta lo SHA del commit e il comando che lo verifica.
3. La stessa chiusura è riportata qui e, se esiste, sulla issue GitHub.
4. Se il fix richiede un deploy, il ticket resta `APERTO` finché lo SHA
   distribuito non è registrato.
5. Una wave chiusa si archivia in `<wave>/archive/` aggiornando i link
dell'indice e aggiungendo il banner `ARCHIVIATO <data>`; la procedura e il
controllo link sono in [CHIUSURA-20261210.md](CHIUSURA-20261210.md) §5.
