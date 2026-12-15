# Frame mancanti in coda al final job

**Stato** — APERTO — il caso 2–3 frame è riprodotto; la causa non è ancora misurata
**Priorità** — P0
**Collegati** — [09 · Copertura video insufficiente alla coda del final job](../garlasco-longform-20261214/09-griglia-frame-finale.md), [08 · Durata del file AAC pulito nel piano audio](../garlasco-longform-20261214/08-audio-post-durata.md)

## Sintomo

Un job fallisce all'85% perché il segmento finale richiede due o tre frame in più. Il report propone di aumentare la tolleranza a 3–5 frame: **non farlo** senza conoscere l'origine dello scarto.

## Cosa è già nel codice

- `internal/capabilities/scripts/finaljob/final_job_plan_source_range.go`:
  - la copertura video è validata da `FinalJobValidateVideoCoverage`: il piano può essere lungo esattamente quanto la timeline audio o **al massimo un frame in meno** (hold finale del muxer). Un secondo frame mancante è errore.
  - la coda prova prima a estendere la sorgente se esistente e non bloccata; se la sorgente è esaurita, assorbe un frame in un placement stock-pool precedente; altrimenti lascia l'hold di un frame.
  - gli errori di coda riportano già diagnostica: `required_end_frame`, `video_end_frame`, `source_in_us`, `source_duration_us`, `asset_duration_us`, `asset_frames`, `fps` (commit `acc7675440`).
- Il compilatore usa già la quantizzazione cumulativa dei confini (`finalJobFramesCoveringUS`) su una sola griglia; l'ipotesi "accumulo di arrotondamenti delle 68 scene" non è dimostrata.
- Il ticket 08 della serie (durata del file AAC pulito) è chiuso: fixture e `ffprobe` concordano sul master consegnato. Resta da verificare se il caso reale usi la stessa durata.

## Diagnosi prima di correggere

1. **Riprodurre e conservare il dump.** Sul nuovo fallimento raccogliere dal log il messaggio di copertura completo (contiene già i campi sopra) e salvare nel job: piano canonico prima e dopo quantizzazione, FPS razionale, frame per asset, source-in/out, durata misurata audio (campioni PCM decodificati) e durata contenitore.
2. **Classificare la causa con una tabella di decisione.**

   | Ipotesi | Misura da fare | Se confermata |
   | --- | --- | --- |
   | Padding AAC | confrontare durata campioni PCM decodificati con durata contenitore e con `plan.DurationUS` | usare la durata riproducibile decodificata come durata autoritativa del piano (non il contenitore); verificare che il muxer non accetti frame oltre i campioni reali |
   | Finestra video troppo corta | confrontare `SourceOut − SourceIn` del placement con i frame disponibili nell'asset certificato | aumentare la finestra sorgente in pianificazione (o correggere il binding) con copertura verificata |
   | Artifact associato alla clip sbagliata | confrontare `AssetID`/SHA del segmento con il render certificato del placement | correggere l'identità di variante (ticket 04) |
   | Residuo di quantizzazione | ricalcolare i confini cumulativi da capo e confrontare con il piano sigillato | correggere la funzione di quantizzazione; non cambiare la tolleranza |
   | Audio realmente più lungo | sommare le durate misurate di TTS, clip e silenzi e confrontare con `plan.DurationUS` | decidere se la coda è reale: autorizzarla in pianificazione o correggere il mix |

3. **Correggere la causa trovata, non il sintomo.**
   - Se è padding AAC: il piano non deve includere frame per audio che non esiste; usare la durata decodificata e verificare con `ffprobe` che i campioni del master corrispondano a `DurationUS`. Aggiornare il piano audio, non la validazione video.
   - Se è finestra corta: in `final_job_payload_builder.go` estendere la finestra del placement o del render quando il contratto lo permette; se la sorgente rigida (stock o fixed senza margine) non basta, l'errore deve restare fail-closed e correggere il payload/asset scelto.
   - Se è binding: correggere l'identità di variante (ticket 04) e aggiungere il test con lo stesso clip ID in due finestre.
   - Se è quantizzazione: correggere `finalJobFramesCoveringUS` e la coda; aggiungere un test che fallisce se la somma dei segmenti non copre esattamente i frame audio (salvo il singolo hold consentito).
   - Se è audio più lungo: autorizzare una coda video esplicita solo se il contratto la prevede (es. estendere il render dell'ultimo frame o un placement stock-pool), mai una tolleranza cieca.
4. **Non allargare la tolleranza.** `FinalJobValidateVideoCoverage` deve restare a 0 o 1 frame. Se il caso reale richiede 2–3 frame, il test va reso fallito fino alla correzione della causa.
5. **Test.**
   - riprodurre 0, 1, 2 e 3 frame di residuo a 25 fps e a frame rate razionale (es. 30000/1001);
   - sorgente esaurita contro sorgente con margine;
   - stock vincolato, fixed clip multi-placement, caso 650/67 del ticket 09;
   - verificare che il messaggio d'errore contenga tutti i campi diagnostici e che nessun caso con ≥2 frame passi;
   - test end-to-end sul piano compilato: somma `FrameCount` dei segmenti = frame della timeline audio oppure −1 (hold), per ogni traccia.
6. **Canarino.** Nel canarino del ticket 09 includere il controllo di sincronizzazione A/V: ultimo frame e ultimo campione audio allineati entro il singolo hold; nessun taglio dell'audio.

## Prova di chiusura

Per una run fallita si conosce la causa (tabella sopra) e si conserva il dump. Il fix dimostra con test e con un nuovo job che il residuo di 2–3 frame non si ripete, senza aumentare la tolleranza. Il video consegnato ha audio e video allineati fino all'ultimo frame.

## Esito implementazione (15 dicembre 2026)

- Aggiunti test su `FinalJobValidateVideoCoverage` per residui 0/1/2/3 frame a 25 fps e 30000/1001: 0 e il singolo hold passano, ≥2 falliscono; test diagnostica completa (`required_end_frame`, `video_end_frame`, `source_in_us`, `source_duration_us`, `asset_duration_us`, `asset_frames`, `fps`) su sorgente esaurita.
- Nessuna tolleranza allargata: la validazione resta 0 o 1 frame.
- Test: `finaljob/final_job_frame_coverage_diagnostics_test.go` (verde).
