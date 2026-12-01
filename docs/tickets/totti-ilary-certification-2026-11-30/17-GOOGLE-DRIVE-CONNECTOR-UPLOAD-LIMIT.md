# Il connettore Drive rifiuta MP4 più grandi di 100 MiB

**Data:** 2026-12-01  
**Priorità:** P2 — blocca il caricamento manuale tramite connettore  
**Stato:** CHIUSO — pubblicazione server-side completata

## Sintomo

Il tentativo di caricare manualmente il master R11 con il connettore Google Drive è stato rifiutato con HTTP 413. Il file è di 173.638.430 byte, oltre il limite del connettore pari a 104.857.600 byte (100 MiB).

## Impatto

Il rifiuto del connettore non indica un MP4 corrotto e non annulla il completamento del rendering. La consegna non va però considerata conclusa finché l’upload server-side non risulta completato e verificato in Drive.

## Risoluzione

PipelineGen ha completato la pubblicazione tramite l’outbox `finalize.drive_delivery.requested.v1` (evento 6345). L’API job `/full` riporta `drive_publication=published`; Drive conferma il file ID `1CjYTQNmBc-xeFzO1mvTtnqjqTVykWDdk`, MIME `video/mp4`, dimensione 173.638.430 byte e cartella di destinazione prevista.

## Esito

Ticket chiuso. Per gli MP4 oltre il limite del connettore, verificare la consegna server-side tramite stato `/full` e metadati Drive invece di ripetere l’upload manuale.
