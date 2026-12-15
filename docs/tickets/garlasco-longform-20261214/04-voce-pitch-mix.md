# Giuseppe a −12 Hz in ogni scena narrata

**Stato** — PARZIALE — profilo effettivo verificato su un cut consegnato; ascolto finale mancante
**Priorità** — P0

## Evidenza

Le revisioni riportano impostazioni diverse e il primo job lungo Impronta ha 34 richieste TTS osservate con `it-IT-GiuseppeMultilingualNeural` e `-12Hz`. Quel job è fallito all’handoff. Il dato verifica la configurazione richiesta per quelle sintesi e serve ancora una verifica sul montaggio consegnato. `audio_mode: original_clip` lascia udibili gli speaker degli estratti.

Nel retry Pedali clips v3 consegnato, i log runtime riportano esattamente 19 richieste TTS: 19 `it-IT-GiuseppeMultilingualNeural` a `-12Hz`, zero altre voci e zero eventi di fallback. Il file Drive è `1dF8vj5RLCXY0Y3-LExVu_qPU9g5vakJs`. È una prova per ogni richiesta TTS della run, ma non sostituisce l'ascolto campionato del mix finale.

## Correzione

1. Controllare il Voice/Pitch risolto dal runtime per l’italiano. Nel flusso osservato la lingua in `config.yaml` imposta `edge_tts_voice` ed `edge_tts_pitch`. Registrare il profilo effettivo all’avvio della run e usarlo anche nei chunk dell’epilogo. Il testo libero in `style` è una nota editoriale.
2. Usare la stessa policy `voiceover_only` per le scene narrate. Trattare gli estratti con parlato italiano originale come placement distinti e verificare nel piano audio l’assenza di sovrapposizioni fra parlato originale e narratore. Il pitch richiesto riguarda il narratore.
3. Verificare che il fingerprint effettivo del TTS includa provider, voce, pitch, rate, testo e revisione audio-post. Rifiutare un cache hit con profilo incompatibile e qualsiasi fallback non autorizzato. Consultare i [test del fingerprint](../../../internal/capabilities/voiceover/service/process_segment_fingerprint_contract_test.go).
4. Controllare i manifest e ascoltare apertura, due raccordi distanti, passaggio all’epilogo e fine epilogo per ogni file. Il conteggio delle tracce contenitore da solo non prova l’uniformità del narratore.

## Prova di chiusura

Test di cache hit con lo stesso profilo, miss fra −18 e −12 Hz, epilogo in chunk e rifiuto di una seconda voce. Consegna con tutte le scene narrate attribuite a Giuseppe −12 Hz, parlato italiano originale confinato agli estratti designati e nessun fallback nei manifest.
