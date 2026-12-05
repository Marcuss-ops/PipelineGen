# Ticket errori job video Contorno — 2026-12-04

Ogni job fallito ha un ticket Markdown individuale. I job v8/v9 sono falliti a
`RENDERING_VIDEO` per le tracce sottotitoli; il v10 arresto è fallito a
`GENERATING_SCENE_TEXT` (ticket 19). I v10/v11 hanno completato il render
tecnico, ma il formato editoriale non corrispondeva alla compilation richiesta
(ticket 22); il v11 arresto ha anche un problema di groundedness (ticket 21).
Le 6 clip con ASR misdetected sono state riparate in `it` (ticket 44 e 45).

**Trilogia De Gennaro / Contorno / Riina — consegna finale delle 19:49:**

- V1 “Ultimi momenti di De Gennaro”: `job_1796411968558849177_aea3a68d`,
  36:39 — [Drive](https://drive.google.com/file/d/1zS94tIHmIu9JXLuJWCzku_GNt3u0T5RQ/view).
- V2 “Contorno e i nuovi video”: `job_1796412624023136280_cf48e287`, 35:29 —
  [Drive](https://drive.google.com/file/d/1q1uIPVtfrV-RnrYaWTcFU68joCkg3WXK/view).
- V3 “Figlio di Riina”: `job_1796411165880532388_8706a69b`, 36:05 —
  [Drive](https://drive.google.com/file/d/1kpoumM3utqxgG5wFJMcxy1IA2qVoMADP/view).

Tutti in `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`, dentro la forbice 35–50 minuti.
Le versioni precedenti di V1 (34:08) e V2 (34:52) restano nella cartella ma
sono superate; il file V3 è stato sovrascritto nello stesso ID Drive. Dettagli
in `trilogy-20261204/jobs.json`.

**Consegne 2026-12-04:**

- **14:23** — “Totuccio Contorno — il rientro e l’arresto del 1989” (arresto
  v2e), job `job_1796393655777275235_69f7167a`: [file
  Drive](https://drive.google.com/file/d/1-3x2a5qctIdRKG9jJAznQQF8XfDNog75/view?usp=drivesdk),
  35:05, 728 MB.
- **15:25** — compilation “carte” v2h, job
  `job_1796397244239700472_0b90bfa2`: audio 2.121.892 ms (35:22), sottotitoli
  burn-in, clip 13 sostituita con `yt_4IpB8dN6p9Y_13_25_v1` (ticket 33).
  **Nessun job “carte” resta da lanciare.**

**Infrastruttura:** due build nello stesso giorno.

- `7addd0c25` (sha256 `f695d4d9…`, `git_dirty:false`, riavvio 16:32): albero
  pulito con le sei correzioni strutturali.
- build attiva delle **18:35:08**, commit `7def5eb0e` più le patch non
  committate del working tree (ticket 41, 42, 43), sha256
  `3d922b90…452279`, `git_dirty:true`; `/health` riporta gli stessi valori.
  È il binario su cui girano V1-v6, V2-v5 e V3-v6.

La retention objectstore è disattivata in modo **persistente** in
`/etc/pipelinegen/objectstore.env` e il container è stato ricreato dai soli
compose versionati (ticket 27); il pin resta opzionale con l’immagine nuova.

**Carte:** storia dei tentativi, non più un job da lanciare. Il v2d è fallito
per timeout TTS e retry senza scena 0 (ticket 29/30); il v2e ha superato il
voiceover con il fallback Diego (ticket 31) ma è caduto in `COMPILING_AUDIO`
sulla clip 13 (ticket 32); il v2f ha corretto l’audio ed è stato rifiutato in
`PUBLISHING_DOCUMENTS` per 105.541 ms contro 106.000 ms (ticket 33); il v2g ha
avuto un nuovo timeout TTS (ticket 34); il v2h è stato pubblicato alle 15:25.

## Ticket

- [01-v1-outro-350words.md](01-v1-outro-350words.md)
- [02-v2-narration-100words.md](02-v2-narration-100words.md)
- [03-v2b-outro-500words.md](03-v2b-outro-500words.md)
- [04-v1c-no-segments.md](04-v1c-no-segments.md)
- [05-v2d-outro-250words.md](05-v2d-outro-250words.md)
- [06-v4-minimo-65-su-70.md](06-v4-minimo-65-su-70.md)
- [07-v4-minimo-65-su-70-carte.md](07-v4-minimo-65-su-70-carte.md)
- [08-v5-minimo-65-su-70.md](08-v5-minimo-65-su-70.md)
- [09-v5-minimo-65-su-70-carte.md](09-v5-minimo-65-su-70-carte.md)
- [10-v6-minimo-65-su-70.md](10-v6-minimo-65-su-70.md)
- [11-v6-minimo-65-su-70-carte.md](11-v6-minimo-65-su-70-carte.md)
- [12-v7-minimo-120-su-165.md](12-v7-minimo-120-su-165.md)
- [13-v7-minimo-120-su-165-carte.md](13-v7-minimo-120-su-165-carte.md)
- [14-v8-caso-clip-senza-traccia-sottotitoli.md](14-v8-caso-clip-senza-traccia-sottotitoli.md)
- [15-v8-arresto-clip-senza-traccia-sottotitoli.md](15-v8-arresto-clip-senza-traccia-sottotitoli.md)
- [16-v8-intro-muto-sottotitoli.md](16-v8-intro-muto-sottotitoli.md)
- [17-v9-carte-sottotitoli-disabled.md](17-v9-carte-sottotitoli-disabled.md)
- [18-v9-arresto-sottotitoli-disabled.md](18-v9-arresto-sottotitoli-disabled.md)
- [19-v10-arresto-paragrafo-non-valido.md](19-v10-arresto-paragrafo-non-valido.md)
- [20-v10-carte-narrazione-ripetitiva.md](20-v10-carte-narrazione-ripetitiva.md)
- [21-v11-arresto-narrazione-non-affidabile.md](21-v11-arresto-narrazione-non-affidabile.md)
- [22-v10-v11-formato-compilation-errato.md](22-v10-v11-formato-compilation-errato.md)
- [23-v2-epilogo-sotto-il-minimo.md](23-v2-epilogo-sotto-il-minimo.md)
- [24-v2b-epilogo-sotto-il-minimo.md](24-v2b-epilogo-sotto-il-minimo.md)
- [25-v2c-epilogo-sotto-il-minimo.md](25-v2c-epilogo-sotto-il-minimo.md)
- [26-v2d-limite-segmenti.md](26-v2d-limite-segmenti.md)
- [27-objectstore-pin-non-attivo.md](27-objectstore-pin-non-attivo.md)
- [28-v2d-audio-window-11ms.md](28-v2d-audio-window-11ms.md)
- [29-tts-timeout-25s-carte.md](29-tts-timeout-25s-carte.md)
- [30-retry-scene-0-missing.md](30-retry-scene-0-missing.md)
- [31-remy-language-mismatch-carte-v2e.md](31-remy-language-mismatch-carte-v2e.md)
- [32-carte-v2e-audio-window-clip-13.md](32-carte-v2e-audio-window-clip-13.md)
- [33-carte-v2f-localized-duration-final-job.md](33-carte-v2f-localized-duration-final-job.md)
- [34-carte-v2g-tts-fallback-timeout.md](34-carte-v2g-tts-fallback-timeout.md)
- [35-v1-titolo-ospedale-non-supportato.md](35-v1-titolo-ospedale-non-supportato.md)
- [36-v2-titolo-contorno-uccide-non-supportato.md](36-v2-titolo-contorno-uccide-non-supportato.md)
- [37-v3-figlio-riina-reazione-non-esiste.md](37-v3-figlio-riina-reazione-non-esiste.md)
- [38-trilogia-limite-50-segmenti.md](38-trilogia-limite-50-segmenti.md)
- [39-trilogia-tts-chunk-timeout-25s.md](39-trilogia-tts-chunk-timeout-25s.md)
- [40-v3-epilogo-sotto-minimo.md](40-v3-epilogo-sotto-minimo.md)
- [41-trilogia-intro-finestra-render-fixed-media.md](41-trilogia-intro-finestra-render-fixed-media.md)
- [42-trilogia-fixed-clip-17ms-shortfall.md](42-trilogia-fixed-clip-17ms-shortfall.md)
- [43-trilogia-outro-silenzio-finestra-12s.md](43-trilogia-outro-silenzio-finestra-12s.md)
- [44-backfill-lingua-rilevata.md](44-backfill-lingua-rilevata.md)
- [45-backfill-lingua-forzata-e-nil-source.md](45-backfill-lingua-forzata-e-nil-source.md)
- [46-tts-detect-language-dtype.md](46-tts-detect-language-dtype.md)
- [47-generate-bypassa-gate-semantico-preflight.md](47-generate-bypassa-gate-semantico-preflight.md)
- [48-trilogia-epilogo-target-150-minimo.md](48-trilogia-epilogo-target-150-minimo.md)
- [49-saviano-reagisce-titolo-non-supportato.md](49-saviano-reagisce-titolo-non-supportato.md)
- [50-stock-pool-file-non-indicizzato.md](50-stock-pool-file-non-indicizzato.md)
- [51-saviano-epilogo-sotto-target-150.md](51-saviano-epilogo-sotto-target-150.md)
- [52-epilogo-stock-clip-4s-in-loop.md](52-epilogo-stock-clip-4s-in-loop.md)
- [53-epilogo-eco-istruzioni-source-text.md](53-epilogo-eco-istruzioni-source-text.md)
- [54-stock-pool-failure-late-publishing.md](54-stock-pool-failure-late-publishing.md)
- [55-payloadlint-target-words-wide-saviano.md](55-payloadlint-target-words-wide-saviano.md)

**Numerazione:** i ticket 44, 45 e 46 sono i precedenti 20, 23 e 26
(backfill ASR e dtype TTS), rinumerati perché quei prefissi erano duplicati
con `20-v10-*`, `23-v2-*` e `26-v2d-*`; i ticket 47-55 sono nuovi (47 gate
semantico, 49-55 consegna Saviano). I riferimenti nei ticket 25/38/44/45 e nel
README della bonifica DB sono stati aggiornati.

## Correzioni strutturali di codice — 2026-12-04

I sei difetti ricorrenti sono stati corretti alla radice: i job v2e/v2h restano
le consegne, queste patch eliminano i workaround nei payload.

1. **Retry senza scena 0** (ticket 30) — `runner_scene_text_snapshot_replay.go`:
   il retry che riusa lo snapshot pre-TTS lo ripopola nel coordinator della
   nuova attempt (stessa preparazione di `emit`) prima di
   `scene_ready_wait`. Test: `runner_scene_text_snapshot_replay_test.go`.
2. **Gate lingua TTS** (46/29/31/34) — `scripts/bridges/edge_tts_bridge/server.py`
   decodifica solo i primi 10 s a 16 kHz (`_language_sample`) e passa
   l'ndarray a `detect_language`; il fallback legacy trascrive lo stesso
   campione, mai il file intero. I 422 restano non-retryable lato Go
   (`ErrSynthesizeRejected` → `PipelineError{Retryable:false}`), quindi non si
   moltiplica più 3×3. Test: `test_tts_language_detection_sample.py`,
   `test_tts_language_gate.py`.
3. **Durate clip fisse** (28/32/33/42) — `resolveFinalJobFixedMediaAsset`
   confronta la durata resa con la finestra richiesta/probata
   (`requestedDurationMS`), non con il `duration_ms` arrotondato del catalogo,
   e pubblica la durata certificata della resa. Il builder assorbe inoltre
   sull'ultima clip il residuo di frame/pacchetto entro 50 ms (ticket 42).
   Test: `final_job_fixed_clip_duration_test.go`,
   `final_job_fixed_clip_shortfall_test.go`.
4. **Sottotitoli disabled / NO_SPEECH** (16/17/18) — `ensureDatabaseSubtitles`
   non viene più chiamato quando `subtitles.enabled=false`; su fixed media un
   ASR senza parlato produce un render pulito. Chiuso anche il seam che rendeva
   `OnRenderReady` morto: `LocalizationService.Localize` ora propaga
   `OnRendered`, quindi il runner vede l'artefatto RENDERED certificato prima
   della pubblicazione. Verificato con
   `go test ./internal/app/wiring/localizedrender ./internal/capabilities/localization`.
5. **Font objectstore** (27) — `ensureBundledFontObjects` ri-carica dal bundle
   locale ogni font canonico assente dal CAS, una volta per processo. In più la
   retention è stata spenta in modo persistente e il container ricreato senza
   l'override in `/tmp`; il pin (`OBJECTSTORE_PINNED_KEYS`) resta opzionale con
   l'immagine nuova. Test: `queue_asset_prefetch_font_heal_test.go`.
6. **Groundedness e formato compilation** (20/21/22) —
   `gencore.repeatedIncipitIndexes` rifiuta incipit identici tra scene adiacenti;
   `payloadlint -mode=compilation` verifica cutaway `no_voiceover`, raccordi
   15–35 parole, `subtitles.enabled: true` e grid attiva; il template canonico
   è `ops/jobs/canonical/compilation-reference-20261204.json`.
   Test: `segment_validation_incipit_test.go`, `cmd/payloadlint`.

**Deploy e dati (2026-12-04 16:31–16:35):** binario ricostruito da albero
pulito (`make build-server`) e servizio riavviato con identità verificata
(`sha256(/proc/<pid>/exe) == sha256(bin/pipelinegen)`); objectstore ricreato
con retention spenta; 18 `duration_ms` riallineati con `ffprobe` in
`pipelinegen_media.media_assets` (script e rollback in `data/maintenance/`).

Restano operativi (non di codice): la pulizia delle trascrizioni ASR storiche
nel DB. I tre ticket chiusi come "live rerun pending" (16/17/18) sono stati
chiusi il 2026-12-05: correzione coperta dai test e rerun live superato dalle
consegne v2e/v2h e dalla trilogia, che hanno sostituito quei payload.


## Trilogia 2026-12-04 — tre nuovi video

Costruita in `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/` con tre
payload separati: ultimi momenti di De Gennaro (V1), nuovi video/intercettazioni
su Contorno (V2) e le parole di Salvo Riina (V3). Ogni video ha 16 clip con
audio originale seguite da una micro-descrizione di 15–35 parole, 18 parti di
epilogo e 5 estratti intro. Sovrapposizione clip: V1∩V2 6,2%, V1∩V3 0%,
V2∩V3 0% (limite 30%). Stime: 38,9 / 38,0 / 39,6 minuti. `payloadlint
-mode=compilation` e preflight live passano su tutti e tre (`ok:true`, 22 clip).
Le avvertenze sui titoli non supportati sono nei ticket 35–38.

### Sequenza dei fallimenti

| Quando (UTC) | Job | Fase | Causa | Ticket |
| --- | --- | --- | --- | --- |
| 17:04 | V1 `job_1796403360911876426_ff973d51` | `GENERATING_SCENE_TEXT` | timeout TTS chunk 25 s | 39 |
| 17:16 | V3 `job_1796403487681950406_afb1c273` | `GENERATING_SCENE_TEXT` | epilogo 114 < 120 parole | 40 |
| 17:21 | V1, V3 | `PUBLISHING_DOCUMENTS` | intro 46 s / 13 s invece di 9 s | 41 |
| 17:38 | V3 `job_1796405895652432103_7a310181` | `PUBLISHING_DOCUMENTS` | clip fissa 17 ms più corta | 42 |
| 18:00 e 18:18 | V1-v4/v5, V2-v3/v4, V3-v4/v5 | `PUBLISHING_DOCUMENTS` | outro 14 s / 53 s contro render 12 s | 43 |

Dopo il deploy delle 18:35 (ticket 42/43 compilati) i tre video sono stati
reinviati come V1-v6, V2-v5 e V3-v6; sono arrivati a 34:08 / 34:52 / 31:57,
sotto il minimo di 35 minuti. Il giro finale ha alzato l'epilogo a 150 parole
(220 per V3) e, dopo il fix della finestra autoriale nel final job (ticket 41,
follow-up), ha consegnato 36:39 / 35:29 / 36:05. Il dettaglio dei giri e dei
fallimenti è in `trilogy-20261204/jobs.json`; i fallimenti testo sono nel
ticket 48.

## Ticket 41 — finestra render fixed-media (intro 9 s)

**Causa**: il fan-out fixed-media inviava il render localizzato senza
`MaxDurationMS`; il worker renderizzava la clip intera (V1 46 s invece di 9 s,
V3 13 s invece di 9 s) e il final job rifiutava il render in
`PUBLISHING_DOCUMENTS`.

**Fix**: `runner_fixed_render.go` imposta `MaxDurationMS: clipDurationMS` su
ogni unità; test `TestLaunchFixedMediaRenders_DispatchesEveryClipPerLanguage`
asserisce la finestra per unità. Binario `7def5eb0e` (SHA-256 `6d055641…95279`)
distribuito e servizio riavviato alle 17:44.

**Reinvio**: V1 `job_1796405893153237994_892c1d3c` (poi fallito per Ollama
transitorio), V2 `job_1796405894301490945_fbf6854c`,
V3 `job_1796405895652432103_7a310181`. Cartella Drive di consegna:
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`. Questi tre invii sono poi caduti sui
difetti 42 e 43.

## Ticket 42 — clip fissa 17 ms più corta del canonico

`appendFixedSegment` pretendeva `remainingMS == 0` dopo aver sommato clip
arrotondate a frame/pacchetto: un render da 11.983 ms su una finestra di
12.000 ms falliva l'intero final job con `fixed scene "clip-originale-01" clips
are 17ms shorter than its canonical duration`. Ora la scena non richiede più
video di `localScene.DurationMS`, `requestedWindowMS` è limitato al residuo e
l'ultima clip fissa assorbe uno shortfall fino a
`finalJobFixedClipDurationToleranceMS` (50 ms). Test:
`final_job_fixed_clip_shortfall_test.go` (assorbe 17 ms, rifiuta 100 ms).

## Ticket 43 — outro muto: 12 s contro 14/53 s

`RebuildFixedMediaTiming` calcolava la finestra dalla clip fisica intera anche
per le sezioni `audio_mode: "silence"`, che non hanno audio intent: l'outro
portava 14 s (V1/V2) o 53 s (V3) nella timeline, mentre il render era limitato
ai 12 s autoriali dal ticket 41, e il final job lo rifiutava. Ora
`FixedPlayback.SourceOutMS` sigilla la finestra anche sulle scene silenziose
(`SourceOutMS = 0` resta "clip completa") e il builder non richiede più video
di quanta ne copra la scena. Test: `audio_prepare_fixed_timing_test.go` (12 s
onorati, 53 s conservati senza finestra esplicita).

## Ticket 47 — `/generate` non applica il gate semantico del preflight

`POST /api/script/preflight` appende `payloadcheck.SubmissionErrors(env)`
(`handler_preflight.go`), mentre `bindGenerateEnvelope`
(`handler_generate_request.go`) esegue solo decode stretto, campi ritirati e
`PayloadValidator`. Un payload con `target_words=650` su `gemma4:e4b` era
quindi rifiutato con 422 dal preflight ma accettato da `/generate` (caso Al
Bano `job_1796407248770154433_50d9bded`). **Risolto** in `d9f2c7dfd`:
`bindGenerateEnvelopeForSubmit` applica `payloadcheck.SubmissionErrors` e
restituisce 422 `SEMANTIC_VALIDATION_FAILED` prima di creare il job; il
preflight mantiene il suo report. Test in
`handler_generate_semantic_gate_test.go`; binario
`saviano-20261204-semanticgate`.

## Bonifica DB ASR + gate canonico — 2026-12-04

- **DB**: 209 righe di transcript inaffidabili messe in quarantena
  (`is_current=0`, nessuna cancellazione) su 26 asset; 22 originali sotto la
  soglia di confidenza 0,65, 4 trascrizioni errate documentate, 183 traduzioni
  derivate. Backup CSV, manifest con motivazione, script idempotente e rollback
  in `ops/jobs/de_gennaro_contorno_20261204/db-cleanup-20261204/`.
  Verifica: 0 originali correnti sotto 0,65, 0 righe correnti con testo errato,
  totale righe invariato (10.024).
- **Codice**: gate `gencore/source_text_canonical.go` applicato prima
dell'iniezione nel prompt. `source_text` corrotto (UTF-8 non valido, caratteri
di controllo, mojibake, placeholder, marcatori `system:`/`assistant:`,
ripetizioni degeneri) fallisce chiuso; i transcript di evidenza sotto 10
parole vengono omessi. Test: `source_text_canonical_test.go` (7 test, tutti
verdi).

## Saviano / Contorno / De Gennaro — 2026-12-04

Nuova compilation singola sul caso De Gennaro, costruita sulle analisi di
Roberto Saviano (`yt_xZBdMoRjtKs`) e su quattro clip d'archivio
Contorno/De Gennaro.

- Job finale: `job_1796416392025426393_5e7290f1`, **SUCCEEDED 36:02**,
  [Drive](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view).
- 5 intro con audio originale, 16 clip + 16 micro-descrizioni, 18 parti di
  epilogo con target 150 parole (min 80), coda muta da 12 s; 50 segmenti. Il
  job ha prodotto 83–109 parole per parte, media 94,3 (ticket 51).
- **Epilogo stock**: 18 clip diverse da 4 s, indicizzate, una per parte, dalla
  cartella De Gennaro `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`; il clip da 4 s
  viene ripetuto dentro la parte da 33–46 s (ticket 52).
- Il primo giro `job_1796415375126587576_d1e0a41e` è fallito in
  `PUBLISHING_DOCUMENTS` perché il pool shuffle scelse un file Drive non
  indicizzato (ticket 50); il fallimento è arrivato dopo l'85% del render
  (ticket 54); il v2 usa binding concreti.
- **Problemi residui e stato**: epilogo sotto target (51, risolto nel codice),
  clip stock 4 s in loop (52, accettato con piano per il prossimo video),
  meta-commentary (53, risolto), fallimento tardivo del pool (54, risolto),
  warning `TARGET_WORDS_WIDE` accettato (55). Dettagli nella sezione
  «Chiusura ticket — 2026-12-05».
- Titolo editoriale non supportato: non esiste un video di Contorno che uccide
  De Gennaro e non risulta una reazione registrata di Saviano (ticket 49).
- Binario usato: `saviano-20261204-semanticgate`, sha256
  `4c525ce50581e48630e6d7a04ce35f00bad6c0f2ae7ad39de3b2f3a7e9828f79`;
  include il gate semantico di `/generate` (ticket 47).

## Chiusura ticket — 2026-12-05

Sessione di chiusura del wave Saviano/Contorno. Nessun rerun live è stato
eseguito: le consegne esistenti restano quelle certificate, mentre i difetti di
codice e di payload sono stati corretti e coperti da test.

### Codice

| Area | File | Test | Ticket |
| --- | --- | --- | --- |
| Pool stock fail-closed su preflight e `/generate` | `internal/app/wiring/scriptpreflight/stock_gate.go`, `internal/capabilities/script/handler_preflight.go`, `handler_generate_handler.go`, `internal/platform/postgres/media/asset_store.go` | `handler_preflight_pool_test.go`, `handler_generate_stock_gate_test.go`, `stock_gate_pool_test.go` | 50, 54 |
| Istruzioni/meta-commentary fuori dal parlato | `usecase/gencore/segment_meta_commentary.go`, `engine_prompt.go`, `segment_validation.go` | `segment_meta_commentary_test.go` | 53 |
| Espansione soft-target con fallback | `usecase/gencore/segment_validation.go`, `segment_validation_rules.go` | `segment_soft_target_test.go` | 51 |
| Background fattuale nell'header (batch e streaming) | `usecase/gencore/engine_prompt.go`, `internal/kernel/script/resolved_plan.go` (`PlanBackground`), `internal/app/modules/script/scene_text_generator.go` | `segment_meta_commentary_test.go`, `scene_text_generator_test.go` | 51, 53 |
| Default TTS chunk timeout | `internal/platform/config/types.go`, `config.yaml` | `go test ./internal/platform/config` | 39 |

Note di design:

- Il Producer **non** filtra il pool stock: `TestFinalJobProducerDoesNotOwnStockPlanning`
  vieta la pianificazione stock lato Producer. Il gate risolve invece l'intera
  cartella contro lo stesso registro dell'handoff e rifiuta il submit se un solo
  file video non è certificato. Il pool resta Master-side.
- `/generate` applica lo stesso gate del preflight (lezione del ticket 47): un
  controllo solo-preflight è aggirabile.
- Il filtro delle istruzioni è deterministico e conservativo: rimuove frasi
  direttive/meta, non fatti. «Non esiste alcun video…» e «Le ricostruzioni di
  Saviano» restano contenuto.
- L'espansione soft-target è limitata ai modelli `gemma*e2b/e4b`, scatta solo su
  un draft già valido sotto il 75% del target e non può mai trasformare un job
  valido in un fallimento: in caso di regressione pubblica l'ultimo draft valido.
- Il background segue entrambi i percorsi: nel fan-out batch è il prefisso
  condiviso, mentre nello streaming per-segmento (quello dei job con segmenti
  espliciti) la fonte di piano non può stare in `SourceText` — sostituito dal
  brief — e viaggia in `PlanBackground`, altrimenti l'header perderebbe
  l'unico contesto fattuale. Il prompt resta isolato sul brief
  (`input.SourceText`), il background è contesto aggiuntivo.

### Payload

`ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/build_saviano.py`
è stato riscritto: i 18 `source_text` dell'epilogo sono fatti dichiarativi
(media 39,8 parole), i vincoli negativi sono nel `style`. Il payload è stato
rigenerato; `payloadlint -mode=compilation` passa con i due warning noti
(`CONCURRENCY_PIN_BELOW_DEFAULT`, `TARGET_WORDS_WIDE` con 1404 parole fornite).

### Stato per ticket

- **50, 54** — RESOLVED: gate fail-closed su preflight e submit.
- **51** — RESOLVED (codice): background + espansione soft-target; consegna
  36:02 accettata.
- **52** — ACCEPTED: 18 clip diversi, loop interno noto; prossimo video con
  clip da 30–60 s.
- **53** — RESOLVED: payload a fatti, filtri deterministici, regola di prompt.
- **55** — ACCEPTED: warning noto, aggiornato al payload rigenerato.
- **35, 36, 37, 49** — ACCEPTED: titoli editoriali mantenuti, varianti
  allineate pronte per i metadati YouTube; nessun fatto inventato.
- **38** — ACCEPTED: cap di 50 segmenti confermato come contratto.
- **39** — RESOLVED: default di codice a 90 s, nessun drift col deployment.
- **01–15, 19, 23, 26, 40** — SUPERSEDED: superati dalle consegne v2e/v2h,
  dalla trilogia e dalle correzioni strutturali; gli header non restano più
  aperti.

### Limiti dichiarati

- Nessun rerun live: la verifica del testo generato con il nuovo prompt/payload
  richiede un job (LLM/TTS/render) che non è stato lanciato in questa sede.
- Il montaggio multi-clip per scena resta una modifica Master-side (ticket 52).
- Il filtro del resolver stock resta upstream; il Producer chiude il buco di
  rilevamento, non la selezione Master.
