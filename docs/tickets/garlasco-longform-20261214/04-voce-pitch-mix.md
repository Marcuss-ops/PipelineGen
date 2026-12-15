# Identità TTS verificata fino ai byte finali

**Stato** — APERTO — i log attestano le richieste, non i byte TTS selezionati nel master consegnato
**Priorità** — P0

## Evidenza

I log della serie da dieci episodi riportano richieste TTS con `it-IT-GiuseppeMultilingualNeural` e `-12Hz`. Questo prova i parametri passati al sintetizzatore, non che il file risultante sia stato quello collegato alla scena, al checkpoint, al piano canonico e al master. Il difetto riferito dall'utente è una variazione di pitch nel voiceover TTS; non è spiegato dalle voci degli intervistati nelle clip originali.

Nei payload consegnati, il fan-out registra le scene generate; tuttavia la struttura `contract.AudioReference` non contiene il fingerprint di sintesi. `runner_phase_voiceover.go` salta una scena quando trova soltanto un ID non vuoto. Quindi un riferimento preesistente può arrivare al piano senza confronto con il profilo richiesto. I log per-run precedenti mostravano cache TTS fredda e 19 generazioni per alcuni episodi; ciò rende non dimostrato che il bug del checkpoint abbia causato quei file, ma non certifica neppure gli artifact finali. La causa del pitch anomalo nei dieci video resta da localizzare sui byte.

## Correzione

1. Propagare il fingerprint già canonico `BuildVoiceoverContentFingerprintV4` dalla pipeline TTS in `VoiceoverItemResult` e `contract.AudioReference`; non introdurre una seconda ricetta hash. Preservarlo nei checkpoint e nel piano compilato.
2. Al resume, confrontare il fingerprint richiesto con quello del riferimento esistente. Un riferimento senza fingerprint, con fingerprint diverso o senza file presente/hash verificabile non è riusabile. `force_refresh` deve forzare anche il ricalcolo delle referenze checkpointate; i cache hit della pipeline ordinaria restano ammessi soltanto con fingerprint identico.
3. Registrare per ogni placement TTS l'identità del riferimento, fingerprint, SHA-256 e durata misurata. Verificare che il piano e il master usino esattamente gli stessi riferimenti; il fingerprint descrive la richiesta/policy, mentre SHA-256 lega l'identità ai byte.
4. Esportare e confrontare i quattro stadi: file grezzo provider, file post-processato, master audio e traccia estratta dal video. Usare la stessa frase per il confronto acustico; un pitch medio su testi diversi non è una prova. La prima divergenza localizza il componente da correggere.
5. Verificare poi il file consegnato ascoltando intro, raccordi iniziale/centrale/finale e passaggio all'epilogo. I parlati originali devono comparire solo nei placement esplicitamente autorizzati; non attribuire una variazione TTS agli intervistati.

## Piano d'implementazione e diagnosi

1. Aggiungere metadati di fingerprint/profilo all'`AudioReference` con compatibilità JSON retroattiva (`omitempty`). Migrare i consumer senza invalidare i riferimenti legacy: i legacy diventano non verificabili e quindi non riusabili al resume.
2. Esporre dalla pipeline per-item il fingerprint calcolato dalla stessa funzione che alimenta la cache, includendo provider risolto, voce, pitch, rate, testo, timing, policy silenzi e formato. Allegare il digest SHA-256 dell'artifact pulito effettivo; non confonderlo con l'MD5 storico chiamato `ContentSHA256` nel DTO.
3. Fare la guardia di riuso prima della proiezione degli asset e prima di saltare la sintesi. Evitare di registrare come “reused” un ID non validato; rimuovere o sostituire il riferimento incompatibile prima della compilazione.
4. Produrre un canarino con frase identica sintetizzata a profilo stabile, poi confrontare gli hash ai quattro confini e verificare il master estratto dal video. Registrare build, payload, run/job ID, profilo, SHA, durata e campioni.
5. Non rigenerare i dieci longform finché il canarino non è verificato e ascoltato.

## Avanzamento codice — 15 dicembre 2026

- La guardia di checkpoint ora scarta referenze senza fingerprint/byte, con profilo diverso o SHA non corrispondente; i test mirati passano.
- Il piano audio canonico ora include fingerprint e SHA-256 in ogni evento TTS. Il suo hash, usato anche dalla cache del master, cambia se cambiano il profilo o i byte pur mantenendo invariato l'asset ID.
- Per i job `final_job`, prima di riusare o renderizzare il master si verifica che gli eventi del piano puntino allo stesso asset, fingerprint, SHA, file risolto e byte ancora presenti su disco. La prova unitaria copre pass, stesso ID con profilo diverso e file modificato.
- Questo chiude la lacuna di identità nel riuso del master per le nuove run. Non dimostra quale audio sia stato muxato nei dieci MP4 già consegnati e non localizza ancora l'anomalia acustica originale; restano necessari il canarino, il confronto dei quattro stadi e l'estrazione della traccia dal video.

## Prova di chiusura

Test di riuso di checkpoint a fingerprint uguale, rifiuto/rigenerazione per fingerprint mancante o diverso (inclusi −18/−12 Hz), `force_refresh`, chunk epilogo e file/hash mancanti. Canarino consegnato con manifest che lega ogni placement al medesimo SHA controllato nel master, confronto dei quattro stadi e ascolto approvato. Fino a tale prova il ticket resta aperto; i soli log TTS non lo chiudono.
