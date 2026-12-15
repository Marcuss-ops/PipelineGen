# Cache del master audio separata per artifact TTS

**Stato** — PARZIALE — l'identità TTS è stata aggiunta al piano canonico; il manifest del video consegnato deve ancora esporla
**Priorità** — P0

## Difetto

La cache del master usa `CompiledAudioPlan.PlanSHA256` come chiave. Prima della correzione, gli eventi del piano contenevano l'ID dell'asset TTS e i relativi tempi, ma non il fingerprint di sintesi né l'hash dei byte. Se un producer o un resume riutilizzava lo stesso asset ID sostituendo l'audio, il piano poteva conservare la stessa chiave e consentire il riuso di un master costruito con byte precedenti. I log della richiesta TTS non rilevano questo caso.

Questo è un difetto indipendente dal provider: anche quando la richiesta riporta sempre Giuseppe e `-12Hz`, il master deve essere identificato dai byte TTS realmente consumati.

## Correzione implementata

1. `AudioIntent` ed `AudioEvent` includono `voiceover_synthesis_fingerprint` e `voiceover_artifact_sha256`.
2. Il compilatore copia questi valori nell'evento VO prima di sigillare il piano. Il fingerprint è quello canonico della cache TTS; l'SHA-256 identifica i byte effettivi.
3. La serializzazione canonica e `PlanSHA256` includono tali campi, quindi un profilo o artifact differente causa cache miss anche se l'asset ID non cambia.
4. Prima di riusare o renderizzare l'audio dei `final_job`, la validazione controlla che ogni evento VO abbia una referenza scena corrispondente, identità identica, asset table risolta sullo stesso percorso e SHA dei byte ancora uguale.

## Accettazione

- Compilare due piani con lo stesso asset ID ma fingerprint/SHA diversi: gli hash del piano devono differire.
- Fingerprint/evento/riferimento/file concordi: validazione passa.
- Fingerprint discordante, file mancante, hash cambiato, path diverso o evento senza riferimento: il final job fallisce prima della cache del master e prima del renderer.
- Verificare che una cache master preesistente con vecchio piano non possa essere riutilizzata dopo il cambio del fingerprint o dei byte.
- Nel manifest di consegna registrare per ogni placement narrato: scena, asset ID, fingerprint, SHA sorgente, durata, hash piano e SHA master. Il video finale deve riferire lo stesso master certificato.

## Prova effettuata e residuo

Test unitario aggiunto per pass, asset ID riutilizzato con profilo differente e byte alterati. La suite completa e i gate sono da ripetere sullo stato finale. Il manifest end-to-end e la verifica della traccia muxata restano aperti; questa modifica da sola non certifica i dieci video già consegnati.
