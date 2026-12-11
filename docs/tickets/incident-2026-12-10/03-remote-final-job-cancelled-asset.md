# 03 — Remote final job `CANCELLED` dopo un asset fallito (Belén/Stefano)

**Data:** 2026-12-10
**Priorità:** P1 (job editoriale in dead letter; nessun video consegnato)
**Area:** Master 51 (`GET /api/v1/jobs/{id}`, dispatch), Worker 57
(`asset_preparation`), Producer (`settleFinalJob`, retry)
**Stato:** **DIAGNOSI COMPLETA; FIX BLOCCATO** dall'accesso SSH a Master 51 /
Worker 57 (ticket [34](../perf-audit-20261210/34-master51-worker57-deploy-ssh.md)).
Il retry `job_1796930241306232240_b41784ce` è fallito con il secondo
`CANCELLED`; il **terzo** tentativo `job_1796932988259249537_c26646cc` è stato
cancellato a `PUBLISHING_DOCUMENTS` con un asset già in cache. Le 8 clip intro
non assembly-ready sono state ri-indicizzate e il preflight ora è verde; resta
il fix Master/Producer della cancellazione.

## Evidenza

| Campo | Valore |
|---|---|
| Job Producer | `job_1796926146287952447_0021e023` |
| Correlation | `belen-due-carriere-pool20` |
| Run | `run_77b1c0d7-b69f-4650-aced-248cf00593de` |
| Job Master | `job_9837d78746558c1a` |
| Creato sul Master | `2026-12-10T18:17:49Z` |
| Worker lease | `2026-12-10T18:19:24Z` |
| Finalizzato | `2026-12-10T18:19:26.703610356Z` |
| Stato Master | `CANCELLED` |
| `dispatch_status` | `job_cancelled` |
| `error` | `""` (vuoto) |
| `completed_at` | `null` |
| `future_asset_plan` | `cancelled` |
| `deliveries` | `[]` |
| Worker | `host_57_129_132_133` (`velox_worker_57_129_132_133`, v1.4.61) |

Risposta Master letta con il token M2M del Producer:

```bash
SECRET=$(tr '\0' '\n' < /proc/$(pgrep -f 'bin/pipelinegen --mode all' | head -1)/environ \
  | sed -n 's/^VELOX_M2M_SECRET=//p')
curl -sS https://veloxmanager.duckdns.org/api/v1/jobs/job_9837d78746558c1a \
  -H "Authorization: Bearer $SECRET"
```

Campi rilevanti:

```json
{
  "status": "CANCELLED",
  "dispatch_status": "job_cancelled",
  "error": "",
  "completed_at": null,
  "future_asset_plan": "cancelled",
  "deliveries": [],
  "worker_timing": {
    "leased_at": "2026-12-10T18:19:24Z",
    "finished_at": "2026-12-10T18:19:26Z",
    "encode_ms": 0,
    "frames": 0,
    "asset_preparation": {
      "assets_required": 1,
      "assets_unique": 1,
      "cache_misses": 1,
      "downloaded_during_attempt": 1,
      "download_wall_ms": 1285,
      "hash_verify_ms": 8,
      "cache_miss_bytes": 1517750
    }
  },
  "queue_telemetry": {
    "assets_total": 1,
    "assets_ready": 0,
    "assets_failed": 1,
    "assets": [{
      "asset_id": "ef69d30a8349970519fdf1f81bf1c5a50ea73511f2fb73f73e68b7644a0aab30",
      "sha256": "ef69d30a8349970519fdf1f81bf1c5a50ea73511f2fb73f73e68b7644a0aab30",
      "kind": "video",
      "source": "drive",
      "state": "FAILED",
      "download_ms": 1276,
      "verify_ms": 8
    }]
  }
}
```

## Cronologia osservata

| Ora UTC | Evento |
|---|---|
| 18:17:49 | Il Master crea `job_9837d78746558c1a` (47 segmenti). |
| 18:19:24 | Worker 57 prende il lease; parte `asset_preparation`. |
| 18:19:25 | Scarica 1.517.750 byte di `ef69d30a…` dalla Drive e verifica l'hash. |
| 18:19:26 | L'asset finisce `FAILED`; `encode_ms=0`, `frames=0`. |
| 18:19:26 | Il Master finalizza `CANCELLED`, `future_asset_plan=cancelled`. |
| 18:48:50 | Il Producer, dopo 1.428 poll, crede ancora `RUNNING`; deferred retry `REMOTE_RENDER_PENDING`. |
| 18:48:56 | Il Producer riprende lo **stesso** remote job (`resuming remote final job`). |
| 19:11:04 | Il Producer legge finalmente `CANCELLED`; l'errore arriva senza motivo. |
| 19:11:05 | Job in dead letter (`PublishingDocumentsFailed`), non ritentato. |
| 19:17:21 | Nuovo job `job_1796930241306232240_b41784ce` (`…-reindexed`, force refresh). |

## Secondo tentativo (19:27–19:34)

Il retry `job_1796930241306232240_b41784ce` ha generato un **nuovo** remote
job `job_5c5f58e00c4f4d49`, cancellato allo stesso modo:

| Campo | Valore |
|---|---|
| Creato | `2026-12-10T19:27:43Z` |
| Lease Worker 57 | `2026-12-10T19:28:00Z` |
| Finalizzato | `2026-12-10T19:28:04.144254165Z` |
| Stato | `CANCELLED`, `dispatch_status=job_cancelled`, `error=""` |
| Asset | `21f07afdffe80c83560dbef0225bfcef4ee6ad5ff9048338c170f530ee916690` |
| Sorgente | `objectstore`, 2.462.028 byte |
| Stato asset | `DOWNLOADING`, `assets_failed=0`, `assets_ready=0` |
| Encode | `encode_ms=0`, `frames=0` |

L'asset è **diverso** dal primo job e non è mai stato marcato `FAILED`:
la cancellazione arriva mentre il worker sta ancora scaricando. Questo
esclude un singolo asset corrotto e sposta la causa sulla sessione/lease
del Worker 57 o su una cancellazione esplicita.

## Terzo tentativo (20:03–20:17): cancel dopo il render, asset in cache

Il retry `job_1796932988259249537_c26646cc` (correlation
`belen-stefano-storia-completa-reconcile20`, run
`run_f7bd6aa1-9163-45a9-8c32-f635785d11ee`) ha generato il remote job
`job_e352263fcc232064`, cancellato **dopo** il render:

| Campo | Valore |
|---|---|
| Creato | `2026-12-10T20:09:58Z` |
| Lease Worker 57 | `2026-12-10T20:10:15Z` |
| Finalizzato | `2026-12-10T20:10:18.048175717Z` |
| Stato | `CANCELLED`, `dispatch_status=job_cancelled`, `error=""` |
| `completed_at` | `null` |
| Asset | `ced00d7497d6de01e5a9db2880c1dc6734af6813d57c3172341ad2335f4f3eff` |
| Sorgente | `objectstore`, 839.791 byte, **`cache_hit=true`**, `download_ms=0` |
| Asset state | `DOWNLOADING`, `assets_ready=0`, `assets_failed=0` |
| Worker timing | `wall_clock_ms=498.7`, `render=490 ms`, `finalize=null` |
| Producer | `FAILED` a `PUBLISHING_DOCUMENTS`, `PUBLISHING_DOCUMENTS_FAILED` |

Questo terzo caso esclude definitivamente un asset corrotto o un download
lento: l'asset era già in cache (`cache_hit=true`, zero byte di rete), il
worker ha renderizzato in 490 ms e il job è stato cancellato prima di
`finalize`, con `error` vuoto e `completed_at=null`. La cancellazione colpisce
quindi la sessione/lease del Worker 57 o un cancel esplicito, non la
preparazione dell'asset; colpisce inoltre **fasi diverse**
(`asset_preparation`, `PUBLISHING_DOCUMENTS`), quindi non è un singolo stage.

### Riparazione dati già eseguita

Le 8 clip intro del payload erano rifiutate dal preflight con
`timestamp iniziale video non misurato`. Sono state ri-indicizzate in place con
il catalogo Postgres e il Drive reali:

```bash
admin index-drive-clip --asset-id <drive-file-id>
```

Tutte e 8 hanno risposto `Drive clip indexed` con `first_keyframe=true`,
`gop_aligned=true`, `closed_gop=true`, `extradata=7201ce80…`. Il preflight
dello stesso payload ora restituisce `ok:true` (solo warning editoriali) e il
canary `job_1796934857901103142_11a0685f` è stato inviato alle 20:34 UTC.

## Blocco operativo

Il Master 51 (`51.91.11.36`) e il Worker 57 non sono raggiungibili via SSH con
le chiavi presenti: senza accesso non si possono leggere i log del Worker né
deployare il fix. La procedura di sblocco, il canary e i criteri di chiusura
sono nel ticket [34](../perf-audit-20261210/34-master51-worker57-deploy-ssh.md).

## Diagnosi

1. **La cancellazione avviene durante `asset_preparation` sul Worker 57.**
   Nel primo job l'asset `ef69d30a…` è marcato `FAILED`; nel secondo un asset
   diverso (`21f07afd…`, objectstore) è ancora `DOWNLOADING`, con
   `assets_failed=0`. Quindi non è un asset specifico: il job viene cancellato
   pochi secondi dopo il lease, mentre il worker prepara il primo asset. Le
   cause plausibili sono la sessione/lease del Worker 57 (drain, heartbeat,
   riavvio, rifiuto) o una cancellazione esplicita; vanno letti i log di
   `host_57_129_132_133`.

2. **Il Master perde il motivo.** `error` è vuoto e non esiste un campo
   `cancel_reason`; `dispatch_status` dice solo `job_cancelled`. Un operatore
   (o il Producer) non può distinguere:
   - asset mancante/corrotto/rimosso dalla Drive;
   - asset rifiutato per identità o dimensione;
   - cancellazione esplicita dell'owner;
   - drain/lease del worker;
   - supersessione da un nuovo tentativo.

3. **Lo stato terminale non è riconciliato in tempo.**
   `finalized_at` è `18:19:26`, ma il Producer ha continuato a vedere
   `RUNNING` fino alle 19:11 (52 minuti, 1.428 poll). Il client M2M legge un
   `status` che non riflette `dispatch_status=job_cancelled` e
   `completed_at` resta `null`. Questa è una seconda regressione: il costo
   non è solo il job perso, ma 52 minuti di lease/poll e un retry inutile.

4. **Il Producer tratta `CANCELLED` come terminale non ritentabile.**
   In `settleFinalJob` (`internal/capabilities/scripts/runner_lifecycle.go`)
   il ramo di errore chiama `failRunWithRetry`; `retryable` è vero solo per
   `retry.IsTransient`, `ErrFinalJobPending`, `ErrFinalAudioLocalArtifactMissing`
   o `ErrFinalJobStaleReceipt`. Un `CANCELLED` con classe `unknown` non è
   nessuno di questi → dead letter al primo colpo, senza ruotare l'identità
   remota né tentare un nuovo piano.

## Riparazione immediata

1. **Non riusare `job_9837d78746558c1a`**: è terminale e cancellato.
2. Il nuovo job `job_1796930241306232240_b41784ce` è già partito con
   `force_refresh=true` e correlation `…-reindexed`; seguirlo fino a
   `PUBLISHING_DOCUMENTS`.
3. Prima che il nuovo job arrivi al render, verificare **entrambi** gli asset
   visti finora:
   `ef69d30a8349970519fdf1f81bf1c5a50ea73511f2fb73f73e68b7644a0aab30`
   (Drive, 1.517.750 byte) e
   `21f07afdffe80c83560dbef0225bfcef4ee6ad5ff9048338c170f530ee916690`
   (objectstore, 2.462.028 byte):

```bash
# Sul Master (o dove il Worker 57 risolve la Drive):
# 1. il file esiste ancora e ha la dimensione attesa?
# 2. lo SHA dei byte coincide con l'id?
# 3. la riga di catalogo non è DELETED e punta alla location giusta?
```

Se il file è stato rimosso o sostituito, **risegnare** l'artefatto e
rigenerare il piano; non modificare lo SHA a mano. Se il file è integro ma
la riga di catalogo è stantia, correggere `media_assets`/`asset_locations`
secondo la procedura del ticket
[02](02-asset-identita-in-conflitto.md), sezione 3.

4. Se il nuovo job fallisce ancora su `ef69d30a…`, non rilanciare in loop:
   raccogliere `worker_timing.asset_preparation`, `queue_telemetry.assets` e
   i log del Worker 57, poi aprire un ticket dati specifico per quell'asset.

## Fix strutturale richiesto

### Master 51

1. **Persistire e restituire il motivo della cancellazione.**
   Aggiungere `cancel_reason` (e `cancel_source`: `owner|ttl|worker|supersede`)
   alla risposta `GET /api/v1/jobs/{id}`; valorizzarlo in
   `CancelSubmittedJob`/`Writer.Cancel` e nel percorso che cancella dopo un
   fallimento di `asset_preparation`.
2. **Non usare `CANCELLED` per un fallimento di asset.**
   Un asset che non si prepara è un `FAILED` con codice tipizzato
   (`ASSET_PREPARATION_FAILED`, `ASSET_NOT_FOUND`, `ASSET_HASH_MISMATCH`),
   non una cancellazione. `CANCELLED` resta per l'owner, il TTL e il drain.
3. **Riconciliare subito lo stato terminale.**
   Quando `future_asset_plan=cancelled` e il worker ha finalizzato, il job
   deve diventare terminale nello stesso tick: `completed_at` valorizzato,
   `status` coerente con `dispatch_status`. Aggiungere un test di
   regressione sul caso «worker finalizza cancelled → GET restituisce
   CANCELLED entro un poll».
4. **Esporre l'asset fallito nella risposta** (id, sha, source, state,
   verify_ms), così il Producer può decidere senza leggere i log del worker.

### Producer

1. **Tipizzare `CANCELLED`.**
   Introdurre `ErrFinalJobCancelled` (o un errore con `RemoteStatus` +
   `DispatchStatus`) e trattarlo come **ripreparazione**, non come retry
   cieco: ruotare l'idempotency key e preparare un piano nuovo, spendendo al
   massimo un tentativo. Riusare `ErrFinalJobStaleReceipt` come modello.
2. **Non mandare in dead letter un `CANCELLED` senza motivo.**
   Se `error` è vuoto e `dispatch_status=job_cancelled`, il job deve passare
   da `REMOTE_RENDER_CANCELLED` a un nuovo handoff (o a un errore dati
   esplicito), non a `PUBLISHING_DOCUMENTS_FAILED` terminale.
3. **Test:**
   - `CANCELLED` con motivo esplicito → terminale, nessun retry;
   - `CANCELLED` senza motivo + asset fallito → un solo nuovo handoff;
   - `CANCELLED` senza motivo + nessun asset fallito → retry con backoff,
     non dead letter.
4. **Osservabilità:** metrica
   `remote_final_job_cancelled_total{reason,dispatch_status}` ed evento con
   `remote_job_id`, `worker_id`, `asset_id`.

## Criterio di chiusura

- [ ] Il nuovo job arriva a `SUCCEEDED` con `final_video_delivered=true` e
  file Drive presente.
- [ ] In caso di nuovo `CANCELLED`, la risposta Master contiene un motivo
  non vuoto e un `completed_at`.
- [ ] Il Producer non manda in dead letter un `CANCELLED` senza motivo.
- [ ] Esiste un test Master e un test Producer per i tre casi sopra.
- [ ] L'asset `ef69d30a…` è verificato (esiste, SHA corretto, catalogo vivo)
  oppure è stato risegnato.

## Riferimenti

- Producer: `internal/capabilities/scripts/runner_lifecycle.go`
  (`settleFinalJob`, `failRunWithRetry`).
- Master: `internal/handlers/server/pipeline/job_cancel.go`.
- Evidenza live: `job_1796926146287952447_0021e023`,
  `job_9837d78746558c1a`, `job_1796930241306232240_b41784ce`,
  `job_1796932988259249537_c26646cc` / `job_e352263fcc232064`,
  canary `job_1796934857901103142_11a0685f`.
- Asset: `ef69d30a8349970519fdf1f81bf1c5a50ea73511f2fb73f73e68b7644a0aab30`.
