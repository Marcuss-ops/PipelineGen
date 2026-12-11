# 02 — Integrazione del Producer 77

**Stato:** implementato e committato in `6738fb956` (2026-12-11); deploy del
Producer ancora da eseguire.

**File:** `refactored/internal/app/modules/script/remote_final_job_prewarm.go`,
`prewarm_batcher.go`, `overlay_prewarm_publisher.go`,
`internal/platform/remotejob/client_prewarm.go`.

## Punto di aggancio

`runner.Execution.mediaPreflightPhase` chiama `warmFinalJobAssets(c)` su ogni
uscita positiva del preflight. Il metodo:

1. verifica `req.FinalJob`;
2. verifica `VELOX_ASSET_PREWARM`;
3. legge `VELOX_FINAL_JOB_WORKER_ID` (`finalJobWorkerPin`);
4. crea/riusa il batcher del run;
5. costruisce e accoda gli asset su una goroutine detached con timeout di
   10 minuti.

Il percorso LLM/TTS non attende mai il prewarm.

## Worker pin obbligatorio

L'endpoint canonico richiede `worker_id`. Se
`VELOX_FINAL_JOB_WORKER_ID` è vuoto:

```text
asset prewarm skipped run_id=...: VELOX_FINAL_JOB_WORKER_ID is unset
```

e non parte alcuna richiesta. Non si sceglie un worker a caso: il prewarm deve
seguire la stessa decisione di placement del job che verrà inviato dopo.
Il pin è già usato da `PrepareFinalJobSource` e dal percorso seriale.

## Cosa viene proiettato

| Fonte | Metodo | SHA/size | `certify_video` | Note |
| --- | --- | --- | --- | --- |
| `req.Intro.ClipIDs`, `req.Outro.ClipIDs` | `ResolveFinalJobAsset` | dal resolver | **sì** | pubblica in ObjectStore con lo stesso identity del handoff |
| `req.StockBindings` non-pool | `ResolveFinalJobStockAsset` | dal catalogo | **sì** | un solo locator: `drive_file_id` |
| cartella stock pool | `ListFinalJobStockFolder` + `ResolveByDriveFileIDs` | lookup batch | no | max 200 file, budget byte |
| overlay renderizzati | `PrewarmOverlayArtifact` | artifact certificato | no | solo dopo pubblicazione riuscita |
| immagini overlay / background | — | — | — | consumate localmente da Chronon, non dal worker |
| BGM / SFX | — | — | — | già mixati in `final_audio.m4a` locale |
| audio master | — | — | — | disponibile a fine `audio_compile`, non a t=0 |

La selezione della cartella usa `FinalJobStockPoolFolder`, la stessa funzione
esportata dal package `finaljob` e usata dal payload finale. Non esiste una
seconda formula nel codice del prewarm.

## Un solo locator per asset

Il contratto Master accetta `drive_file_id` **oppure** `source_uri` (e almeno
uno dei due). Il 77 è più stretto: ogni asset ne porta esattamente uno.

| Fonte | Locator |
| --- | --- |
| intro/outro (ObjectStore) | `source_uri` HTTPS |
| stock binding esplicito / pool | `drive_file_id` |
| overlay renderizzato | `source_uri` HTTPS |

Il client rifiuta un item che ne porta due, così una regressione viene scoperta
prima del POST e non come `conflicting_asset_identity` sul Master.

## Lookup batch del catalogo

`MediaSearcher.ResolveByDriveFileIDs` restituisce le righe live in un numero
limitato di query indicizzate, invece di una query per file. Per ogni file:

- SHA-256 deve essere di 64 hex;
- `SizeBytes` deve essere positivo;
- se una riga manca o è incompleta, il file viene saltato (non inventato);
- il budget `VELOX_ASSET_PREWARM_MAX_BYTES` (default 2 GiB) si applica al pool;
- il cap è 200 file per cartella.

Se la cartella supera 200 file, il prewarm copre i primi 200 in ordine di nome:
il builder finale può partire da un indice più avanti nella lista completa e
quei clip verranno scaricati dal normale PREPARE. È un limite deliberato per
non trasformare il prewarm in una copia dell'intera libreria.

Gli asset obbligatori (intro/outro, stock espliciti) non consumano il budget:
devono partire anche se il pool è grande.

## Batch

`finalJobPrewarmBatcher`:

- dimensione ordinaria: **16 asset**;
- attesa massima per un batch parziale: **200 ms**;
- dedup per SHA-256 per l'intero run;
- timeout di enqueue: **20 s**;
- dopo **3** richieste fallite disabilita il prewarm per quel run;
- su `409` rilegge l'identità dal catalogo e reinvia **una sola volta** i soli
  asset con SHA/size cambiati; un'identità invariata non viene mai ritentata;
- `request_id` = `<run_id>-prewarm-<seq>`;
- un solo batcher per `(run_id, worker_id)`, con TTL di 30 minuti.

L'initial set viene flush-ato subito dopo la costruzione; gli overlay si
accumulano nel stesso batcher e partono a gruppi.

## Streaming overlay

`PrewarmOverlayPublisher` decora `OverlayArtifactPublisher`:

```text
QueueRenderEnqueuer
  → publisher.PublishOverlay(...)          // Drive/ObjectStore, invariato
      → se successo: adapter.PrewarmOverlayArtifact(runID, artifact)
          → batcher.offer({sha256, source_uri, size_bytes, kind:"video"})
```

- Solo dopo `PublishOverlay` riuscito: mai un locator non risolvibile.
- Solo URL HTTPS.
- Nessuna attesa: `offer` accoda e ritorna.
- Lo stesso overlay ripetuto non viene inviato due volte.

## Gate e rollback

| Variabile | Default | Effetto |
| --- | --- | --- |
| `VELOX_ASSET_PREWARM` | `on` | `off/false/0/disabled` disabilita ogni richiesta |
| `VELOX_ASSET_PREWARM_MAX_BYTES` | `2147483648` | budget del solo pool |
| `VELOX_FINAL_JOB_WORKER_ID` | vuoto | senza pin il prewarm è saltato |
| `VELOX_FINAL_JOB_SPLIT_PREPARE` | on (dal `6738fb956`) | lo split parte solo se il Master annuncia `overlay_projection_finalize`; altrimenti il percorso resta seriale |

Rollback immediato: `VELOX_ASSET_PREWARM=off` + restart del 77. Nessuna
migrazione, nessun job da annullare.

## Test

```bash
cd refactored
go test ./internal/app/modules/script/ ./internal/platform/remotejob/ -count=1
```

Copertura:

- client: path canonico, bearer, `202`, validazione locale;
- batcher: dedup, flush, nessuna richiesta senza worker;
- overlay: forward solo dopo pubblicazione riuscita;
- proiezione: nessuna sorgente inventata quando il payload non ne ha;
- knob: documenti generati allineati.
