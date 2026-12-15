# Parità fra preflight, decoder e piano finale

**Stato** — PARZIALE — envelope e campo audio annidato verificati; il piano finale runtime resta differito
**Priorità** — P0

## Evidenza

Il preflight ha approvato l’intro che poi ha fallito all’85%. Il report segnala `plan_dry_run: deferred`, perché l’intero piano dipende da audio e asset effettivi della run. Revisione Stasi falliva anche nel decoder su `clip_audio_gain_db`. Il commit `bfe83c167` corregge la deriva dei campi dichiarati **dell’envelope**. Serve verificare separatamente il percorso esatto del campo audio annidato e la release in esecuzione.

I payload clips v2 correnti hanno superato `/api/script/preflight`, e Impronta/Archiviazione sono arrivati alla consegna con il binario installato. È una conferma live parziale del percorso accettato; non risolve l’errore storico specifico su `clip_audio_gain_db`, né rende sincrona la validazione del piano finale (`plan_dry_run: deferred`).

La regressione `TestStrictDecodeAcceptsClipAudioGainOnScriptSegment` ora copre il campo nel percorso `items[].script_params.segments[].clip_audio_gain_db` con il valore storico `-14`; il test passa. Il preflight-only della release installata decodifica il payload Pedali clips v3 con quel campo e procede fino al gate di overlap, che lo respinge correttamente come duplicato storico; non invia il job. La causa decoder è quindi coperta, ma la parità completa e il piano dinamico differito restano aperti.

## Correzione

1. In [handler_preflight.go](../../../internal/capabilities/script/handler_preflight.go) e nell’accettazione usare decoder, compilazione del contratto e validazioni condivisi. Identificare in quale scope è dichiarato ogni campo audio e respingere le chiavi sconosciute allo stesso punto. Conservare la compatibilità dei payload storici ammessi.
2. Verificare prima del submit finestre e binding delle fixed clip, policy audio obbligatorie, cue dichiarati e metadati fisici disponibili. Riutilizzare la logica di produzione su questi ingressi. Indicare per check `passed`, `failed` o `deferred` con motivo.
3. Appena sono pronti audio certificato e asset dinamici, validare il piano vero prima delle operazioni costose successive. Persistire il fingerprint e riusare il piano verificato per l’handoff. Esporre la dipendenza mancante per ciascun check rinviato.
4. Riprovare la forma esatta del payload Stasi sul build con il fix e catturare l’esito. Se è ancora rifiutata nel decoder del worker, aggiungere una regressione nello scope annidato responsabile.

## Prova di chiusura

Matrice con campi envelope dichiarati, campo audio nel percorso supportato, campo sconosciuto, intro eterogenea, cue assenti e asset selezionato tardi. Lo stesso JSON produce esiti compatibili al preflight e al worker. Gli errori già conoscibili precedono TTS/render e quelli rinviati riportano l’input che li sblocca.
