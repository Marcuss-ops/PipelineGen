# Audit Lean 2026-12-07 — verifica delle affermazioni e ticket aperti

**Data della verifica:** 2026-12-07 (UTC)
**Oggetto:** audit Lean a 8 categorie di *muda* sulla pipeline
VeloxEditing (`refactored` / PipelineGen + RenderingGen + Chronon3d +
BrainRust + VeloxEditiingg).
**Metodo:** sola lettura. Query SQLite `mode=ro` su `refactored/data/jobs/jobs.db.sqlite`
e `refactored/data/observability/api_requests.db.sqlite`, `du`/`ls` sul
filesystem, `systemctl show`/`ps`/`nvidia-smi`/`free` sullo stato live,
`git status`/`git log` sui cinque repository, lettura dei file citati.

## Verdetto sintetico

**L'audit è sostanzialmente veritiero.** Non ho trovato numeri inventati:
le cifre dei database, dei tempi di stage, delle dimensioni su disco e dei
riferimenti di codice corrispondono al dato reale, in genere entro l'1–2%
(le differenze sono crescita fisiologica tra il momento dell'audit e ora).
Su ~50 affermazioni quantitative campionate, la grande maggioranza è esatta
alla cifra; 4 sono imprecise o superate e 4 non sono verificabili da questo
host. L'unico totale che non torna è la somma dei file sorgente (vedi riga 34).

Le correzioni importanti sono di **stato**, non di sostanza:

1. **I ticket #03 e #26 risultano già RISOLTI** in
   `refactored/docs/tickets/produzioni-20261206/` e il fix è nel codice.
   L'audit li presenta tra i primi interventi da fare: è disallineato.
2. **VeloxEditiingg è pulito** (`0 ahead / 0 behind`) e i fix `#03`/`#26`
   sono in `HEAD` (`dd6d82b4`). Il rischio di "fix non distribuito" si è
   spostato su `refactored`/`BrainRust` (29 file modificati + 8 voci non
   tracciate in `refactored`, 8 file in `BrainRust`) e sui binari in
   esecuzione: il Producer gira su `a15de0d08` dirty, anteriore a `HEAD`
   (`9ef3f0231` del 10:54:13Z).
3. **`clip.render` 124/161 fallimenti IPC e il bucket sottotitoli sono
   storici**, non attuali: tutti precedenti ai fix `913f189e1`
   (2026-12-06 17:59) e `ce943d8ec` (17:34). L'audit in parte lo dice, ma
   l'effetto complessivo li fa sembrare aperti.
4. Non verificabili da qui: "142 eccezioni strutturali in BrainRust",
   "81/350 campi YAML senza riferimenti", i numeri del DB Master 51
   (host remoto), lo stato del disco al 98% del 6/12.

Nessun ticket esistente copriva `youtube.upload` (1/67 riusciti):
l'audit ha ragione a segnalarlo come buco.

## Verifica claim per claim

| # | Affermazione dell'audit | Verdetto | Evidenza / nota |
|---|---|---|---|
| 1 | `script.generate`: 90 OK / 106 FAILED / 64 CANCELLED in ~73 h | **VERO** | Ora 91/106/64; il 91° è il job live completato alle 09:10 |
| 2 | 1.204 job totali, range 2026-12-04 07:48 → 2026-12-07 08:37 | **VERO** | `jobs` = 1204 righe |
| 3 | `clip.render` 300 OK / 161 FAILED / 3 CANCELLED | **VERO** | esatto |
| 4 | `youtube.upload` 1 OK / 60 FAILED / 6 CANCELLED (1,5%) | **VERO** | esatto; 67 job tra 14:01 e 15:34 del 6/12 |
| 5 | `youtube_clip.extract` 32/8, `media.stock` 1/5, `asset.text.materialize` 337/5/1 | **VERO** | esatto |
| 6 | Flow efficiency 569,8 / 2.167,6 min = 26,3% | **VERO** | 1442,1 min FAILED+CANCELLED = 66,5% |
| 7 | `script.generate` FAILED per stage: PUBLISHING 34 / 353,6 m, SCENE_TEXT 46 / 213,4 m, RENDERING 12 / 133,9 m, AUDIO 14 / 58,0 m | **VERO** | identico, inclusi i 46,6% dello spreco |
| 8 | Word budget 25x / 108,1 m | **VERO ma storico** | ultimo 2026-12-05 22:43, prima del fix ticket 01 |
| 9 | Sottotitoli/.ass 15x / 178,6 m | **VERO ma storico** | ultimo 2026-12-06 13:46, prima di `ce943d8ec` (17:34) |
| 10 | `chronon3d/IPC` 7x, 124/161 `clip.render` con `ipc dial` | **VERO ma storico** | IPC tra 14:43 e 15:59; fix `913f189e1` alle 17:59 |
| 11 | `master_asset_bridge` 7x / 47,7 m, ticket #26 | **VERO ma risolto** | ticket #26 RISOLTO il 7/12; r17b è l'evidenza |
| 12 | Stock binding 3–8x / 36,7–47,3 m, ticket #03 | **VERO ma risolto** | #03 RISOLTO; `stockPoolDriveFileID` è in `HEAD` di VeloxEditiingg (`38b16ad8`) |
| 13 | 1 fail da 38,5 m `INCOMPLETE_RENDER_SET: expected=43 successful=43 failed=2` | **VERO** | esatto |
| 14 | 2 fail tardivi per 10 ms e 17 ms di scarto | **VERO** | 14,9 m e 14,5 m |
| 15 | `job_checkpoints` = 0 righe | **VERO** | tabella vuota; flag `SCRIPT_ARTIFACT_CHECKPOINT_*` non impostati in systemd |
| 16 | `dead_letter_jobs` 687, `outbox_events` 1.399 tutte completed | **VERO** | ora 1400 completed |
| 17 | `jobs.db` 318 MB, `job_results` 3.091 righe / 151,5 MB | **VERO** | ora 333,3 MB e 3.093 righe / 155,9 MB |
| 18 | `api_requests.db` 235 MB, 38.514 op, 23.606 stage, 4.363 snapshot | **VERO** | ora 248,9 MB, 38.524 / 23.619 / 4.364 |
| 19 | 10 tabelle vuote nell'osservabilità, 8 in `jobs.db` | **VERO** | conteggio esatto |
| 20 | `media.db` 0 B, `pipelinegen.db.sqlite` 16 KB fermo al 18/11 | **VERO** | `.sqlite-wal` presente, ma base ferma |
| 21 | r17b: scene_analysis 171,2 s con 6/6 cache miss | **VERO** | 171.204 ms; 6 op `nlp/extract`, `cache_hit=0`, somma 319,2 s |
| 22 | r17b: prepare_join 100,6 s di pura attesa | **VERO** | 100.609 ms `join_barrier` |
| 23 | r17b: TTS 72,9 s, 6 scene in parallelo | **VERO** | 72.905 ms; la scena più lenta 65,9 s |
| 24 | r17b: 35/74 segmenti ri-encodati per `source_decoder_configuration`, 175,3 s | **VERO** | `encode_ms=175.299`; 35 finestre `encode`, 33 `cache`, 5 `copy`, 1 `derived` |
| 25 | r17b: handoff 68,5 s, attesa remota 40,1 s, download 37,4 s, encode 0, 33 poll, lag 2,1 s | **VERO** | identico |
| 26 | Catena r12→r17b: 1.890 s falliti + 401,2 s buoni = 17,5% del tempo macchina | **VERO** | 377,7+544,8+244,3+369,6+353,6 = 1890,0 s |
| 27 | Job live `0e9c9ef5`: 15m07s in voiceover, retry 528 s vs 72,9 s (7,2×) | **VERO** | timeout 08:52:46, retry 08:52:52→09:01:40; poi SUCCEEDED alle 09:10 |
| 28 | Swap 87,5%, GPU 0%, 8+ `cc1plus`, TTS 769% | **VERO** | Oggi swap 100% (4,0/4,0 GiB), GPU 0%, 8+ `cc1plus`, TTS 529% |
| 29 | Chronon3d 32 GB (23 build + 5,8 vcpkg) | **VERO** | 33 GB totali; 23 GB build, 5,8 GB vcpkg |
| 30 | refactored 15 GB, `data/` 5,3 GB | **VERO** | 16 GB e 5,6 GB |
| 31 | ~410 MB di binari sciolti nella root di `refactored/` | **VERO** | 409,5 MB (admin 86M, rehydrate 60M, scripts.test 44M, …) |
| 32 | `.r15-build` 256M, `.pg-fixbuild` 255M, `.trash` 79M | **VERO** | esatto |
| 33 | `/var/tmp` ~4,2 GB, 4 MP4 orfani da 1,24 GB | **VERO** | 4,3 GB; 3 `pipelinegen-final` + `gratteri-r9` |
| 34 | 7.059 file sorgente non-test su 5 repo | **PARZIALE** | 3126 Go refactored + 1367 Velox + 359 RenderingGen + 1832 C++ Chronon3d sono esatti; BrainRust ha 754 `.rs` (637 in `src/`), non 375: il totale 7.059 non è riproducibile |
| 35 | 2.587 `_test.go` in refactored | **VERO** | ora 2.619 |
| 36 | 70 marker fallback/legacy/compat/deprecated in `finaljob/` | **VERO** | 70 esatti |
| 37 | Deadcode baseline `MAX=211` | **VERO** | `check-deadcode-baseline.sh:31` |
| 38 | `config.yaml` 481 righe | **VERO** | esatto |
| 39 | 196 script, 63 Python | **VERO** | esatto |
| 40 | 2.642 JSON / 1,4 GB in `ops/jobs`, 143 directory | **VERO** | esatto |
| 41 | `youtube.upload`: 23×429 sui target, 21×409 idempotenza, 6×429 presign | **VERO** | 38 risposte 429 totali, di cui 23 sui target e 6 sul presign |
| 42 | RenderingGen 3 commit locali non pushati | **SUPERATO** | `0 0` rispetto a `origin/main`; `6438536`, `695d5bd`, `1b5ef32` sono pushati |
| 43 | VeloxEditiingg 7 commit indietro con modifiche locali | **FALSO/OUTDATED** | 0 ahead / 0 behind e 0 file modificati; i fix sono in `HEAD` |
| 44 | Ticket #03 e #26 aperti | **FALSO/OUTDATED** | entrambi RISOLTI nel repo il 7/12 |
| 45 | 954 ticket markdown | **IMPRECISO** | 833 attivi (1382 includendo gli snapshot) |
| 46 | 142 eccezioni strutturali in BrainRust | **NON VERIFICABILE** | nessun riferimento trovato in `BrainRust/docs` o negli script |
| 47 | 81/350 campi YAML senza riferimenti | **NON VERIFICABILE** | misura di un audit precedente, non riprodotta |
| 48 | Master 51: DB 8,39 GB, 676 QUARANTINED, 8.362 DELETED, 1.406 FK | **NON VERIFICABILE** | host remoto `51.91.11.36`; serve verifica dedicata (ticket 15) |
| 49 | Disco al 98% il 6/12 con 7,7 GB liberi | **NON VERIFICABILE** | dato storico; alle 11:05 del 7/12: 234/319 GB (77%, 72 GB liberi) — in crescita |
| 50 | Voce Remy `fr-FR` usata per l'italiano | **VERO** | `config.yaml:214` primaria `fr-FR-RemyMultilingualNeural`; fallback `it-IT-DiegoNeural` alla riga 461 |
| 51 | Immagini entità con `semantic_score` fisso 0,75 a VLM spento | **VERO, ma dichiarato** | `entity_image_resolver.go:439-454`; è una scelta documentata ("too slow"), non un bug nascosto |

**Piano operativo:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — per ogni
problema: come risolverlo, come completarlo, comando di verifica, dipendenze e
stima. I ticket sotto restano la specifica dettagliata.

## Ticket aperti da questo audit

I ticket chiusi si spostano in [`archive/`](archive/) (oggi 05, 06, 09, 10, 11 e 13): restano
come prova e smettono di contare come lavoro aperto. Quelli sotto coprono
**solo i problemi ancora aperti o non tracciati**.
Dove esiste già un ticket, l'audit viene mappato su quello invece di
duplicarlo. Gli SHA citati sono commit su `origin/main` di PipelineGen
(2026-12-07): il `.gitignore` di root vive nel repo VeloxEditing (`01816a1e`).

| # | Ticket | Priorità | Spreco | Stato |
|---|---|---|---|---|
| 01 | [01-build-contention-nodo-produzione.md](01-build-contention-nodo-produzione.md) | **P0** | Attese + potenziale inutilizzato | INSTALLATO SULL'HOST (slice + drop-in + `TasksMax=256`) E COMMITTATO (`f8a209bfe`: `scripts/build-isolated.sh` + `ops/systemd/`); restano payload live, swap e 24 h |
| 02 | [02-youtube-upload-instaedit-429-409.md](02-youtube-upload-instaedit-429-409.md) | **P0** | Difetti (89,6% fail) | COMMITTATO (`62106c09d`; 4 test nuovi, da 7 a 11); il Producer esegue il fix da `d1b758a65` (12:04:45Z), restano deploy Master/Worker e replay dei 60 job falliti |
| 03 | [03-fix-non-committati-non-distribuiti.md](03-fix-non-committati-non-distribuiti.md) | **P0** | Rilavorazione / consegna | APERTO — `refactored` è a `0 0` su `origin/main` (`9ffc45161`) e il Producer esegue `9321c9904` pulito; chronon3d è sul binario nuovo dal `12:57:47Z`. Restano il push di `RenderingGen` (`0 2`, token senza accesso), il deploy/replay su Master 51/Worker 57 e la run di produzione |
| 04 | [04-cache-scene-analysis.md](04-cache-scene-analysis.md) | **P1** | Sovra-elaborazione + attese | **RISOLTO** — rerun identico 15:14Z (`ccfa656e`): **6/6 `cache_hit` `store_hit`** (2–3 ms contro 23,2–82,7 s), `scene_analysis` 224,4 → 146,6 s, `prepare_join` 0 ms, `SUCCEEDED` 492,2 s (−18,3% wall); il residuo è latenza catalogo (drive-locale 03), non NLP |
| 05 | [05-avcc-profilo-canonico-unico.md](archive/05-avcc-profilo-canonico-unico.md) | **P1** | Sovra-elaborazione | RISOLTO (2026-12-08), **ARCHIVIATO** — warning se non misurato, rifiuto se incompatibile, pool strict; metrica `finaljob_copy_miss_reason_total` + alert; run `encode=0` certificata: 61/61 segmenti copy, output reale su Drive |
| 06 | [06-checkpoint-resume-per-fase.md](archive/06-checkpoint-resume-per-fase.md) | **P1** | Rilavorazione | CHIUSO, **ARCHIVIATO** — flag dual-write/resume attivi (`40-artifact-checkpoints.conf`, 12:04 UTC); `job_checkpoints` 105 righe audio in `data/media/media.db.sqlite`; kill-test certificato (retry a PUBLISHING_DOCUMENTS: 0 nuove chiamate testo/TTS/traduzione, < 60 s) |
| 07 | [07-preflight-dry-run-final-job.md](07-preflight-dry-run-final-job.md) | **P1** | Difetti tardivi | PARZIALE — dry-run del piano all'hand-off; replay r12–r16 **4/5 rifiutati** (r14 chiuso via provenienza stock nei runtime asset, committato in `67e3a7088`); r13 è un guasto di provider. La rotta preflight non può compilare il piano: il payload r12 non nomina l'asset che è fallito (`grep -c` = 0) |
| 08 | [08-prepare-pre-audio-e-upload-diretto.md](08-prepare-pre-audio-e-upload-diretto.md) | **P1** | Attese + trasporto | APERTO |
| 09 | [09-voce-italiana-nativa.md](archive/09-voce-italiana-nativa.md) | **P1** | Sovra-elaborazione + potenziale | WONTFIX (voce fr-FR), **ARCHIVIATO** |
| 10 | [10-retention-ttl-database.md](archive/10-retention-ttl-database.md) | **P1** | Inventario + sovrapproduzione | RISOLTO (2026-12-08), **ARCHIVIATO** — prima esecuzione del timer osservata alle **03:30:55Z**: 5 righe `job_registry_metrics`, VACUUM `jobs` eseguito, `freelist_count=0`; `db-growth.sh --check` → `check: ok`; il runtime `system.cleanup` riporta `retention_db_0`. Resta solo il trend a 30 giorni (monitoraggio) |
| 11 | [11-pulizia-disco-artefatti.md](archive/11-pulizia-disco-artefatti.md) | **P2** | Inventario | RISOLTO (2026-12-08), **ARCHIVIATO** — binari sciolti in quarantena (120 MB), 13 parziali abbandonati rimossi (1,7 GB), worktree stantio potato; 65 GB liberi, nessun eseguibile > 1 MB nella root. `/var/tmp/pipelinegen` (5,3 GB) è staging del job RUNNING, non residuo |
| 12 | [12-template-payload-e-cartella-drive-unica.md](12-template-payload-e-cartella-drive-unica.md) | **P2** | Movimento + difetti | PARZIALE, COMMITTATO (`622e0a873`) — unicità cartella al preflight; **regola applicata il 2026-12-07**: claim non terminale = 422, claim terminale = warning (i 5/5 v30 ora passano con warning); **template + generatore + nome per SHA-256 committati** (`fda7134ac`), resta l'adozione sui 31 payload esistenti |
| 13 | [13-fonte-unica-ticket.md](archive/13-fonte-unica-ticket.md) | **P2** | Movimento cognitivo | FATTO (`9ef3f0231`), **ARCHIVIATO** — indice + gate CI + snapshot esclusi |
| 14 | [14-verifica-immagini-vlm-off.md](14-verifica-immagini-vlm-off.md) | **P2** | Difetti silenziosi | RINVIATO DI PROPOSITO — richiede decisione prodotto/ML (modello embedding, reference per entità, coda offline, contratto `image_verification`); il 0,75 è pinnato e documentato, nessuna modifica speculativa alla selezione immagini |
| 15 | [15-verifica-master51-remoto.md](15-verifica-master51-remoto.md) | **P3** | Da verificare | VERIFICA — il Master è raggiungibile (HTTPS `health` 200, porta 22 aperta); manca una chiave SSH per copiare il DB (`Permission denied (publickey,password)`) |
| 16 | [16-preflight-canali-non-pubblicabili.md](16-preflight-canali-non-pubblicabili.md) | **P1** | Difetti tardivi | DEPLOYATO (`d1b758a65`) E BLOCCATO: il Master rifiuta la lettura del catalogo con **403 `m2m_scope_rejected`** (manca `social.channels.read` alla chiave M2M), quindi ogni payload con `publishing_targets` risponde 422 senza verificare nulla |

### Problemi già tracciati altrove (nessun nuovo ticket)

- **Passaggi Drive che possono stare in locale** (immagini entità, doppio
  download clip, listing pool senza cache, clip VidRush non-intermedie,
  consegna finale sincrona) →
  [`../drive-locale-20261207/00-INDEX.md`](../drive-locale-20261207/00-INDEX.md),
  aperta il 2026-12-07 con le misure di questo audit (401 `drive_publish`,
  806,3 s, 125,7 MB).
- **GPU lane wait 72%, preparazione in tmpfs, tripla decodifica, finalizer
  doppio** → `RenderingGen/docs/tickets/pipeline-latency-2026-12-05/`
  (`RG-LAT-01`, `RG-LAT-02`, `RG-LAT-03`). Le misure dell'audit vengono da
  `RenderingGen/docs/evidence/pipeline-latency-20261205/measurements.md`,
  che avverte esplicitamente di non citarle come speedup certificato.
- **Difetti già chiusi**: word budget (#01), binding verbatim (#02), pool
  stock (#03, #19), Remy SSML (#05), epilogo (#06), durata (#07), retry
  (#08), cache `.ass` (#09), finestre (#10, #11, #16), job orfano (#13),
  font (#22), stock-only (#23), caption (#24), download SHA (#25),
  asset bridge (#26), griglia frame (#27).
- **Volumi bassi, non ticket**: `youtube_clip.extract` 8 fallimenti su 40
  (80% ok), `media.stock` 5 su 6 (campione troppo piccolo per una causa).

## Stato live al 2026-12-07 15:05 UTC

| Componente | Stato | Evidenza |
|---|---|---|
| Producer 77 | **su `HEAD` pulito, wave Drive → locale dentro** | `/health`: `git_commit 71fca1a0c`, `git_dirty false`, build 15:12:11Z, avviato 15:12:40Z, `binary_sha256 79081c23…` (deploy `15:12Z`); `origin/main` = `71fca1a0c` (`0 0`) |
| Daemon chronon3d | **sul fix strutturale** | `/usr/local/bin/chronon3d_cli` mtime `2026-12-07 11:51:02Z` (posteriore al commit `9d3db8485`, 09:55:37Z); servizio riavviato `12:57:47Z`, `NRestarts=0` |
| Worker RenderingGen | **aggiornato, senza traffico** | `/usr/local/bin/renderinggen` mtime `12:25:01Z`, processo riavviato `12:57:53Z` (`gpu_lanes=1 admission_lookahead=1`); RG-LAT-01/02/03 e pin del backend nel binario; **zero** `render_segment` da allora → replay di RG-LAT-03 impossibile, non "in attesa" |
| Master 51 / Worker 57 | **distribuiti, non raggiungibili da qui** | VeloxEditiingg `d62c5cd6` (`0 0`): Master `71e2936b` (digest `e4cbe03e…61c9`), Worker `1f39a3f5`, Level-D smoke 11:24Z; `curl` diretto da 77 ancora in timeout (ticket 15) |
| Git | **4 repo su 5 a `0 0`** | `refactored`, `BrainRust`, `Chronon3d`, `VeloxEditiingg` puliti e allineati; `RenderingGen` `0 2` (`6d4badb`, `bcdca88`): il token in `~/.git-credentials` autentica PipelineGen ma non RenderingGen, quindi il push chiede credenziali (ticket 03) |
| Job di oggi (08:00+) | 4 `script.generate`: `0e9c9ef5` SUCCEEDED 32,6 min, `288723ad` FAILED 45,6 min (`PROVIDER_TIMEOUT`), `9c79a502` **SUCCEEDED 10,0 min sul binario della wave** (cold cache), `ccfa656e` **SUCCEEDED 8,2 min, 6/6 cache hit** | `jobs.db` in sola lettura; le ultime due sono l'evidenza live di [drive-locale](../drive-locale-20261207/00-INDEX.md) e del ticket 04 |
| Disco | 235/319 GB (77%), 71 GB liberi | `df -h /`; `/var/tmp` 4,3 GB, `Chronon3d/build` 23 GB |

## Cosa non ho verificato

- I numeri del DB Master 51 e lo stato di Worker 57 (host remoti).
- Le "142 eccezioni strutturali" di BrainRust: la cifra non è rintracciabile
  nel repository.
- I "375 file `.rs`" di BrainRust: il conteggio reale è 754 (637 in `src/`),
  quindi anche il totale di 7.059 file sorgente non è confermato.
- La mappa "81/350 campi YAML": era una misura di un audit precedente.
- Il picco disco al 98% del 6/12: dato storico, non ricostruibile.
- La qualità percettiva dei video (immagini sbagliate, voce francese):
  verificata solo la parte strumentale (config, score, metadati).

## Ordine di esecuzione consigliato

1. **03** (fatto il commit della wave e il rebuild del Producer; resta il
   deploy di Master/Worker) — sblocca tutto il resto e rende reali i ticket
   02, 10, 12 e 16 sui servizi remoti.
2. **01** (isola le build) — slice e script sono committati (`f8a209bfe`);
   restano l'uso effettivo, il payload live e la prova swap/24 h.
3. **02** (upload InstaEdit) — deploy Master/Worker + replay dei 60 job
   falliti; il codice è committato e il Producer lo esegue.
4. **07** (preflight dry-run) + **06** (checkpoint) — ferma lo spreco dei
   fallimenti tardivi.
5. **05** (avcC) — taglia i ~350 s di ri-encoding per run riuscita; **04
   (cache NLP) è chiuso**: −110 s di wall sul rerun identico.
6. **08** — latenza longform. (**09** non è in coda: WONTFIX, la voce resta
   `fr-FR` perché l'operatore la trova migliore dell'italiana nativa.)
7. **10**, **11**, **12**, **13**, **14** — igiene operativa e difetti silenziosi.
8. **15** — verifica remota, prima di aprire remediation sul Master.
