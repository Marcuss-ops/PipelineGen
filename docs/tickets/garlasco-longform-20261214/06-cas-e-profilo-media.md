# Accesso dei worker alle clip e profili di montaggio misurati

**Stato** — APERTO — verifica del fix esistente  
**Priorità** — P1

## Evidenza

Pedali `job_1797248006233606859_b3dcb90e` fallisce su una location CAS di `yt_Koa43BvVe2w_171_188_v1`. Il preflight di altri payload respinge asset con profilo video non misurato. Il lavoro sui permessi è già tracciato in [perf-waste 13](../perf-waste-20261214/13-preflight-cas-permessi.md).

## Correzione

1. Identificare location e identità del processo che legge. Provare apertura e lettura come servizio reale, inclusi i permessi di attraversamento delle directory. Riparare owner/gruppo o selezionare una location autorizzata dello stesso digest tramite il resolver con privilegi circoscritti.
2. Per asset non misurati, usare il flusso off-runtime di certificazione e normalizzazione. Verificare profilo, extradata, timestamp iniziale, frame rate, durata e GOP. Pubblicare le misure e l’eventuale sostituzione attraverso il writer media canonico.
3. Far verificare al preflight la stessa location e la stessa identità di lettura usate dal job. Se l’handoff usa una location diversa garantire la sua disponibilità a PREPARE. Riportare asset, ruolo della location e azione richiesta.

## Prova di chiusura

Fixture con CAS illeggibile, profilo mancante e location alternativa corretta. Fallimento anticipato per le prime due condizioni, oppure fallback certificato sullo stesso digest quando disponibile. Canarino con lettura sia del producer sia del worker, senza nuovo download per un asset già disponibile.
