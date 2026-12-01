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

## Esito degli altri controlli iniziali

- **Zero overlay:** nessun problema confermato in questa verifica. `TestDisabledOverlaysSkipLocalOverlayRender` copre il piano vuoto e il solo background, e richiede che il job prosegua senza inviare un render vuoto. `TestRunner_ExtractEntitiesDisabledLeavesResultWithoutEntities` copre il completamento senza estrazione o aggregato di entità. Non viene aperto un ticket duplicato.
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
