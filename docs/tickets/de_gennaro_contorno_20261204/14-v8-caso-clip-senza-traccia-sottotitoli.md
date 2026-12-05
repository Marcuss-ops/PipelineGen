# Clip del secondo video senza traccia temporizzata per i sottotitoli

**Status:** SUPERSEDED — causa (sottotitoli su clip senza traccia) corretta nel codice; v2h e trilogia consegnati.
**Priority:** P2  
**Area:** Cliprender / materializzazione sottotitoli  
**Observed:** 2026-12-04  
**Job:** `job_1796386572639885513_3f082e12`  
**Payload:** `contorno-carte-caso-de-gennaro-v8.generate.json`

## Errore

Il job è arrivato a `RENDERING_VIDEO` e si è fermato mentre riutilizzava il voiceover della scena `contesto-09`. La clip `yt_pR91fQFxIy8_32_36_v1` non aveva una traccia trascritta temporizzata per `it`, necessaria per materializzare i sottotitoli.

## Causa osservata

Il renderer richiede una traccia timed `it`, ma l’asset non ne ha una. La traccia sorgente disponibile è etichettata `es` (parlato italiano del maxiprocesso, clip da 4 s) e il bridge Argos fallisce la traduzione:

```text
translation: primary provider failed, falling back source="es" target="it"
reason="argos: bridge error: argos translate(es->it) failed: 'NoneType' object has no attribute 'translate'"
translation: no provider available for es->it
```

Il preflight verifica esistenza e audio della clip, non la disponibilità di una traccia timed nella lingua dei sottotitoli. Il job arriva quindi a `RENDERING_VIDEO` dopo aver completato script e voiceover (50/50 scene riusate) prima di fallire.

## Azione

Sostituire l’asset con una clip che abbia una traccia timed `it` READY, oppure rigenerare la trascrizione forzando `it` e verificare la traccia prima del submit. Aggiungere al preflight un gate che blocchi le clip prive di traccia timed nella lingua target (o non traducibili) prima della generazione. Rilanciare poi con lo stesso budget parole, griglia e impostazioni audio.

## Esito

Job `FAILED` e spostato in dead letter queue (`retry_count: 0`), nessun video finale. Script e voiceover sono riutilizzabili: il rilancio con la clip corretta non deve rigenerare il testo.
