# Accesso dei worker alle clip e profili di montaggio misurati

**Stato** — PARZIALE — le consegne recenti leggono gli asset; fallback CAS e fixture mancanti
**Priorità** — P1

## Evidenza

Pedali `job_1797248006233606859_b3dcb90e` fallisce su una location CAS di `yt_Koa43BvVe2w_171_188_v1`. Il preflight di altri payload respinge asset con profilo video non misurato. Il lavoro sui permessi è già tracciato in [perf-waste 13](../perf-waste-20261214/13-preflight-cas-permessi.md).

I job consegnati Impronta clips v2 (`job_1797271538673620055_a6fadf3f`) e Archiviazione clips v2 (`job_1797275798582213310_2dc06a92`) hanno completato lettura, localizzazione/render delle clip e final handoff senza errori CAS o di profilo nei rispettivi report. È un canarino positivo per gli asset di quei payload, non prova i casi illeggibili né il fallback su location alternativa richiesti sotto. Pedali clips v2 è invece fallito al source-certify remoto per un asset non trovato nel `master_asset_bridge`: vedere [ticket 15](15-master-source-certify-locator.md), che traccia il confine tra locator HTTPS del producer e resolver del Master.

## Correzione

1. Identificare location e identità del processo che legge. Provare apertura e lettura come servizio reale, inclusi i permessi di attraversamento delle directory. Riparare owner/gruppo o selezionare una location autorizzata dello stesso digest tramite il resolver con privilegi circoscritti.
2. Per asset non misurati, usare il flusso off-runtime di certificazione e normalizzazione. Verificare profilo, extradata, timestamp iniziale, frame rate, durata e GOP. Pubblicare le misure e l’eventuale sostituzione attraverso il writer media canonico.
3. Far verificare al preflight la stessa location e la stessa identità di lettura usate dal job. Se l’handoff usa una location diversa garantire la sua disponibilità a PREPARE. Riportare asset, ruolo della location e azione richiesta.

## Prova di chiusura

Fixture con CAS illeggibile, profilo mancante e location alternativa corretta. Fallimento anticipato per le prime due condizioni, oppure fallback certificato sullo stesso digest quando disponibile. Canarino con lettura sia del producer sia del worker, senza nuovo download per un asset già disponibile.
