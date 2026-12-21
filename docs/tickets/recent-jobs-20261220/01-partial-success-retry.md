# RJ-01 — Non ritentare errori deterministici dentro un risultato parziale

**Stato:** IMPLEMENTATO LOCALMENTE / TEST NON ESEGUITI  
**Priorità:** P0  
**Area:** `youtube_clip.extract`, classificazione e broker  
**Dipendenze:** [SG-11](../script-generate-20261220/11-errori-terminali.md), [RJ-03](03-clip-window-eof.md), [RJ-04](04-copyright-receipt-no-audio.md)

## Evidenza live

Nell’API locale, 11 job `youtube_clip.extract` terminano con `retry exhausted (2/2)`. Gli eventi precedenti riportano `partial_success` anche quando l’item fallito dichiara `retryable=false`.

Riproduzione: `job_1797788976380577493_ed666c6e` processa due segmenti; `yt_lwg82pJbvw0_33_37_v1` fallisce con `ffprobe_validation_failed` (4,0 s richiesti, 2,0 s misurati) e `retryable=false`. La classificazione del job lo avvolge comunque come retryable; il broker ripete il payload e alla fine salva solo `retry exhausted (2/2)`. La causa originale resta nell’evento `extraction_failed`, ma non nel campo terminale più facile da consultare.

`job_1797788976391005708_10d90824` ripete il problema con `yt_M3vZqnQxj14_517_526_v1` (9 s richiesti, 6,8 s prodotti). `job_1797785548734985122_68b781ee` ha due item falliti per `COPYRIGHT_RECEIPT_AUDIO/unavailable_no_audio`, anch’essi `retryable=false`.

## Causa nel codice

`internal/capabilities/youtube/jobs/classify.go` tratta ogni risposta con `Processed > 0 && Failed > 0` come `PartialSuccessError`, che è sempre retryable. In questo ramo non viene consultato `ExtractItem.Retryable`; il caso con tutti gli item falliti usa invece i verdetti typed per-item. `job_handler.go` ripresenta al broker il payload intero. Le clip già committate possono essere cache hit, ma i fallimenti deterministici restano identici. A esaurimento tentativi, l’errore finale sostituisce l’errore del segmento.

## File da modificare

- `internal/capabilities/youtube/jobs/classify.go`: classificazione mista e `PartialSuccessError`.
- `internal/capabilities/youtube/jobs/job_handler.go`: evento, errore dispatch e payload del tentativo successivo.
- `internal/capabilities/youtube/usecase/errors.go`: codici typed `Retryable`.
- `internal/capabilities/youtube/jobs/classify_test.go` e `job_handler_test.go`: regressioni per errori misti.
- Writer/finalizer dei job, se necessario, per mantenere causa strutturata nel record terminale.

## Modifica richiesta, passo per passo

1. In `ClassifyExtractionResult`, contare gli item `failed` e separare `Retryable=true` da `Retryable=false`. Se tutti i fallimenti sono deterministici, restituire un errore parziale terminale. Se almeno uno è transitorio, autorizzare un retry limitato ai soli item transitori.

2. Estendere `PartialSuccessError` con disposition e dettagli, oppure introdurre `PartialExtractionError`. Il verdetto deve dipendere dagli item e non dalla sola presenza contemporanea di successi e fallimenti.

3. Preparare il retry con un sottoinsieme dei soli segmenti transienti. Conservare ID canonico, hash, revisione e chiave di idempotenza. Non ricaricare item già committati e non reinserire item terminali nel tentativo successivo.

4. Se il payload base deve restare immutabile, registrare un `retry_subset` con gli ID/hash ammessi. Il worker deve rifiutare un tentativo se revisione o hash non corrispondono al tentativo originale.

5. A terminal failure conservare in `jobs.error` un riepilogo utile: codice, segmento, durata attesa/reale e motivo. Conservare l’evento completo con tutti gli item, ma non lasciare `retry exhausted (2/2)` come unica causa visibile.

6. Nel polling esporre `requested`, `processed`, `skipped`, `failed`, retry effettivi, item transienti ancora riprovati e item terminali. Un risultato incompleto deve restare visibilmente incompleto.

## Test richiesti

- 2 successi + 1 `ffprobe_validation_failed` non retryable: un tentativo, terminale, causa dettagliata mantenuta.
- 2 successi + 1 timeout retryable: il nuovo payload contiene solo l’item in timeout; gli altri due sono cache hit e non vengono caricati di nuovo.
- Un fallimento terminale e uno transitorio nello stesso batch: ritentare solo il transitorio e riportare entrambi gli esiti.
- Riavvio worker tra retry: stesso ID/hash per item, nessun upload duplicato, contatore coerente.
- Nessun item fallito con `processed + skipped == requested`: successo cache invariato.

## Criteri di chiusura

- [ ] Un item `retryable=false` non provoca retry solo perché altri item sono riusciti.
- [ ] I retry parziali comprendono solo segmenti transitori.
- [ ] La causa originale resta visibile a job terminale.
- [ ] Il job non risulta pienamente riuscito se mancano segmenti richiesti.
- [ ] Test e canarino passano sul worker/build destinato.
