# SG-46 · Watcher `velox-video-sequence` fallito (124m), polling timeout sotto carico e route lookup Master 404

**Stato:** Aperto  
**Priorità:** P1  
**Area:** tooling operativo (`/var/tmp/velox-video-sequence-20261220.sh`, `scripts/submit-and-poll.sh`), API di lookup su Master 51 e polling del Producer 77  
**Correlati:** SG-13 (coda), SG-19 (reinvio batch), SG-30 (riconciliazione PREPARE v23)

## Problema ed evidenza verificata

Durante la fase finale della sessione (righe 70708–70710, 88742–88745, 89413–90244 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`) si sono verificati tre problemi di osservabilità e orchestrazione:

1. **Watcher esterno in esecuzione per 124m 46s terminato con exit 1**:
   - Lo script `/var/tmp/velox-video-sequence-20261220.sh` (pensato per attendere `SUCCEEDED` di Villa v23 e lanciare poi Argint, Subway Attack e Villa base in sequenza) non aveva una deadline per *stallo senza progresso* (l'avanzamento era fermo all'85% da oltre un'ora, senza `remote_final_job_id`).
   - È uscito con errore `1` insieme al comando di attesa del job v23 (`196m 19s`).
2. **Route di riconciliazione per chiave idempotente/correlazione assenti (HTTP 404)**:
   - Durante l'attesa della `PREPARE` di v23, il tentativo di interrogare il servizio per trovare un eventuale job già registrato ha restituito 404 su entrambe le route provate (righe 88742–88744):
     ```text
     /api/v1/jobs?correlation_id=villa-milano-v23-final-video-20261220   -> 404 page not found
     /api/v1/jobs/by-idempotency-key/villa-milano-v23-final-video-20261220 -> 404 page not found
     ```
   - Questo ha reso impossibile capire rapidamente se una risposta `PREPARE` persa avesse lasciato un job attivo lato Master 51 o Producer 77 senza scandire liste o DB manualmente.
3. **Timeout HTTP temporanei sul polling mentre il nodo è carico** (righe 70708–70710):
   - Durante v22 il polling di `/api/jobs/{id}/full` ha subito timeout HTTP temporanei sotto carico CPU/IO, obbligando a verificare lo stato direttamente da SQLite.

## Causa radice

1. Gli script di sequenza in `/var/tmp/` sono usa-e-getta e controllano solo `status == SUCCEEDED`, senza distinguere:
   - progresso reale (es. nuovi segmenti, `bytes_sent`, cambio di `stage`),
   - lease rinnovato ma zero avanzamento (stallo logico su `PREPARE`),
   - errore terminale o stato ambiguo da riconciliare.
2. Non esiste un endpoint di lookup documentato, unico e sempre disponibile (sia su Producer 77 sia su Master 51) per interrogare un job tramite `correlation_id` o `idempotency_key`.
3. `/api/jobs/{id}/full` restituisce l'intero payload inclusa tutta la storia degli eventi (molto pesante su un longform con 124 segmenti e decine di eventi), diventando lento/fragile quando la macchina è sotto carico.

## Soluzione passo per passo

1. **Esporre endpoint leggeri e documentati di lookup (read-only, fail-closed)**:
   - Su Producer 77 e verificare l'equivalente su Master 51 (`VeloxEditiingg`):
     - `GET /api/jobs?correlation_id=<id>` (filtro esatto, protetto dallo stesso token admin).
     - `GET /api/jobs/by-idempotency-key/<key>` (restituisce il record sintetico + `run_id`, `remote_final_job_id`, `status`, `stage`, `progress`, `updated_at`, `last_event_at`).
   - Documentare i path esatti (senza prefissi inventati `/api/v1/...` vs `/api/...`) in `docs/operations/script-generate-payload-schema.md` e `job-debug-runbook.md`.
2. **Usare un endpoint compatto di stato per il polling** (richiama anche il ticket storico `waste-audit-2026-12-09/10-polling-compact-status.md`):
   - `GET /api/jobs/{id}/status` (o `?view=compact`): restituisce solo i campi scalari (`status`, `stage`, `progress`, `current_detail`, `remote_final_job_id`, `remote_final_job_status`, `final_video_delivered`, `drive_file_id`, `error`, `updated_at`, `last_progress_at`) senza caricare centinaia di eventi JSON né il payload sorgente completo.
   - Scaricare `/full` soltanto quando cambia `status` o su errore terminale.
3. **Sostituire lo script `/var/tmp/velox-video-sequence-20261220.sh` con un runner versionato e con no-progress timeout**:
   - Portare la logica di coda sequenziale in `scripts/` con:
     - timeout assoluto per episodio,
     - **timeout separato di no-progress** (es. 15 min fermo allo stesso `(stage, current_detail, remote_final_job_id)` → esce con codice dedicato `EXIT_STALLED` e stampa le ultime informazioni di diagnostica senza inviare il video successivo!),
     - retry con backoff su timeout HTTP del polling (mai confondere un errore di rete del *polling* con un fallimento del *job*!),
     - verifica obbligatoria `final_video_delivered == true` + `drive_file_id != ""` prima di sbloccare il prossimo episodio (SG-14).
4. **Riconciliazione su `PREPARE` senza ID remoto**:
   - Quando `remote_final_job_status == "requested"` e `remote_final_job_id == ""` oltre una soglia configurata (es. 10 min), il runner deve interrogare il lookup per `idempotency_key` su Master 51 e segnalare esplicitamente `PREPARE_STALLED_UNRECONCILED` invece di aspettare all'infinito.

## Test da aggiungere

1. Test HTTP su Producer 77:
   - `GET /api/jobs/by-idempotency-key/{key}` restituisce 200 con la chiave esatta e 404 con chiave inesistente (non un generico route-missing).
   - `GET /api/jobs/{id}/status` restituisce JSON compatto senza array `events` completo.
2. Test dello script sequenziale:
   - Mock che restituisce `RUNNING`, `progress=85`, `remote_final_job_id=""` senza avanzare: verificare uscita rapida con `EXIT_STALLED` e **zero** invii dell'episodio 2.
   - Mock con due timeout HTTP transitori seguiti da `SUCCEEDED` + `final_video_delivered=true`: verificare che il polling recuperi senza ri-sottomettere.

## Criteri di chiusura

- [ ] Route di lookup per `correlation_id` e `idempotency_key` verificate e documentate (zero 404 di route mancante).
- [ ] Polling ordinario usa endpoint compatto; `/full` usato solo su cambio di stato/errore.
- [ ] Runner sequenziale ha no-progress timeout esplicito e non vive più solo in `/var/tmp/`.
- [ ] Nessun retry di polling può mai provocare un secondo `POST` di submit.
