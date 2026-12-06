# Produzioni 2026-12-06 — ticket dei problemi incontrati

**Data:** 2026-12-06
**Run:** `ops/jobs/produzioni-20261206/` (payload v19 → v30, `r5` → `r17`)
**Consegna:** prima tornata, cinque video con 49/49 render, assemblaggio
Master 51 e pubblicazione Drive; seconda tornata, quattro video con
63/63, 63/63, 67/67 e 69/69 render (vedi «Seconda tornata» in fondo).

Ogni problema distinto ha un ticket. Nella prima tornata i limiti editoriali
richiesti sono stati mantenuti: contesti 15–35 parole, epiloghi 620–675 parole,
durata pianificata 38–47 minuti.

## Ticket

| # | Ticket | Priorità | Esito |
|---|---|---|---|
| 01 | [01-gemma-2b-contesto-massimo-35-parole.md](01-gemma-2b-contesto-massimo-35-parole.md) | **P1** | Gemma e4b/e2b produce 51–62 parole su un massimo di 35; tre tentativi identici, poi dead letter. **RESOLVED:** trim deterministico + provenienza per scena. |
| 02 | [02-verbatim-stock-scena-clip-only.md](02-verbatim-stock-scena-clip-only.md) | **P1** | I binding usano `index: 22–27` invece di 44–49 e `segment_id` viene ignorato. **RESOLVED:** resolver per identità, preflight 422, `STOCK_BINDING_LOST`. |
| 03 | [03-stock-pool-preflight-verde-master-fallisce.md](03-stock-pool-preflight-verde-master-fallisce.md) | **P1** | Preflight verde sulla cartella `1QoY…`, ma il Master estrae `stockpool:1MzozAnr…` e `master_asset_bridge` non lo risolve. **PARZIALE:** fail-closed + ricorsione lato Producer; filtro bridge lato Master aperto. |
| 04 | [04-preflight-only-non-esegue-preflight-api.md](04-preflight-only-non-esegue-preflight-api.md) | **P2** | `VELOX_PREFLIGHT_ONLY=1` esce prima di `POST /api/script/preflight`. **RESOLVED:** la modalità esegue il gate API ed esce col verdetto. |
| 05 | [05-remy-audio-francese-ssml-en-us.md](05-remy-audio-francese-ssml-en-us.md) | **P1** | Remy `fr-FR` multilingue legge in francese. **RESOLVED:** SSML con locale, cache per locale, lingua rilevata nel risultato, retry con prosodia variabile. |
| 06 | [06-epilogo-totale-non-vincolato-massimo-blocco-rigido.md](06-epilogo-totale-non-vincolato-massimo-blocco-rigido.md) | **P1** | Epilogo da 1.787 parole; blocchi a 132/130. **RESOLVED:** `min/max_total_words` fail-closed, trim per blocco, conteggi nel messaggio. |
| 07 | [07-durata-pianificata-vs-durata-reale.md](07-durata-pianificata-vs-durata-reale.md) | **P2** | 38–47 min pianificati, 25–30 consegnati. **RESOLVED:** stima parole/rate in preflight contro `min/max_duration_ms`. |
| 08 | [08-coda-cancelled-terminale-retry-stesso-id.md](08-coda-cancelled-terminale-retry-stesso-id.md) | **P1** | Riga RenderingGen `cancelled` terminale. **RESOLVED:** il Producer rinnova l’identità (`:retry-N`) e registra il nuovo id remoto. |
| 09 | [09-cache-ass-sovrascrittura-concorrente.md](09-cache-ass-sovrascrittura-concorrente.md) | **P1** | Cache `.ass` sovrascritta da scene concorrenti. **RESOLVED:** ri-hash su disco prima dell’upload + test 16 worker. |
| 10 | [10-finestra-playback-65200-su-clip-60000.md](10-finestra-playback-65200-su-clip-60000.md) | **P2** | `[0,65200]` su clip da 60.000 ms. **RESOLVED:** finestra dalla durata fisica, trim non sovrascrive l’asset, preflight sui narrati. |
| 11 | [11-verbatim-senza-durata-compiling-audio.md](11-verbatim-senza-durata-compiling-audio.md) | **P2** | Verbatim senza durata. **RESOLVED:** `EstimateSpeechDurationMS` nei segmenti verbatim. |
| 12 | [12-stock-folder-senza-pool-slot-accettato-da-preflight.md](12-stock-folder-senza-pool-slot-accettato-da-preflight.md) | **P2** | Binding di sola cartella. **RESOLVED:** `IsPool()` condiviso da preflight e binding. |

| 13 | [13-job-running-orfano-dopo-riavvio.md](13-job-running-orfano-dopo-riavvio.md) | **P2** | Job `RUNNING` orfano. **RESOLVED:** `ReleaseOwnedLeases` allo shutdown; TTL per i crash. |
| 14 | [14-build-release-rifiutata-su-tree-dirty.md](14-build-release-rifiutata-su-tree-dirty.md) | **P2** | Build rifiutata su tree dirty. **RESOLVED:** `make build-server-sha` in worktree pulito, verificato. |
| 15 | [15-metadati-tts-timestamp-a-zero.md](15-metadati-tts-timestamp-a-zero.md) | **P3** | Timestamp TTS a zero. **RESOLVED:** popolati nel batch e `omitzero`. |
| 16 | [16-finestra-intro-fissa-non-validata.md](16-finestra-intro-fissa-non-validata.md) | **P2** | Intro `[0,9000]` su una hook da 6.486 ms: preflight verde, morte in `COMPILING_AUDIO`. **RESOLVED:** `FixedSectionWindowErrors` + gate nel preflight; finestra a 6.000 ms. |
| 17 | [17-verbatim-bocciato-dal-tetto-modello.md](17-verbatim-bocciato-dal-tetto-modello.md) | **P1** | `SEGMENT_TARGET_TOO_LARGE` su scene verbatim da ~480 parole, con generatore spento. **RESOLVED:** tetto modello esente in `source_text_verbatim`; min/target restano attivi. |
| 18 | [18-libreria-stock-registrata-non-ingerita.md](18-libreria-stock-registrata-non-ingerita.md) | **P2** | Libreria stock registrata ma 0/132 asset indicizzati: pool non certificabile. **RESOLVED:** 132 manifest + ingestione (5 s misurati); resta aperto il comando bulk per cartella. |

**Stato criteri:** al 2026-12-06 tutti i criteri di accettazione dei ticket
05–15 sono spuntati con l’evidenza nel ticket; resta parziale il solo ticket
03 (lato Master, fuori dal repository).

I ticket 16–18 nascono dalla run Al Bano/Romina delle 13:20
(`ops/jobs/albano_romina_20261206/`, job `job_1796563001763706539_cac2682a` →
`job_1796563267645781886_d01a355c`): stessa giornata, altro prodotto, stessa
classe di gate tra preflight e runtime.

## Sequenza dei fallimenti

| Quando (UTC) | Job | Fase | Causa | Ticket |
|---|---|---|---|---|
| 08:18–08:22 | `job_1796545130315600457_a8f623fb`, `job_1796545337446089416_176a6b25` | `GENERATING_SCENE_TEXT` | contesti 51–62 parole su massimo 35 | 01 |
| 09:10 circa | `job_1796546736192703681_16d41198`, `job_1796546675202160862_8160afc8` | `PUBLISHING_DOCUMENTS` | binding stock su indici 22–27: epilogo senza stock, trattato clip-only | 02 |
| 09:20 circa | `job_1796547742293643777_b258ca69` | `PUBLISHING_DOCUMENTS` | `stockpool:1MzozAnr… asset not found` | 03 |

Lo stesso errore del ticket 02 era già comparso il 2026-12-05
(`job_1796500851563928469_3ed55bef` e altri tre): non è una regressione di
questo run, è un contratto mai chiuso.

| Quando (UTC) | Job | Fase | Causa | Ticket |
|---|---|---|---|---|
| 13:19 | `job_1796563001763706539_cac2682a` | `COMPILING_AUDIO` | intro `[0,9000]` su hook da 6.486 ms | 16 |
| 13:20 (preflight) | — | `SCRIPT_PREFLIGHT` | tetto 220 parole su scene verbatim da ~480 | 17 |
| 13:21 (preflight) | — | `SCRIPT_PREFLIGHT` | pool stock con 0/132 asset indicizzati | 18 |

## Come si è arrivati alla consegna

1. I payload v20 (e4b) e v21 (e2b) sono morti sul word-budget (ticket 01).
2. Il passaggio a testi forniti dall'operatore in `source_text_verbatim` ha
   sbloccato il testo; gli epiloghi sono rimasti scoperti perché gli indici
   dei binding erano 22–27 invece di 44–49 (ticket 02).
3. Il pool stock per cartella è stato accettato dal preflight e respinto dal
   Master (ticket 03); il `v30` usa sei `asset_id` già indicizzati per ogni
   epilogo, presi dalla stessa cartella Drive e senza crearne di nuovi.
4. I cinque job del `v30` hanno completato 49/49 render, handoff e consegna.

## Seconda tornata (10:04–10:33 UTC) — consegna finale

Dopo la prima consegna l'operatore ha rilevato che i video duravano 25–30
minuti invece di 35–50 e ha chiesto epiloghi da 800–1.200 parole. La serie
successiva è stata rifatta con 29–32 clip per video e testi verbatim curati.
La consegna finale è di **quattro** video (il primo Contorno e il primo Riina
erano già pubblicati e sono rimasti invariati):

| Video | Durata | Epilogo | Render |
|---|---:|---:|---|
| Contorno — inchiesta | 38:41 | 826 parole | 63/63 |
| Riina Jr — memoria familiare | 35:45 | 838 parole | 63/63 |
| Gratteri e Saviano — potere | 36:22 | 960 parole | 67/67 · 69/69* |
| Gratteri e Saviano — racconto delle mafie | 37:07 | 933 parole | 67/67 · 69/69* |

\* I due conteggi dei Gratteri/Saviano sono 67/67 e 69/69; la trascrizione non
registra quale dei due appartenga a «potere» e quale a «racconto delle mafie».
Entrambi i job riportano assemblaggio Master `SUCCEEDED` e pubblicazione Drive.

Metadati vocali verificati sulle quattro consegne: 35, 35, 37 e 38 voiceover,
tutti `language: it` e `voice: fr-FR-RemyMultilingualNeural`.

I problemi incontrati in questa tornata sono i ticket **05–15**. In sintesi:

- il francese di Remy è stato corretto nell'SSML (05) ma resta intermittente;
- un epilogo è uscito a 1.787 parole e almeno tre job sono morti per 2–18
  parole oltre il massimo di blocco (06);
- la durata pianificata non corrispondeva a quella reale (07);
- un riavvio ha lasciato una riga `cancelled` terminale che i retry
  riusavano (08);
- due job sono falliti per la cache `.ass` condivisa (09);
- durate mancanti hanno rotto `COMPILING_AUDIO` in due modi (10, 11);
- il pool stock richiedeva un flag non validato dal preflight (12);
- un job è rimasto orfano dopo il riavvio (13);
- la hotfix è stata distribuita con una build da worktree perché il gate
  clean-tree rifiuta l'albero (14);
- i timestamp TTS nel risultato sono a zero (15).

**Ricorrenza già tracciata altrove:** l'endpoint `/health` senza commit Git ha
fermato il primo submit anche in questa tornata; il caso è già in
`ops/tickets/TICKET-CRIME-TODAY-SUBMIT-PREFLIGHT-HEALTH-METADATA-20261130.md` e
non è stato riaperto qui.

## Note operative (senza ticket)

- **Destinazione Drive incoerente:** un payload aveva `item.id`/`correlation_id`
  a `r6` ma `output.render.drive_subfolder_name` ancora a `r5`; il job è stato
  annullato all'85% per non scrivere nella cartella sbagliata. È un errore dello
  script di generazione dei payload, non un difetto del pipeline; resta il fatto
  che il submit non verifica l'unicità della destinazione.
- **Disco al 98%:** 7,7 GB liberi contro i 7 GB richiesti da
  `VELOX_REQUIRED_STAGING_BYTES`, con il preflight che accetta. È un margine
  operativo, non un difetto emerso in questo run.
- **Provenienza del testo:** i payload consegnati dichiarano `gemma4:e2b`, ma i
  22 contesti sono testi curati dall'operatore passati in verbatim. La richiesta
  di rendere questa provenienza esplicita è nel ticket 01 (punto 3) e nel
  ticket 02 (punto 5).

## Limiti

- Dei primi quattro ticket, tre sono chiusi nel repository `refactored/`. Il ticket 03
  resta parziale: la selezione e la risoluzione `stockpool:` avvengono nel
  repository del Master, assente dal workspace. Il Producer ora rifiuta un pool
  che non riesce a verificare e valida anche le sottocartelle.
- La provenienza per scena distingue `generated` da `source_text_verbatim`; il
  trim di un testo generato resta auditabile dal contatore
  `segment_trimmed_to_max` e dal log, non da un terzo valore sulla scena.
- Verifica eseguita: `go build ./...`, test dei pacchetti `capabilities/scripts`
  (incluso `gencore`, `payloadcheck`, `finaljob`), `capabilities/script`,
  `app/wiring/scriptpreflight`, `platform/drive`, `kernel/script`,
  `app/modules/script` e `scripts/tests/submit-and-poll_test.sh`: tutti PASS.

## Chiusura dei ticket 05–15 (2026-12-06)

Interventi strutturali, senza workaround:

| # | Intervento | Test |
|---|---|---|
| 05 | `synthesis_attempt_rate` varia la prosodia sui retry; `detected_language` esposto dal bridge fino a `VoiceoverItemResult` | `test_tts_language_gate.py` |
| 06 | `min_total_words`/`max_total_words` come contratto fail-closed; dettaglio per blocco | `qa_word_budget_explicit_total_test.go` |
| 07 | `EstimateRequestDuration` + rifiuto preflight fuori range | `duration_estimate_test.go`, `TestPreflightRejectsDurationOutsideDeclaredRange` |
| 09 | ri-hash del file `.ass` su disco prima di restituire l’artefatto | `subtitle_concurrency_test.go` |
| 10 | finestra dalla durata fisica; il trim non riscrive `DurationUS`; preflight sui segmenti narrati | `resolved_scene_window_test.go`, `TestPreflightRejectsOutOfRangeNarratedSegmentDuration` |
| 11 | `EstimateSpeechDurationMS` per i verbatim senza durata | `speech_duration_test.go`, `segment_verbatim_duration_test.go` |
| 12 | `StockBindingInput.IsPool()` unico predicato | `stock_binding_input_test.go` |
| 13 | `ReleaseOwnedLeases` allo shutdown | `lifecycle_release_owned_test.go` |
| 14 | `make build-server-sha SHA=...` in worktree pulito | build reale da `9d1d767f9` |
| 15 | `markSceneTTSWindow` + `omitzero` | `scene_tts_window_test.go` |

Verifica eseguita: `go build ./...` PASS; `go test` su
`kernel/script`, `capabilities/scripts/timeline`, `gencore`, `generation`,
`app/modules/media`, `platform/sqlite/jobs`, `platform/audio` PASS;
`pytest scripts/bridges/tests` 34 PASS (21 subtest).

## Audit dei criteri di accettazione (2026-12-06, seconda chiusura)

Tutti i criteri dei ticket 05–15 sono stati ricontrollati contro codice e test
e spuntati nel ticket con l’evidenza. Due coperture mancavano e sono state
aggiunte, senza cambiare il comportamento di produzione:

- `TestPreflightRejectsOutOfRangeNarratedSegmentDuration` ora verifica anche
  che il fallimento nomini il clip (`yt_R4cvKf7y3e8_531_591_v1`), oltre allo
  scarto `[0,65200]ms` su sorgente `60000ms` (ticket 10).
- `TestSceneDurationResolverKeepsNarrationLongerThanShortClip` copre il
  verbatim stimato più lungo della clip associata: vince la narrazione
  (9,2 s) e la clip da 4 s congela l’ultimo frame (ticket 11).

Il fixture Python di `EdgeLanguageModelPoolTests` ora assegna al modulo finto
`faster_whisper` uno `__spec__` valido e il finto `edge_tts.communicate` espone
`mkssml`, come le versioni reali 7.3.1/7.4.2: `scripts/bridges/tests` è verde
per intero (34 PASS).

## Validazione runtime (2026-12-06)

Payload in `ops/jobs/contratti-validazione-20261206/`. La variante con asset
stock concreto ha completato la run `job_1796559598165946832_97023ffa`
(`SUCCEEDED`, 2/2 render, Drive `published`, final job remoto `SUCCEEDED`) con:
`word_count` 117 su 80–140, `canonical_timeline.duration_us` 43.176.000 su
40–100 s, `contesto-02` verbatim stimato 7.200 ms con clip fisica 58 s,
`epilogo-01` 34.000 ms con finestra stock 4.000 ms, timestamp TTS reali.

La run ha trovato e fatto correggere quattro difetti non coperti dai test:

1. il round trip di `StockBindingInput` inventava `"index":0` per un binding di
   sola identità (`MarshalJSON`);
2. il resolver non proiettava la durata fisica sul `ClipReference`
   (`PrepareClipAudioAssets`, finestra stimata cappata);
3. `finalJobStockPoolFolder` ignorava `IsPool()`, mandando il folder-only sul
   ramo asset concreto;
4. una scena verbatim con stock prendeva la finestra stock invece della durata
   del parlato (`stockSceneNarrationMS`).

Il payload folder-only si ferma al preflight API: il Master non risolve
`stockpool:` (ticket 03, repository assente).

Il ticket **08** è chiuso lato Producer: un tombstone `cancelled` non viene più
ripetuto, il client risolve un’identità successiva deterministica
(`<base>:retry-N`) e `RenderFacts` registra il nuovo id remoto. La coda resta
terminale per scelta: nessun bump manuale di `overlay-vN`.
