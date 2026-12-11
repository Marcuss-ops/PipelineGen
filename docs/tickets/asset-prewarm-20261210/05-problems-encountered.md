# 05 — Problemi incontrati e fix

Ogni voce è un problema reale emerso durante l'integrazione, non un'ipotesi.

## 1. L'endpoint esisteva già: il piano iniziale era una duplicazione

**Sintomo.** Il primo lavoro aveva aggiunto `POST /api/v1/assets/warm`,
`WarmWorkerAssetPlans`, una capability nuova e un endpoint di stato.

**Causa.** Il checkout locale di `VeloxEditiingg` era indietro rispetto a
`origin/main`; il prewarm era già stato mergiato nel frattempo.

**Fix.** Verifica su `origin/main` (`01a038f9`, `a8a3e1dc`), rimozione completa
dell'endpoint duplicato, dei test, del wiring bootstrap e della capability. Il
Master non viene più modificato da questo lavoro.

**Verifica.** `git grep 'assets/warm\|assets_warm\|WorkerAssetWarmer'` non
trova più nulla; `go build ./...` del DataServer passa.

## 2. Il checkout locale del Master non è deployabile per il prewarm

**Sintomo.** Dopo la rimozione, il DataServer locale non ha
`/api/v1/assets/prewarm`.

**Causa.** Il ramo locale è divergente e indietro di molti commit rispetto a
`origin/main` (5 commit locali ahead, decine behind).

**Fix.** Nessuna copia manuale del feature: i file canonici vanno presi da
`origin/main` con un merge/allineamento del repository. Il ticket 06 lo rende
esplicito.

**Verifica.** `git ls-tree origin/main` contiene `asset_prewarm.go`,
`worker_claim_prewarm.go` e il ticket canonico.

## 3. Il prewarm richiede SHA e size esatti, non una cartella

**Sintomo.** Il warm precedente poteva mandare `stock_pool_folders` e lasciare
al Master l'espansione.

**Causa.** Il contratto canonico accetta solo asset immutabili con SHA-256 e
size positiva.

**Fix.** Il 77 espande la cartella con lo stesso listing del builder finale e
risolve i metadati con un lookup batch. Gli asset senza SHA/size vengono
saltati, mai inventati.

**Verifica.** `buildFinalJobPrewarmItems` + test del batcher.

## 4. Il prewarm richiede un worker esplicito

**Sintomo.** Il piano precedente spingeva il warm a tutti i worker connessi.

**Causa.** `AssetPrewarm` è indirizzato a un solo worker: un download
speculativo sul worker sbagliato spreca banda e disco.

**Fix.** Il 77 usa `finalJobWorkerPin()`; senza
`VELOX_FINAL_JOB_WORKER_ID` salta il prewarm e logga il motivo. Non esiste un
fallback "tutti i worker".

**Verifica.** `TestPrewarmOverlayArtifactRequiresWorkerPin`; log di skip.

## 5. Il listing della cartella stock non porta SHA/size

**Sintomo.** `ListFinalJobStockFolder` restituisce solo `ID` e `Name`.

**Causa.** È un listing Drive, non una riga di catalogo.

**Fix.** `ResolveByDriveFileIDs` recupera le righe del catalogo in batch; per
ogni file si richiedono SHA di 64 hex e size positiva. Il budget byte evita di
scaricare l'intera libreria.

**Verifica.** Il pool è limitato a 200 file e a
`VELOX_ASSET_PREWARM_MAX_BYTES` (default 2 GiB).

## 6. Una richiesta HTTP per overlay sarebbe rumore

**Sintomo.** Il decorator precedente mandava un POST per ogni overlay
certificato.

**Causa.** Gli overlay arrivano uno alla volta durante `overlay_render`.

**Fix.** `finalJobPrewarmBatcher`: 16 asset o 200 ms, dedup per SHA. Gli overlay
entrano nello stesso batcher del run.

**Verifica.** `TestPrewarmBatcherDeduplicatesAndFlushes`.

## 7. L'overlay non esiste finché il publisher non lo rende durevole

**Sintomo.** Forwardare l'artifact prima della pubblicazione avrebbe mandato al
Master un URL non ancora risolvibile.

**Causa.** `PublishOverlay` è il confine di durabilità Drive/ObjectStore.

**Fix.** `PrewarmOverlayPublisher` forwarda solo dopo `PublishOverlay == nil`;
un errore di pubblicazione non viene mascherato.

**Verifica.** `TestPrewarmOverlayPublisherDoesNotForwardAFailedPublication`.

## 8. La certificazione a t=0 era un ticket separato, ora è upstream

**Sintomo.** Il piano precedente prevedeva un job interno
`asset.certify.v1` perché l'executor sembrava disponibile solo nel DAG del
render.

**Causa.** Il Master canonico ha aggiunto `certify_video` al prewarm.

**Fix.** Il 77 manda `certify_video: true` per intro/outro e stock espliciti;
non per pool e overlay. Il ticket 04 descrive il flusso e il canary.

**Verifica.** `certifications_queued` nella risposta `202` e certificato nel
registry del Master.

## 9. Lo split PREPARE di default ON era troppo aggressivo

**Sintomo.** Il primo lavoro aveva cambiato il default dello split a ON.

**Causa.** Lo split cambia il timing dell'handoff e va attivato per deployment
dopo un canary; inoltre il vincolo `FinalAudio != nil` resta necessario.

**Fix.** Default ripristinato OFF; attivazione esplicita con
`VELOX_FINAL_JOB_SPLIT_PREPARE=on/true/1/enabled`. La condizione
`FinalAudio != nil` non è stata toccata.

**Verifica.** `TestFinalJobSplitGateHonorsTheOptInEnvironment`.

**Aggiornamento 2026-12-11.** Il commit `6738fb956` riporta il default a `on`,
ma solo perché il gate ora verifica `overlay_projection_finalize` sul Master e
ricade sul percorso seriale quando la capability manca. La condizione
`FinalAudio != nil` resta. Il default safe per un Master vecchio è quindi il
fallback, non l'assenza della feature.

## 10. Il 77 mandava due locator per lo stesso asset

**Sintomo.** Per lo stock il 77 mandava sia `drive_file_id` sia `source_uri`; in
una prima revisione la validazione locale era stata allargata per accettarli.

**Causa.** Il contratto Master richiede almeno un locator, ma il requisito del
Producer è **un solo** locator per asset: il secondo è ridondante e può
introdurre due identità per gli stessi byte.

**Fix.** Il client pretende esattamente uno tra `drive_file_id` e `source_uri`.
Lo stock esplicito e il pool usano il Drive id; intro/outro e overlay usano
l'URL HTTPS. Il test che pinnava la coppia è stato sostituito da un test che
rifiuta la coppia.

**Verifica.** `TestPrewarmAssetsRequiresExactlyOneLocator`.

## 11. Un 409 non va ritentato con i valori vecchi

**Sintomo.** Un conflitto sul contenuto Drive veniva trattato come un errore
trasportabile qualsiasi: il batch andava perso e, dopo tre errori, il prewarm
del run si spegneva senza mai provare l'identità aggiornata.

**Causa.** Il client non esponeva lo status HTTP e il batcher non aveva un
percorso di aggiornamento dell'identità.

**Fix.** `PrewarmAssets` classifica il `409` come
`ErrAssetPrewarmContentConflict`; il batcher chiede al catalogo l'identità
corrente (`ResolveByDriveFileIDs`), filtra i soli asset con SHA o size cambiati
e li reinvia **una volta** con un `request_id` derivato. Un asset invariato, o
un asset indirizzato solo da URL (identità non ridefinibile senza download),
non viene mai ritentato. `HTTPStatusError` rende lo status ispezionabile senza
parsing della prosa.

**Verifica.** `TestPrewarmAssetsClassifiesDriveContentConflict`,
`TestPrewarmBatcherRefreshesAConflictOnce`,
`TestPrewarmBatcherDoesNotReplayAnUnchangedConflict`.

## 12. I documenti dei knob sono generati

**Sintomo.** Aggiungere `VELOX_ASSET_PREWARM` solo al registry avrebbe fallito
il test degli artefatti generati.

**Causa.** `docs/operations/VELOX-KNOBS.md` e
`config/velox-knobs.generated.yaml` sono renderizzati da `cmd/velox-knobs`.

**Fix.** `go run ./cmd/velox-knobs -write` dopo la modifica al registry.

**Verifica.** `go test ./internal/app/knobs/`.
