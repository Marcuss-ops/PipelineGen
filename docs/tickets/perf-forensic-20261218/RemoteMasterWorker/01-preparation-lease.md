# 01 — [P0] Lease di preparation persistente con progresso, rinnovo e fencing token

**Server:** Master 51. **Priorità:** P0. **Data:** 2026-12-18. **Correlati:** PipelineGen #144 (riconciliazione lato Producer), #138 (drain/resume).

## Problema

Il lease di preparation scade su un TTL fisso mentre il trasferimento degli asset continua: un trasferimento di 2 GB più lento del TTL produce `REMOTE_JOB_STALE` su un job perfettamente sano (evidenza report: REMOTE_JOB_STALE 16.170 s). Aumentare il TTL da 120 s a 600 s sposta solo il problema: un vero blocco resterebbe invisibile per 10 minuti.

## Concetti da separare (oggi fusi in un solo TTL)

1. **Tempo massimo senza progresso** (`no_progress_timeout`): il lease muore solo se i byte scaricati non crescono.
2. **Durata massima assoluta** (`max_duration`): tetto Anti-bug per preparation mai terminate.
3. **Lease di proprietà del job** con rinnovo esplicito e **fencing token** monotono: un vecchio esecutore con lease scaduta non deve poter modificare il job.

## Configurazione iniziale (da tarare sui dati reali, non valori definitivi)

```yaml
preparation:
  lease_ttl: 90s
  heartbeat_interval: 15s
  no_progress_timeout: 120s
  max_duration: 60m
  max_asset_retries: 5
```

## Implementazione per filo e per segno

1. **Schema:** tabella `job_lease` (o colonne su job): `lease_owner_id`, `lease_expires_at`, `fencing_token` (bigint monotono per job), `progress_bytes`, `progress_updated_at`, `started_at`. Unico writer: il Master.
2. **Progresso persistente:** l'esecutore di preparation registra byte effettivamente scaricati per asset; il Master li aggrega e aggiorna `progress_bytes`/`progress_updated_at` almeno ogni `heartbeat_interval`. Contatore monotono cumulativo per job, non per asset, così retry parziali non azzerano il progresso.
3. **Rinnovo:** l'esecutore chiama `POST /api/v1/jobs/{id}/lease/heartbeat` con il proprio fencing token. Il Master rinnova solo se token corrente == token del chiamante e `now < expires_at + grace`; altrimenti 409 `lease_lost`.
4. **Recupero asset:** al claim di un job, elencare gli asset con stato `verified` e riutilizzarli; recuperare solo i mancanti (fallback naturale del ticket 03/CAS). Un asset "in flight" di un lease morto torna `pending` dopo `no_progress_timeout`.
5. **Fencing in scrittura:** ogni mutazione di stato del job da parte dell'esecutore porta il token; il Master la rifiuta se il token non è corrente. Un vecchio worker che finisce tardi non corrompe il job ripreso da altri.
6. **Distinzione lento/bloccato:** `no_progress_timeout` scatta solo se `progress_bytes` non cresce per la finestra; un trasferimento lento ma attivo rinnova e prosegue indefinitamente finché `max_duration` non scatta.
7. **Transizioni:** scadenza lease → job torna `PENDING` con `fencing_token+1`; il vecchio owner riceve 409 al prossimo heartbeat e si arresta senza side-effect.

## Test obbligatori

- Trasferimento 2 GB limitato deliberatamente sotto il vecchio TTL (throttle a ~5 MB/s): il job **completa** senza `REMOTE_JOB_STALE`.
- Kill dell'esecutore a metà preparation: il job viene ripreso, gli asset verificati non vengono riscaricati, `progress_bytes` riparte dai byte già in CAS.
- Vecchio esecutore con lease scaduta tenta heartbeat e scrittura stato: entrambi rifiutati con 409, nessuna mutazione.
- Heartbeat flood di due owner concorrenti: uno solo vince, deterministico dal fencing token.

## Accettazione

- Zero `REMOTE_JOB_STALE` su 12+ episodi canary con trasferimenti reali; preparation lenta completano sempre entro `max_duration`.
- Tempo medio "attesa e preparation" (98,6 s nel report) in calo misurato insieme al ticket 03.
- Rollback: flag per tornare al TTL fisso legacy; la tabella lease può restare non letta in rollback.

## Tracciamento

Ticket locale; da aprire sul repo del Master (non PipelineGen). Spec Producer-side corrispondente: #144 punto 3 (detector heartbeat con jitter e grace).
