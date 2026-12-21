# SG-35 · P0 · Recuperare v23 tra Producer 77, Master 51 e Worker 57

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

## Prima di inviare qualsiasi richiesta di modifica
Rilevazione sorgente del 21 dicembre. [VeloxEditiingg](https://github.com/Marcuss-ops/VeloxEditiingg/commit/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827) indica [v1.4.89](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/VERSION.txt). La versione installata è da rilevare. [Canarino del 19 dicembre](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/docs/tickets/runtime-finalize-recovery/06-garlasco01-regression-canary.md) su altro episodio con 165 cache hit, nessun download di segmento, 55.260 frame e consegna verificata. Non usare il suo job_id per v23.

1. Sul 77 leggere il record completo del run v23 e quello del retry separatamente. Conservare SHA del piano base, chiave idempotente, flag Split, receipt, ID remoto, orari e fase. Se appendClipScene fallisce prima di PrepareJob, applicare [SG-29](29-epilogo-v23.md) sul 77. Il 57 non può scegliere lo stock dell'epilogo. Il fallimento successivo non cancella un invio precedente.
2. Verificare su 51 /health e /ready, digest immagine e versione, gRPC, identità del client. Confrontare WorkerCard del 57 con immagine attesa, heartbeat, readiness, capacità dichiarate, spazio su cache e staging. Conservare worker_id associato al certificato. Verificare effettivo VELOX_PROMOTE_MODE e VELOX_CHUNKED_DIRECT_ASSEMBLY prima di qualsiasi modifica. [Precedente rollout](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/docs/tickets/2026-12-10-master-worker-remediation-todo.md#L497-L525).
3. Per job remoto noto, shell Bash con MASTER_URL HTTPS, REMOTE_JOB_ID e M2M_CURL_CONFIG impostati dall'operatore. Il file curl protetto contiene solo autenticazione del client proprietario. Usare un terminale riservato. Nessun token o URL firmato nei ticket.

```bash
set -eu
: "${MASTER_URL:?}" "${REMOTE_JOB_ID:?}" "${M2M_CURL_CONFIG:?}"
case "$REMOTE_JOB_ID" in *[!a-zA-Z0-9_-]*) exit 2 ;; esac
for view in status prefetch asset-progress deliveries; do
  curl --proto '=https' --config "$M2M_CURL_CONFIG" --silent --show-error \
    --fail-with-body --max-time 35 "${MASTER_URL%/}/api/v1/jobs/$REMOTE_JOB_ID/$view"
  printf '\n'
done
```

[Rotte](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/handlers/server/pipeline/routes.go#L75-L109). In caso di 403 verificare ownership. Con 404 non dedurre automaticamente che la richiesta non sia mai partita. Per assenza di ID cercare il record di intake nell'ambito dello stesso client per chiave e digest. Ricostruire la cronologia in UTC prima del replay.

## Decisione per stato
- Il [client del 77](../../../internal/platform/remotejob/client.go#L425-L460) usa POST /api/v1/jobs/pre con chiave stabile e attende 202 con ID. I default di NewClient sono HTTP 5 min e polling 2 ore, verificare override. Loggare separatamente ingresso client, invio HTTP, ricezione 51, commit di intake e risposta, senza payload sensibili. Non dedurre ore di lavoro del 57 dal solo timer aggregato.
- Senza prova di invio, correggere e validare prima il piano. Se esito ambiguo, preservare l'intento della revisione originaria e usare solo il replay coordinato del 77, stessa chiave, identico corpo e identità del client. Verificare idempotenza lato 51. Escludere job precedente attivo prima di cambiare piano.
- [PREPARE](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/handlers/server/pipeline/job_prepare_finalize.go#L27-L57) può restituire waiting_runtime_assets, stock_preparation_requires_finalize o prefetch_queued. Nei primi due casi verificare arrivo del POST /api/v1/jobs/{id}/finalize dal 77. Non aspettare l'assembly se mancano quei dati. FINALIZE deve usare la stessa base e riferimenti verificati. Se già accettato, osservare il processore asincrono.
- Leggere [diagnostica](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/handlers/server/pipeline/prefetch_diagnostic.go#L90-L133) con runtime_assets_pending, diagnosis, issue, plan_failures, task_spec, download e asset mancanti. Campionare due volte a 30–60 s per capire se avanzano byte o verifiche. Controllare scadenza locator, bridge, filesystem, reservation, task_revision ed eventi del worker. Un asset pendente richiede [attesa persistente](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/handlers/server/pipeline/runtime_finalize.go#L377-L391), uno incompatibile richiede correzione. Con task LEASED o RUNNING seguire quello esistente.
- Se il file finale è già READY confrontare dimensione e SHA e riprendere solo delivery. Confrontare /deliveries e destinazione Drive. Non riassemblare per un errore di upload.

## Recupero amministrativo solo dopo diagnosi
[Handler](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/handlers/server/pipeline/admin_job_recovery.go#L24-L80) e [store](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/DataServer/internal/store/store_admin_assembly_recovery.go#L90-L208). Solo job FAILED e revisione corrente, zero task attivi, esattamente un assembly fallito o timed out, altri task riusciti, dipendenze complete, nessun artifact READY, piano equivalente ammesso e asset verificati. Budget amministrativo aggiuntivo massimo 3, non un ciclo automatico. Il Master emette una nuova ricevuta firmata. Il body di POST /api/v1/admin/jobs/{job_id}/reconcile è illustrativo, da compilare con dati effettivi e autorizzazione admin.

```json
{"request_id":"<id univoco persistito per operazione>","expected_revision":42,"reason":"Verificati piano invariato e asset disponibili dopo ripristino"}
```

42 è un esempio. Conservare request_id per la stessa operazione. A 409 rileggere stato e conflitto, evitare modifiche SQL manuali. Se cambia il visual dell'epilogo e quindi il piano, questo recupero non è applicabile. Riconciliare la vecchia revisione e creare dal Producer una nuova revisione che riusi gli asset validi.

## Prova e rilascio
Validare il nuovo payload completo con POST /api/v1/jobs/validate. Non considerare il dry run prova di disponibilità di tutti i byte. Un solo episodio, nessuna pulizia cache. Su 57 [Execute](https://github.com/Marcuss-ops/VeloxEditiingg/blob/6e9f35a15f09c90e5fb1111dfb0dcf83bded0827/RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go#L147-L225) verifica piano, binding, certificati e profilo, poi RenderCompiledPlanV2 e validazione MP4. Conservare conteggio frame esatto, una traccia audio e una video, controllo timebase, durata, SHA e byte. Verificare a vista inizio e fine epilogo. Una sola consegna Drive confermata e hash identico prima di riaprire la serie. Annotare tempi per fase e numero di render realmente partiti.
