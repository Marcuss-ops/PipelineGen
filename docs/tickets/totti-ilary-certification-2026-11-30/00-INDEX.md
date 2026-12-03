# Totti & Ilary: prima tappa della certificazione

**Data:** 2026-11-30  
**Ambito:** testo intro leggero e controllo statico dei requisiti intro EN/ES, sottotitoli localizzati e zero-overlay.

| Ticket | Priorità | Stato | Problema |
| --- | --- | --- | --- |
| [01 — Verifica fallback caption sorgente](01-SUBTITLE-SOURCE-FALLBACK-STRICTNESS.md) | P0 per la certificazione EN/ES | CLOSED — falso positivo sul runtime | Il helper di display caption ammette fallback; la traccia temporizzata usata dal burn-in rifiuta già il fallback sorgente se manca la lingua richiesta. |
| [02 — Sottotitoli intro senza display text](02-INTRO-SUBTITLES-WITHOUT-DISPLAY-TEXT.md) | P0 bloccante | FIX DEPLOYATO E VERIFICATO LIVE | Il burn-in delle clip intro protette veniva saltato se mancava `display_text`, anche con subtitles attivi. |
| [03 — Trascrizione Ilary rumorosa e traduzione EN inaccettabile](03-ILARY-SUBTITLE-QUALITY.md) | P0 per il job 001 | CHIUSO PER QUESTA PROVA — asset escluso | Il transcript Whisper dell'intervista Netflix è corrotto; gli estratti Ilary provati non sono adatti alla certificazione sottotitoli. |
| [04 — Background finale non disponibile su Drive](04-FINAL-BACKGROUND-PLATE-MISSING.md) | P1 blocca render | WORKAROUND CONFERMATO NEL MASTER FINALE | La policy selezionava `drive-background-03`, file non disponibile; il master finale usa `background.mode=none`. |
| [05 — Opt-out sottotitoli ignorato nel render localizzato](05-SUBTITLE-OPT-OUT-IGNORED-IN-LOCALIZED-RENDER.md) | P0 blocca qualità video | CHIUSO — FIX DEPLOYATO E MASTER VERIFICATO | Il renderer ora produce clip certificate senza ASS quando `enabled=false`; il video finale è pulito e pubblicato su Drive. |
| [06 — Durata mancante nella modalità verbatim](06-VERBATIM-CLIP-DURATION-MISSING.md) | P2 payload | CHIUSO PER IL VIDEO CORRENTE | `source_text_verbatim=true` con clip ID non manteneva la durata nel piano; il payload finale usa la generazione Gemma normale. |
| [07 — Gate densità overlay non superato nel retry r5](07-OVERLAY-DENSITY-GATE-FAILS-R5.md) | P0 blocca consegna | CHIUSO SU R11 | Il master ha 14–16 elementi per scena e 74/74 overlay renderizzati. |
| [08 — Voiceover italiano troppo lento](08-VOICEOVER-RATE-TOO-SLOW.md) | P0 qualità consegna | CHIUSO SU R11 — rate/durata verificati | R11 usa `tts_rate=0%`; 2.516 parole in circa 14:42 di narrazione, circa 171 parole/min. |
| [09 — Overlay presenti nel piano ma illeggibili nel master R9](09-OVERLAYS-INVISIBLE-LOW-CONTRAST-R9.md) | P0 blocca consegna | CHIUSO SU R11 | I cartelli avorio rendono leggibili i testi; frame di tutte le scene verificati. |
| [10 — Canvas nero nelle finestre overlay del final job](10-FINAL-JOB-OVERLAY-CANVAS-BLACK.md) | P0 visuale | MITIGATO E VERIFICATO SU R11 | `overlay_background` esplicito evita finestre nere; proiezione automatica del footage resta follow-up. |
| [11 — Colore frase predefinito incompatibile col canvas](11-DEFAULT-PHRASE-COLOR-CONTRAST.md) | P0 qualità | MITIGATO E VERIFICATO SU R11 | Il testo del planner è leggibile su canvas avorio; il contrasto automatico resta follow-up. |
| [12 — Run style ignorato per phrase family pianificata](12-RUN-OVERLAY-STYLE-DROPPED-FOR-PLANNER-PHRASES.md) | P1 PipelineGen | FIX DEPLOYATO — test verdi | Font/dimensione planner preservati; gli altri override run-level ora passano alle phrase. |
| [13 — Fill e coordinate errate nei documentary motion](13-DOCUMENTARY-PHRASE-MOTION-FILL-AND-MARKER-COORDINATES.md) | P1 RenderingGen | FIX DEPLOYATO — suite verde | Fill caller rispettato e marker ScreenSpace `[0,0]` centrati. |
| [14 — Fixture overlay di RenderingGen non sincronizzato](14-RENDERINGGEN-OVERLAY-CONTRACT-FIXTURE-STALE.md) | P2 test | CHIUSO — fixture riallineato | Digest, render key e fingerprint del fixture vendor differivano dalla fonte canonica PipelineGen. |
| [15 — Famiglia `modern_apple` con pool live vuoto](15-PHRASE-MOTION-FAMILY-EMPTY-POOL.md) | P1 planner | FIX CODICE — policy inoltrata al planner | La policy `strict`/`fallback`/`auto` attraversa ora PipelineGen e raggiunge BrainRust. R15 usa fallback dichiarato per la lane short priva di `modern_apple`. |
| [16 — Master remoto non pubblicato automaticamente su Drive](16-FINAL-MASTER-NOT-DELIVERED-TO-DRIVE.md) | P0 consegna | CHIUSO — outbox pubblicato | `/full` riporta `published`; file e dimensione verificati nella cartella Drive. |
| [17 — Limite connettore Drive per upload MP4 oltre 100 MiB](17-GOOGLE-DRIVE-CONNECTOR-UPLOAD-LIMIT.md) | P2 strumento | CHIUSO — publisher server-side usato | Il connettore ha rifiutato 173.6 MB con HTTP 413; l’outbox PipelineGen ha pubblicato lo stesso artefatto. |
| [18 — Immagini e mappe assenti nel master R11; troppe frasi](18-IMAGES-AND-MAPS-ABSENT-FROM-R11.md) | P1 revisione editoriale | CHIUSO SU R14 | Il piano immagini è attivo; R15 alza il target immagini. L’errore geografico della mappa è tracciato separatamente nel ticket 21. |
| [19 — Scene narrative senza video di base rifiutano più frasi](19-TEXT-SCENES-NEED-VIDEO-BED-FOR-MULTIPLE-PHRASES.md) | P1 final job | CHIUSO SU R13 | I cinque clip Totti/Ilary certificati, legati come stock bed, hanno sbloccato il final job remoto. |
| [20 — L’estrazione automatica supera il budget frasi per scena](20-PHRASE-CANDIDATES-EXCEED-PER-SCENE-LIMIT.md) | P1 revisione editoriale | FIX STRUTTURALE IN R15 | BrainRust applica cap per scena e corsia; PipelineGen conta gli item reali e riapplica il cap prima del recupero esplicito. R15 ha 18 frasi totali: tutte le scene ≤4; scene 3 e 4 hanno una short ciascuna, non due. |
| [21 — Roma scartata e “Hall of Fame” geocodificata come Hall, New York](21-GEOCODING-ROMA-AMBIGUOUS-HALL-OF-FAME-FALSE-PIN.md) | P0 mappe errate | CHIUSO SU R17 — Roma verificata, Hall assente | R17 contiene tre mappe renderizzate: Roma (Lazio), Curva Sud allo Stadio Olimpico e Roma (Lazio); nessun pin Hall/New York. L'alias “La Roma” è separato nel ticket 23. |
| [22 — Build R15 rifiutato dal gate clean-tree](22-RELEASE-BUILD-CLEAN-TREE-WORKFLOW.md) | P1 rilascio | CHIUSO — commit 8e4183bf2 live, clean e hash verificato | `/health` e `/ready` confermano `git_dirty=false`; commit e SHA-256 del processo coincidono con il binario installato. |
| [23 — Alias calcistico “La Roma” e span non-geografiche inviate a Nominatim](23-LA-ROMA-AND-UNGROUNDED-GEOCODING-CANDIDATES.md) | P0 geolocalizzazione | FIX DEPLOYATO SU 8e4183bf2 — regressioni verdi | Il recupero automatico ammette singoli nomi dopo un cue spaziale o attestati da contesto esplicito; l'alias `La Roma` è escluso dalla geocodifica. |
| [24 — Densità immagini/overlay sotto il minimo di 10 per scena](24-IMAGE-AND-OVERLAY-DENSITY-R17-R18.md) | P1 revisione editoriale | DENSITÀ CHIUSA SU R19; output sostituito da R20 per ticket 28 | R19 ha 67/67 overlay renderizzati e 13/15/14/12/13 per scena; tutte sopra il minimo 10, frasi ≤4. |
| [25 — Timing pin e palette mappa semplificati nel renderer live](25-MAP-PIN-TIMING-AND-ACCENT-RENDERING.md) | P2 visual maps | APERTO — warning live R17 | Il piano dichiara timing e colori per pin; il renderer semplifica la palette e non porta il timing per-pin. |
| [26 — Final job remoto non scarica un asset Drive autenticato](26-REMOTE-DRIVE-ASSET-REDIRECT-TO-LOGIN.md) | P1 affidabilità render | APERTO — retry automatico R4 riuscito; preflight worker-fetch da correggere | R3 ha ricevuto redirect Google `ServiceLogin`; R4 è poi riuscito e pubblicato, ma il preflight locale non prova la leggibilità dal worker. |
| [27 — Ricerca immagini contestuali restituisce risultati fuori tema](27-IMAGE-SEARCH-RELEVANCE-TOTTI-ILARY.md) | P1 revisione editoriale | CHIUSO PER IMMAGINI CONTESTUALI SU R19 | Contact sheet R19 verificato; query esplicite pertinenti in tutte le scene. La falsa identità nella corsia entity-image è ticket 28. |
| [28 — Entity image dell’alias “Ilary” risolta come Hillary Clinton](28-ENTITY-IMAGE-ALIAS-ILARY-RESOLVES-HILLARY-CLINTON.md) | P0 identità visuale | FIX STRUTTURALE IN CODICE — R21 e contact sheet pendenti | Alias script-wide, guard catalogo, provenance Commons e verifier v5; il binding errato è in quarantena locale. |
| [29 — Corsia immagini contestuali bypassata su scene stock-bound](29-STOCK-BOUND-CONTEXTUAL-IMAGE-LANE-BYPASSED.md) | P0 blocca render R20 | CHIUSO SU MULTILANG R20+ | Il gate stock-bound consente le immagini contestuali esplicite; confermato su EN R20 e tutti i run multilang (47–50 immagini/run). |
| [30 — Fallback alfabetico sottotitoli sorgente rompe Argos (`de -> pt-BR/pl/ru/tr/id`)](30-SUBTITLE-SOURCE-ALPHABETICAL-FALLBACK-BREAKS-ARGOS.md) | P0 blocca 5 lingue | FIX DEPLOYATO — regression test verde, 10/10 tracce intro READY | La lingua sorgente è l'originale autorevole; non dipende più dall'ordine alfabetico. |
| [31 — Contesa VRAM GPU, timeout Gemma 3m e budget < 400 parole/scena](31-MULTILANG-WORD-BUDGET-AND-VRAM-TIMEOUT.md) | P0 qualità/stabilità | PARZIALE — budget certificato su PL R7 e DE R8; retirement Vulkan da deployare | Tutte e 10 le lingue hanno una run `SUCCEEDED` con scene in 400–700 parole (PL R7 `429/427/412/436/420`, DE R8 `523/489/489/524/509`). Resta il leak VRAM Chronon3d: il retirement è committato (`ed8ccdb7b`, allineato a origin) ma il binario live del Producer 77 (`/usr/local/bin/chronon3d_cli`) è ancora quello del 2026-12-01 17:41 UTC. |
| [32 — Mappe false in polacco (`Media`, `Można`) e mappe disabilitate su `ru`, `tr`, `id`](32-MULTILANG-MAPS-PL-FALSE-PINS-AND-RU-TR-ID-DISABLED.md) | P0 mappe | CHIUSO — PL R7 e DE R8 conformi e pubblicati | PL R7: `Rzymem`, `Curva Sud`, `Rzymie`, senza `Derby`; DE R8: Roma/Curva Sud, senza `Dauer`/`Sportarena`. RU R5, TR R4 e ID R6 hanno mappe Roma valide. |
| [33 — `semantic-engine` abortisce il run su `age fact` non fondato](33-SEMANTIC-ENGINE-UNGROUNDED-AGE-FACT-ABORTS-RUN.md) | P1 stabilità | FIX DEPLOYATO | Marker polacchi aggiunti e age fact non fondati scartati senza abortire l'intera scena. |
| [34 — Certificazione E2E a 0 entità e QA visiva frame corpo + intro mancanti](34-ZERO-ENTITY-E2E-AND-BODY-FRAME-QA.md) | P1 accettazione | IN CORSO — restano solo E2E a 0 entità e QA frame corpo | Intro PL/RU/TR verificate; ID R6 è `SUCCEEDED` con contact sheet (intro + scene 1–5); DE R8 è pulito e pubblicato. Restano il job E2E con `entities: []` e la QA dei frame corpo dei master delle altre lingue. |
| [35 — Step 4–5: ottimizzazione tempi multilang (~8m → ~3m) e Master 51 / Worker](35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md) | P1 prestazioni | PARZIALE — Split PREPARE→FINALIZE provato; doppio hop ancora live | ID R6 ha usato PREPARE/FINALIZE con esito `SUCCEEDED`, ma il receipt conteneva ancora l'`artifact_url` del Master (`artifact_download_ms` ~42,3 s). Restano il salto diretto Master→Drive e la cache Visual Asset Pack cross-lingua; il lavoro prosegue in GitHub #46 e nello speed ticket 03. |
| [36 — Igiene Git (push commit locali, payload untracked) e `image_neon_trace`](36-GIT-PUSH-CLEAN-TREE-AND-CHRONON-NEON-TRACE.md) | P2 rilascio | PARZIALE — igiene Git chiusa e `image_neon_trace` quarantenato; resta il deploy Chronon3d | Misurato il 2026-12-03: i quattro repository sono puliti e a 0 commit di scarto da `origin/main` (`refactored` `1e2acea39`, `Chronon3d` `ed8ccdb7b`, `RenderingGen` `e899708`, `BrainRust` `78be68d`); il gate architettura è verde. `image_neon_trace` è fuori dal pool automatico (`retiredAutomaticMotions` + `AutomaticSingleImageMotions`) ma resta selezionabile esplicitamente. Resta il deploy di `chronon3d_cli` `ed8ccdb7b` sul Producer 77 e la certificazione VRAM live. |

## Esito dei controlli iniziali (fasi EN/ES)

- **Zero overlay nel master:** era dovuto al payload precedente, che disabilitava estrazione entità e tutte le categorie overlay; il video pubblicato non mostrava overlay. Il retry con richiesta esplicita è tracciato nel ticket 07.
- **Audio originale, ordine delle clip e sottotitoli effettivamente impressi:** non certificati dal controllo statico svolto qui; restano criteri da verificare sui due job EN ed ES e sui rispettivi video.
- **Generazione Gemma nella lingua richiesta:** non ancora verificata; è una fase successiva.

## Stato certificazione live

- Job 001 EN inviato: `job_1796072662418918382_77933e7c`. È `SUCCEEDED`, ma fallisce il criterio sottotitoli intro: nessuna delle due clip protette ha una localized render EN. Audio originale protetto nel piano; il testo breve generato non è accettato editorialmente perché introduce un dettaglio non presente nelle fonti fornite.
- Job EN accettato per il test P0: `job_1796074010492364881_bf9eb7d1`, `3/3` render riuscite. L'intro usa due clip Totti, inclusa la risposta sul messaggio “Sei Unica”; il piano protegge l'audio originale, mantiene l'ordine e non aggiunge testo editoriale.
- Frame e `.ass` confermano sottotitoli EN impressi e non italiani. Il wording di Argos è letterale in alcuni punti, ma segue il parlato comprensibile del clip selezionato.
- Le due clip Ilary provate (`yt_rLccejx00HA_0_59_v1` e `yt_rLccejx00HA_15_28_v1`) sono escluse: il transcript Whisper sorgente è troppo corrotto per certificare traduzioni. Vedere ticket 03.
- Job 002 ES: `job_1796074304826259112_894928c0`, `SUCCEEDED`, `3/3` render. La revisione delle tracce `.ass` ha trovato errori di traduzione (“fuiste el único”, “eras único”); il test funzionale audio/render passa, la qualità dei sottotitoli ES resta FAIL editoriale.
- Final job italiano iniziale: `job_1796074713574975321_d2bf2290`, testo/audio completati ma render fallito per `drive-background-03` non disponibile (ticket 04). Retry sequenziale in corso con canvas nero esplicito e clip sorgente come livello video.
- Master italiano lungo con caption: `job_1796075217388923159_1bf24430`, completato (2.479 parole, 17:37) e caricato su Drive, ma non accettabile perché il renderer ha impresso trascrizioni italiane sopra il voiceover. Il link è stato mantenuto come output intermedio, non come consegna finale.
- Master italiano con sottotitoli disattivati ma senza il nuovo fix: `job_1796076168469768193_fceeec2b`, completato ma ancora con caption ASR. Il nuovo render opt-out è in ticket 05.
- Rerun con workaround di skip-render: `job_1796077323207959526_fe9dd601`, `FAILED` in `PUBLISHING_DOCUMENTS` perché il final job richiede una clip localizzata certificata. Il fix corretto mantiene il render e disabilita solo il burn ASS; ticket 05.
- Master finale italiano pulito: `job_1796077903513559877_5895e292`, `SUCCEEDED`; remote master `job_fd0c39f802db285a`, `SUCCEEDED`; 5/5 localized renders certificate, 2.476 parole, 17:49, H.264/AAC 1920×1080. Decodifica completa e revisione dei frame confermano zero caption ASR impresse.
- MP4 verificato e caricato su Drive: [master finale IT](https://drive.google.com/file/d/1rwOpLDhFK6IUc9aVoO7GpflvB5OPyQET/view?usp=drivesdk), SHA-256 `b3e49288b50f58827eca264616ccff57fea193db014e181239ecb3cab2186735`.


## Master finale R11 — 2026-12-01

- I tentativi R5–R10 e i rispettivi difetti sono documentati nei ticket 07–15. Non sono master di consegna.
- Master R11: job `job_1796111141243801108_a0b08cf2`, `SUCCEEDED`; remote master `job_a7a66b4deaeb2090`, `SUCCEEDED`; 5/5 render localizzate riuscite.
- Il piano contiene 74 overlay, tutti renderizzati; scene 1–5: 15, 14, 16, 15, 14. Frame campionati in ciascuna scena mostrano testo leggibile su cartello avorio.
- Payload R11: 2.516 parole, `tts_rate=0%`; audio 895,84 s e video 895,875 s (scarto ~35 ms). Il rate tecnico è circa 171 parole/min sulla narrazione, escludendo l’intro protetta.
- MP4 H.264/AAC, 1920×1080, 173.638.430 byte, decodifica completa senza errori. Drive: [master R11](https://drive.google.com/file/d/1CjYTQNmBc-xeFzO1mvTtnqjqTVykWDdk/view?usp=drivesdk), file ID `1CjYTQNmBc-xeFzO1mvTtnqjqTVykWDdk`.
- I fix PipelineGen e RenderingGen sono stati compilati, installati e i servizi riavviati; health/ready confermano i binari aggiornati. Suite `go test ./internal/capabilities/scripts/... -count=1` e `go test ./internal/overlay -count=1` superate; payload lint R11 superato.
- Chiusura goal: video finale consegnato e requisiti richiesti verificati. Restano follow-up non bloccanti descritti nei ticket 10, 11 e 15 (sfondo automatico/contrasto e allineamento del catalogo `modern_apple`).


## Certificazione 10 lingue sequenziale — aggiornamento 2026-12-02

**Tracking GitHub (`Marcuss-ops/VeloxEditiingg`):** [#45 — Blocchi residui certificazione 10 lingue](https://github.com/Marcuss-ops/VeloxEditiingg/issues/45) · [#46 — Ottimizzazioni Step 4–5 & Master 51 / Worker](https://github.com/Marcuss-ops/VeloxEditiingg/issues/46)
**Binari live:** `refactored` commit `1e081c4de` (+11 locali non pushati), `Chronon3d` `c8f1cf63f` (+1), `RenderingGen` `a0e933a` (+1), `BrainRust` `0d79f54`.

**Snapshot storico alle 10:28 UTC (superato dal checkpoint in fondo):** 5/10 lingue PASS complete e 5/10 ancora FAIL. I run successivi hanno corretto sottotitoli e budget; il riepilogo più recente è riportato in fondo.

| Lingua | Miglior Job `SUCCEEDED` | Tempo | Parole scene 1–5 (req. 400–700) | Intro Sub bruciati | Mappe | Gate Strict & Chain | Drive File ID | Esito Certificazione |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **EN** | `job_1796152836250865810_26a08e55` (R20) | 6m 53s | `533/554/532/617/526` | Sì (`en`, frame OK) | `Rome`×2, `Curva Sud` | PASS · 68 · 4 chain | `1_OcJmhc60Kr2Zam4ie3mEZbWZipqRNGf` | **PASS** (manca QA frame corpo — #34) |
| **ES** | `job_1796166797117246838_15931c7a` (R2) | 8m 23s | `585/531/617/503/577` | Sì (`es`, localized OK) | `Stadio Olimpico`, `Roma`, `Curva Sud` | PASS · 73 · 6 chain | `1uSFjtQ6K0kB8i7V3m1t9YghUgpqwp9Zy` | **PASS** (R2 ripulito da `Antes`/`Estos`) |
| **IT** | `job_1796154142421087180_5516999c` (R1) | 8m 04s | `564/469/501/564/610` | Sì (`it`, frame OK) | `Roma`×2, `Curva Sud` | PASS · 67 · 5 chain | `1FbRFq7keG1VfdY8--Z5jfLSNTroe85VC` | **PASS** |
| **FR** | `job_1796154742269600453_8b27facc` (R1) | 7m 40s | `487/483/492/507/535` | Sì (`fr`, frame OK) | `Rome`×2, `Curva Sud` | PASS · 71 · 6 chain | `1rYDD1cIw5pzJAG5r3qaUjA7lBEkJXcNx` | **PASS** |
| **DE** | `job_1796155349041344443_9c9cb91f` (R1) | 10m 09s | `543/594/487/536/519` | Sì (`de`, frame OK) | `Rom`×2, `Curva Sud` | PASS · 69 · 9 chain | `1YHfqDKUNiakDpuolfT-FQS8eofrdeZdv` | **PASS su R1** (`R3 e71005e7` pulisce ORG ma scende a 292–404 parole — #31) |
| **pt-BR** | `job_1796162012162469919_ab08a8fd` (R5) | 7m 49s | `440/480/523/519/605` | **NO** (`enabled: false`) | `Roma`×2 | PASS · 71 · 4 chain | `12qOKmN3qTJb4hN1ziyrJCUfHQR8SdNBu` | **FAIL** — mancano sottotitoli intro (#30) |
| **PL** | `job_1796164209432360833_1a786249` (R5) | 7m 05s | **`291/287/336/284/410`** | **NO** (`enabled: false`) | **`Media`, `Można`** (2 false) | PASS · 69 · 5 chain | `1_D3v5tTvIS6KvPeoggHiTz08S5dj-kug` | **FAIL** — sub OFF (#30), <400 parole (#31), mappe false (#32) |
| **RU** | `job_1796164944634294870_11dfab7c` (R2) | 5m 48s | **`279/284/309/281/286`** | **NO** (`enabled: false`) | **`[]` (`maps: disabled`)** | PASS · 63 · 3 chain | `1SImixugC1UQDFFxwVqD275KIe9cM1aLM` | **FAIL** — sub OFF (#30), <400 parole (#31), maps OFF (#32) |
| **TR** | `job_1796165318165090048_1ce85f2b` (R1) | 7m 55s | **`273/304/319/310/291`** | **NO** (`enabled: false`) | **`[]` (`maps: disabled`)** | PASS · 68 · 6 chain | `16PcJA2cpfE2V8fsHwcnW9d_bDqM6SQDI` | **FAIL** — sub OFF (#30), <400 parole (#31), maps OFF (#32) |
| **ID** | `job_1796166127197731603_ebed47f0` (R2) | 6m 46s | **`334/340/327/456/391`** | **NO** (`enabled: false`) | **`[]` (`maps: disabled`)** | PASS · 66 · 4 chain | `1PXw6Jr2IMxTXlETy_nit3UuSpGtZqMGw` | **FAIL** — sub OFF (#30), <400 parole (#31), maps OFF (#32) |

### Prossima sequenza di chiusura

1. **P0 tecnici (ticket 30, 31, 32):** fix selezione sorgente sottotitoli (`is_original`/`en` invece di `"de"`), handoff VRAM esplicito + analisi `job_persistent` Chronon3d + ripristino budget ≥ 400 parole/scena, stoplist `pl` e abilitazione mappe `ru/tr/id`.
2. **Rilancio sequenziale delle 5 lingue FAIL (`pt-BR → pl → ru → tr → id`)** + eventuale `DE` pulito con 400–700 parole/scena, 1 lingua alla volta.
3. **P1 certificazione (ticket 33, 34):** non-fatal `age fact` su `semantic-engine`, test E2E a **0 entità (`entities: []`)** e QA visiva dei frame del corpo + intro mancanti.
4. **Step 4–5 + igiene (ticket 35, 36):** ottimizzazioni velocità Producer + Master 51/Worker, pulizia payload untracked e `git push` dei 3 repository.

### Checkpoint operativo — 2026-12-02 10:59 UTC

Questo checkpoint supersede il riepilogo 10:28 qui sopra.

- **Sottotitoli intro:** 10/10 tracce `READY` (`it/en/es/fr/de/pt-BR/pl/ru/tr/id`). Ticket 30 chiuso sul fix; test `TestLocalizedRenderEnqueuer_UsesOriginalTranscriptInsteadOfAlphabeticalTranslation` passato. Frame intro PL, RU e TR verificati leggibili.
- **Run:** 9/10 lingue hanno un job `SUCCEEDED`; 8 sono conformi senza riserve note. PL R6 è riuscito ma ha ancora il falso pin `Derby`; ID R5 è `FAILED` al gate visuale pur avendo 426/438/534/495/490 parole e mappe presenti. ID R6 è preparato con 20 immagini locali SHA-verificate per scene 4–5; non è stato ancora inviato.
- **Budget:** pt-BR R6 `526/459/555/572/525`; PL R6 `430/425/466/414/414`; RU R5 `448/445/413/449/470`; TR R4 `458/416/471/402/428`; ID R5 `426/438/534/495/490`. DE R4 è preparato a 700 target e 400–700 min/max, da lanciare.
- **Producer:** commit `aa5a8982f`, servizio healthy e `git_dirty=false`; `VELOX_FINAL_JOB_SPLIT_PREPARE=true` attivo dal riavvio delle 10:38 UTC. Master 51 v1.4.55 annuncia `overlay_projection_finalize`. I receipt dei job già esaminati usano ancora l'URL artifact Master; l'upload Drive diretto non è ancora dimostrato live.
- **Chronon3d:** retirement delle superfici `JobPersistent` non bound è nel working tree. Fast-dev non includeva Vulkan; la build Vulkan ha rilevato e fatto correggere l'ownership del materializer (`VulkanSurfaceAuthority`). Build/test mirata ripartita; nessun test passato o deploy ancora, daemon live al vecchio binario.
- **Resta dopo ID/DE:** correggere/verificare Derby su PL; una run E2E strict con zero entità; frame intro/body delle consegne; implementare Visual Asset Pack/cache cross-lingua e chiudere il doppio hop Drive; aggiornare i ticket e rivalutare i push senza aggirare `verify-main`.
- **Working tree:** sono comparse modifiche locali non mie in `internal/capabilities/scripts/builder.go` e `builder_test.go`; sono state preservate e non incluse nel commit operativo.

### Checkpoint operativo — 2026-12-02 11:22 UTC

- **ID R6:** primo job (`job_1796209997092807501_f1b69534`) fallito a `GENERATING_SCENE_TEXT` dopo 3m. Root cause confermata: Chronon3d inattivo tratteneva 10,6 GiB VRAM e impediva a Gemma di avviarsi. Il daemon è stato riavviato a job fermo; retry `job_1796210282121182876_503ee55c` ha generato tutte le 5 scene nei budget (`408/407/575/533/497 parole`), la mappa Roma è renderizzata e il job sta completando PREPARE/FINALIZE remoto. Gate/Drive ancora in attesa.
- **Chronon3d #31:** patch locale sposta la retirement nella `VulkanSurfaceAuthority`, proprietaria del materializer. La build Vulkan era a 122/523, sospesa per togliere contesa al job; daemon riavviato ma il fix non è ancora deployato. Nessun test/build pass dichiarato.

### Checkpoint operativo — 2026-12-02 11:27 UTC

- **ID R6** (`job_1796210282121182876_503ee55c`): `SUCCEEDED`, `drive_publication=published`, 2.447 parole, 76 overlay pianificati, strict impostato e render intro `id` presente. Scene generate: `408/407/575/533/497`. Video Drive `17_fj91-YFwNsNHB9sWVkNJ73nMOpNG2j`; SHA MP4 `e31609c76e6c84e6f16458b06c2d6c177cef1142d96a349b99fa549f36771a42`. Contact sheet `/var/tmp/id-r6-qa/contact-sheet.jpg`: intro a 3s leggibile e un campione per ciascuna scena senza difetti evidenti.
- **Conteggio aggiornato:** 10/10 lingue hanno ora almeno un job `SUCCEEDED` con intro localizzata; 9/10 risultano pulite dai difetti noti. PL resta con falso pin `Derby`; DE R4 va ancora rilanciata per certificare il budget sulla run attuale.
- **VRAM:** il primo ID R6 ha confermato il conflitto: daemon Chronon3d inattivo 10,6 GiB VRAM, Gemma non disponibile. Dopo restart, il retry è passato; resta da compilare/testare il retirement automatico per impedire l’accumulo nel lifecycle ordinario.
- **Split final job:** questo run ha usato PREPARE/FINALIZE e prodotto `SUCCEEDED`; il receipt ricevuto dal Producer conteneva ancora `artifact_url` del Master. Il video è stato scaricato su 77 e poi pubblicato su Drive (`artifact_download_ms` ~42,3s): il salto diretto Master→Drive non è ancora operativo.
- **Residuo #34:** E2E a zero entità e frame body degli altri master ancora aperti. **Residuo #31/#36:** compilazione Vulkan test ripresa dopo il run ID; test specifico e deploy del binario restano pending.
- **DE R4** (`job_1796211038012588171_95f7ff76`) è ancora `RUNNING` in render remoto. TTS `501/530/395/438/491`: una scena sotto 400; in più, il log mappe mostra `Roma` in Texas (`26.409,-99.014`), quindi il run non sarà contato conforme. R5 prompt 520–680 già preparato; prima si corregge la disambiguazione geografica.
- In caso di rifiuto del gate DE R4, è già pronto `/var/tmp/totti-ilary-cert-final-20261202/totti-ilary-de-cert-final-r5.generate.json`: prompt con margine 520–680 parole, policy strict. Non è ancora stato inviato.
- DE R4 (`job_1796211038012588171_95f7ff76`) è terminato `SUCCEEDED`, ma resta non conforme: una scena `395` parole, un pin Roma in Texas; Drive video è ancora pending. Ho corretto localmente la query tedesca `Roma`→`Rom` in `candidate_policy.go` e il test mirato passa; fix non ancora buildato/deployato.
- Il fix è ora nel commit `27b2f7da0`, incluso nella build pulita `f14e26475`; servizio healthy e `git_dirty=false`. DE R5 (`job_1796211751127335930_c84fbb0b`) è strict, prompt 520–680 parole; TTS `529/473/680/496/581` è tutto nel range. In corso mappe e render; attendiamo verifica Roma/Italia e pubblicazione.
- DE R5 è fallito prima del render per `max_gap 28.157s > 25s`: il payload conservava 4 frasi/scena. DE R6 (`job_1796212045820788517_12625b0e`) usa cap 10 frasi/scena, 50 totali, 6 short/4 long. Testo `2.613` parole e TTS `513/443/584/484/562`; ora materializza le immagini.

### Checkpoint operativo — 2026-12-02 11:59 UTC

- **DE R6** (`job_1796212045820788517_12625b0e`): `SUCCEEDED`, Drive `published`, 2.642 parole, TTS `513/443/584/484/562`, 80 overlay totali, 3 mappe pianificate, intro `de` materializzata dalla cache. Video Drive `1TZxON9UgWkZYIhMqTL2ngVSjDXTL1mcp`.
- **Certificazione lingue:** tutte le 10 lingue hanno una run riuscita e intro localizzata. PL R7 e DE R8 sono conformi e pubblicate; `Derby`, `Dauer` e `Sportarena` non compaiono più come mappe.
- **Ambito attivo:** per richiesta esplicita si completano solo PL e DE; gli altri controlli già svolti restano invariati. E2E zero-entità e QA visiva aggiuntiva restano fuori da questo giro.
- **Fix mappe:** BrainRust `bfabb9e` aggiunge `derby`/`dauer`, `78be68d` aggiunge `sportarena`; build/deploy finali `13a26f91b`. PL R7 (`job_1796213118825707318_4c99b86c`) è `SUCCEEDED`, pubblicata, scene `429/427/412/436/420`, tre mappe coerenti (`Rzymem`, `Curva Sud`, `Rzymie`), senza `Derby`.
- **DE R7:** `job_1796213880585586564_48476c9c` ha TTS `473/476/490/527/454`, `Rom` in Italia e nessun `Dauer`, ma mappa erroneamente `Sportarena` in Alto Adige; Drive publication pending. BrainRust `78be68d` aggiunge l'esclusione, profilo rigenerato, build/deploy da fare.
- **DE R8:** BrainRust `78be68d` aggiunge `sportarena`; profilo build/deploy su `13a26f91b`. Job `job_1796214734393528033_5dd1ef99` `SUCCEEDED`, scene `523/489/489/524/509`, mappe Roma/Curva Sud, senza i falsi pin noti. Pubblicato su Drive: `102b0J_uITEIjj4V2UfCHjAiF5XpYr4As`.
- **PL/DE completate:** PL R7 `job_1796213118825707318_4c99b86c` pubblicato su Drive `13x4ESpQd0hGxhzB4UJBx29_Y0MFwrNJJ`; scene `429/427/412/436/420`, mappe `Rzymem`, `Curva Sud`, `Rzymie`. Entrambi i rerun strict hanno subtitle intro e scene entro 400–700 parole.
- **Fuori ambito richiesto:** E2E zero-entità, QA visiva aggiuntiva, ottimizzazioni #35 e push dei repository.
- **Chronon3d #31:** leak retirement ancora senza build/test/deploy verificati; è un residuo di stabilità separato e non lo conto tra i passaggi di certificazione delle 10 lingue.
