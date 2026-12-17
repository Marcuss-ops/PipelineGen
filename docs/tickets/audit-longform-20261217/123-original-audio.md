# [P0] Certificare durata audio originale prima di COMPILING_AUDIO

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#123](https://github.com/Marcuss-ops/PipelineGen/issues/123)

## Evidenza
Due episodi hanno fallito in COMPILING_AUDIO: finestra 15.000 ms con audio 1.633 ms e finestra 12.000 ms con audio 7.805 ms. Il preflight aveva accettato gli asset; rimuovere una fonte intera evita il caso ma non corregge la classe di errore.
## Implementazione
1. In ingest/probe separare video duration, audio start, audio end e durata decodificata; usare ffprobe e verifica del file/versione effettivamente scaricato, non duration container o catalogo stale. Memorizzare stream facts con hash, sample rate e profilo certificato.
2. Nel preflight per placement con audio originale, intersecare finestra richiesta con copertura audio e video; rifiutare audio assente/troncato salvo policy esplicita per montage muto. Riutilizzare la stessa guardia nel piano audio e al resume; nessun padding silenzioso per clip che deve conservare il parlato.
3. Quarantena del singolo asset/versione con reason `ORIGINAL_AUDIO_WINDOW_EXCEEDS_SOURCE` e percorso di re-onboard/normalizzazione off-runtime. Distinguere deterministic_contract da errori I/O temporanei. Non invalidare altri asset o il TTS.
4. Metriche per audio/video mismatch e ledger con requested/actual duration. Verificare che asset_ready includa le capability richieste e non sia un booleano universale.
## Accettazione
Fixture sintetiche FFmpeg con video 15s/audio 1.633s e video 12s/audio 7.805s, offset audio, AAC priming, audio assente, audio sano; preflight deve bloccare prima del TTS. Test del final audio plan e prova ascolto sui byte MP4. Confrontare con `docs/tickets/garlasco-risoluzione-20261215/03-mix-audio-e-alternanza.md` e `/12-proiezione-audio-finaljob-obsoleta.md`.
