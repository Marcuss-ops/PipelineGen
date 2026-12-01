# Final master completato ma non pubblicato automaticamente su Drive

**Data:** 2026-12-01  
**Priorità:** P0 — blocca la consegna finale  
**Stato:** CHIUSO — outbox ha completato la pubblicazione server-side

## Sintomo

R11 `job_1796111141243801108_a0b08cf2` e il remote master `job_a7a66b4deaeb2090` risultano `SUCCEEDED`, ma il job riporta `drive_publication=pending`, `drive_file_id` vuoto e nessun file MP4 R11 nella cartella Drive di destinazione.

## Evidenze

- `drive_deliveries` contiene la traccia audio e il JSON di script con stato `completed`, ma non il video master.
- `remote_final_job.artifact_path` è `/var/tmp/pipelinegen/pipelinegen-final-784549c78ea2f4b5.mp4`.
- L’MP4 è H.264/AAC, 1920×1080, 895.875 s, 173,638,430 byte; SHA-256 `9c7f8179cbe990e7d5a10a35c7cf982366ee4011421506f199130440d30c226e`.
- Timeline, render overlay e decodifica completa sono verificati; il file non è ancora stato registrato nella cartella Drive.

## Impatto

Lo stato `SUCCEEDED` del job non coincide con la consegna del master finale. L’operatore non deve presentare il job come consegnato finché il file Drive non esiste e i metadati corrispondono all’artefatto verificato.

## Risoluzione

L’evento `finalize.drive_delivery.requested.v1` (id 6345) ha completato il trasferimento dopo il render. `/full` riporta `drive_publication=published`, file ID `1CjYTQNmBc-xeFzO1mvTtnqjqTVykWDdk`, dimensione `173638430` byte e cartella corretta. Non è stato necessario un upload manuale.

## Correzione strutturale richiesta

Indagare perché il final MP4 non entra in `drive_deliveries` e perché il poller di `submit-and-poll.sh` resta in attesa anche con remote master concluso. La pubblicazione deve diventare terminale e riflettersi in `drive_publication`/`drive_file_id`.

## Chiusura

File e metadati Drive sono stati verificati; il ticket è chiuso.
