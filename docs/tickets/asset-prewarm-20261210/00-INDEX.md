# Asset prewarm a t=0 — indice

**Data:** 2026-12-10
**Ruolo:** Producer 77 (PipelineGen) verso Master 51 e Worker 57
**Obiettivo:** far arrivare a Worker 57 i byte immutabili del final job mentre
il 77 genera ancora testo, audio e overlay, senza creare job remoti incompleti
e senza duplicare l'infrastruttura già presente nel Master.

**Stato:** codice committato in `6738fb956` (2026-12-11, locale: `main` è 19
commit avanti a `origin/main`); deploy e verifica live restano nel ticket 06.

> **Aggiornamento 2026-12-12 19:41Z** — `6738fb956` è **nel binario live**
> (`8317b62b7`, 18:23:55Z): il deploy del Producer non è più il residuo. Resta
> l'allineamento del checkout `VeloxEditiingg` a `origin/main` (prewarm
> `a8a3e1dc`/`01a038f9`), il deploy su 51/57 e la certificazione A/B. Dettaglio
> in [APERTI-20261212-COSA-MANCA.md](../APERTI-20261212-COSA-MANCA.md).

## Correzione di rotta

La prima proposta di questo lavoro introduceva un nuovo endpoint
`POST /api/v1/assets/warm` nel Master. La verifica su `origin/main` ha mostrato
che il Master possiede già:

- `POST /api/v1/assets/prewarm` (`DataServer/internal/handlers/server/pipeline/asset_prewarm.go`);
- il messaggio di controllo `AssetPrewarm` con capability `asset.prewarm.v1`;
- il budget di download speculativo e la priorità inferiore sul Worker 57
  (`RemoteCodex/native/worker-agent-go/internal/worker/worker_claim_prewarm.go`);
- `certify_video: true`, che esegue `video.source.certify.v1` senza job e
  restituisce il certificato sul lifecycle stream.

Il commit che introduce la certificazione anticipata è `a8a3e1dc`
(`feat(prewarm): certify immutable video sources ahead of jobs`), preceduto da
`01a038f9` (`feat(prefetch): add cache-only asset prewarm`). Il ticket canonico
del Master è `docs/tickets/2026-12-10-master-asset-prewarm.md`.

Quindi:

- **l'endpoint duplicato è stato rimosso** dal checkout locale;
- **il Master non viene modificato** da questo lavoro;
- **il 77 è l'unico codice nuovo**: client, proiezione degli asset, batch,
  worker pin e streaming degli overlay.

> Il checkout locale di `VeloxEditiingg` è indietro rispetto a `origin/main`:
> non contiene ancora il prewarm. Non vanno deployati da qui né ricreati a mano
> l'endpoint o il worker handler: vanno allineati a `origin/main`.

## Architettura

```text
MEDIA_PREFLIGHT (t ≈ 0,1 s)
        │
        ▼
Producer 77: buildFinalJobPrewarmItems
  • intro/outro risolti e pubblicati in ObjectStore
  • stock binding espliciti (Drive id + SHA + size)
  • cartella stock pool: listing + lookup batch catalogo
        │
        ▼
finalJobPrewarmBatcher (16 asset / 200 ms, dedup SHA, budget byte)
        │  POST /api/v1/assets/prewarm {request_id, worker_id, assets[]}
        ▼
Master 51: valida, dedup per SHA, controlla asset.prewarm.v1
        │  AssetPrewarm (canale gRPC già aperto)
        ▼
Worker 57: cache resolver content-addressed
  • cache HIT → nessun download
  • cache MISS → download, verifica SHA, priorità speculativa
  • certify_video → video.source.certify.v1, certificato sul lifecycle
        │
        ▼
PREPARE/FINALIZE: trovano i byte già in cache; il job resta l'unica
fonte di verità per il render
```

## Cosa è stato implementato nel 77

| Area | File | Comportamento |
| --- | --- | --- |
| Client HTTP | `internal/platform/remotejob/client_prewarm.go` | `POST /api/v1/assets/prewarm`, attende `202`, valida SHA/size/locator/kind/HTTPS |
| Proiezione t=0 | `internal/app/modules/script/remote_final_job_prewarm.go` | intro/outro, stock espliciti, stock pool; esclude immagini/BGM/SFX locali |
| Batch | `internal/app/modules/script/prewarm_batcher.go` | 16 asset o 200 ms, dedup per SHA, 20 s di enqueue, stop dopo 3 errori |
| Overlay | `internal/app/modules/script/overlay_prewarm_publisher.go` | forward solo dopo pubblicazione riuscita, nello stesso batcher del run |
| Hook runner | `runner/execution.go` + `runner_setters.go` | dopo `MEDIA_PREFLIGHT`, goroutine detached |
| Worker pin | `remote_final_job_config.go` (`finalJobWorkerPin`) | prewarm solo con `VELOX_FINAL_JOB_WORKER_ID` esplicito |
| Gate | `VELOX_ASSET_PREWARM` | default `on`; `off/false/0/disabled` disabilita |
| Budget | `VELOX_ASSET_PREWARM_MAX_BYTES` | default 2 GiB, applicato solo al pool |
| Split PREPARE | `remote_final_job_split.go` | default **`on`** dal `6738fb956`; il gate richiede `overlay_projection_finalize` e ricade sul seriale se manca |

## Criteri di accettazione

1. Con `VELOX_FINAL_JOB_WORKER_ID` impostato, il 77 invia il prewarm subito dopo
   il preflight, prima di `generate()`.
2. Senza worker pin, il 77 **non** invia nulla e logga il motivo: il prewarm
   non può essere mandato a un worker arbitrario.
3. La richiesta contiene solo asset con SHA-256 di 64 hex, size positiva,
   kind valido e **un solo** locator (Drive oppure HTTPS).
4. Gli asset obbligatori (intro/outro, stock espliciti) hanno
   `certify_video: true`; il pool e gli overlay no.
5. Il pool è limitato a 200 file e al budget byte configurato.
6. Lo stesso SHA non viene inviato due volte nello stesso run.
7. Un overlay viene offerto solo dopo che `PublishOverlay` ha risposto `nil`.
8. Il Master non crea job, task o delivery per una richiesta di prewarm.
9. Con `VELOX_ASSET_PREWARM=off`, un Master vecchio o un 404, il run produce lo
   stesso risultato di prima.
10. Un `409` sul contenuto Drive aggiorna l'identità dal catalogo e reinvia solo
    gli asset con SHA/size nuovi; senza un'identità nuova non ritenta i valori
    vecchi.

## Verifica

```bash
cd refactored
go build ./...
go test ./internal/app/modules/script/ ./internal/platform/remotejob/ ./internal/app/knobs/ -count=1
```

## Limiti dichiarati

- **Worker pin obbligatorio.** L'endpoint canonico richiede `worker_id`; senza
  `VELOX_FINAL_JOB_WORKER_ID` il prewarm è saltato. È una scelta: un download
  speculativo sul worker sbagliato è peggio di nessun download.
- **202 = accodato, non completato.** Non esiste un endpoint di stato per
  `request_id`. Il completamento arriva sul lifecycle stream del worker e viene
  registrato dal Master; il 77 non lo attende.
- **Nessun fail-fast sincrono.** Una sorgente obbligatoria rotta viene scoperta
  dal worker durante il prewarm e loggata dal Master, ma il 77 non ha una
  proiezione sincrona dell'esito. PREPARE/FINALIZE restano il gate autorevole.
- **Nessun benchmark live eseguito.** I tempi attesi non sono una misura.
- **Nessun deploy.** Il codice è committato localmente (`6738fb956`) ma non
  pushato né distribuito; il runbook è nel ticket 06.

## Ordine di lettura

1. [01 — contratto canonico del Master](01-master-prewarm-contract.md)
2. [02 — integrazione Producer 77](02-producer-prewarm-integration.md)
3. [03 — budget e priorità del Worker 57](03-worker-prewarm-budget.md)
4. [04 — certificazione a t=0](04-certification-at-t0.md)
5. [05 — problemi incontrati](05-problems-encountered.md)
6. [06 — deploy e verifica live](06-live-deploy-and-verification.md)
