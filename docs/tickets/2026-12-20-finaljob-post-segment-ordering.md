# Final job: mantieni i post-segmenti prima dell'epilogo

**Stato:** correzione implementata, verificata, pubblicata e distribuita. Il retest v20 ha superato il gate editoriale e ha esposto il blocco distinto descritto in `2026-12-20-finaljob-audio-encode-timeout.md`.

## Sintomo

Il job finale restava `RUNNING` al 70% mentre il run script risultava `FAILED` in `COMPILING_AUDIO`. La cartella di consegna Drive restava vuota.

## Causa radice

`appendFinalJobPostSegmentScenes` proiettava correttamente le scene clip-only, ma poi filtrava i post-segmenti e li aggiungeva tutti in coda a `result.Scenes`. In questo payload il risultato conteneva 42 scene di raccordo, poi `epilogo-finale`, poi tutti i 42 post-segmenti clip-only. L'audio timeline quindi terminava con clip audio originali dopo l'epilogo. La certificazione misurava zero minuti di voceover dopo l'ultima clip e rifiutava il piano con `EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE`.

Il worker continuava ad attendere il ramo di rendering parallelo dopo il fallimento audio, lasciando il job principale attivo senza poter produrre il video finale.

## Correzione

`appendFinalJobPostSegmentScenes` usa l'ordine della proiezione audio per inserire ogni post-segmento subito dopo la scena narrativa corrispondente, mantenendo intatti i campi originali delle scene base. La funzione resta idempotente. Un test di regressione copre la sequenza `raccordo → coda clip → epilogo` e la seconda proiezione.

## Verifica operativa

- Job di riproduzione del difetto: `job_1797784752006066261_b9b0f7f9`.
- Errore persistito: `editorial budget certification failed: EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE measured final epilogue voiceover 0.0min, want 10-15min`.
- Il tentativo è stato annullato dopo il fallimento del run script; nessun file è stato pubblicato nella cartella Drive finale.
- Il test mirato `TestAppendFinalJobPostSegmentScenesMakesCodaVisibleToRenderPhase` passa con la nuova sequenza intercalata.
- Il commit `fe8e78138edc152eb7a069bb88a61ea390cc53f0` ha passato `make verify-main`; runtime e binario di servizio sono stati verificati con verdetto `MATCH`.
- Preflight v20 passato con 124 clip e `delivery_mode=final_video`; la certificazione epilogo non ha riproposto l'errore d'ordine.
- Il retest v20 ha fallito in `AUDIO_COMPILE` per timeout del renderer audio; nessuna consegna Drive è stata confermata.

## Chiusura

Chiudere dopo completamento del ticket sul timeout audio, nuova esecuzione v20/v21 riuscita e verifica che Drive contenga soltanto l'MP4 finale.
