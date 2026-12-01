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
| [29 — Corsia immagini contestuali bypassata su scene stock-bound](29-STOCK-BOUND-CONTEXTUAL-IMAGE-LANE-BYPASSED.md) | P0 blocca render R20 | FIX IN CODICE — R21 da verificare | Il gate stock-bound ora consente le immagini contestuali esplicite anche con `entity_images` disattivato. |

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
