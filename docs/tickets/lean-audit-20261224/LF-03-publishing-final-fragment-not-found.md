# LF-03 · `PUBLISHING_DOCUMENTS_FAILED`: `final-fragment` non trovato dal Master e spool CAS

**Stato:** IN CORSO (retry di ammissione verificato; handoff URL non consumato dal Master, prova R90)
**Priorità:** P0
**Area:** pubblicazione artefatti, handoff Producer→Master, upload worker
**Impatto:** 15 job falliti dal 23/12 (più 3 `ENQUEUE_FAILED` con spool CAS).

## Checklist esecuzione Producer (2026-12-30)

- [x] Confermare il filtro ruoli e il percorso effettivo dei frammenti preparati fino al prewarm precedente a PREPARE.
- [x] Includere il ruolo `clip` nel prewarm manifest e assegnargli priorità video alta.
- [x] Aggiungere una regressione che verifica SHA, dimensione, URL HTTPS, `certify_video` e priorità del frammento.
- [x] Eseguire i test mirati del manifest e il pacchetto di handoff remoto (`prewarmmanifest`, `remotejob`, `app/modules/script`).
- [ ] Costruire e distribuire una release Producer attribuibile, aspettando il drain dei job attivi.
- [ ] Eseguire il canary R90 con una nuova chiave idempotente e Drive richiesto.
- [ ] Verificare sul Master `prepared_assets` con SHA `230c7607...`, stato finale SUCCEEDED e MP4 nella cartella R90.
- [ ] Se il canary fallisce ancora sul bridge, acquisire telemetria prewarm e correggere il punto residuo nel Producer prima di considerare modifiche a 51/57.

## Evidenza misurata

- `job_1798098510046513545_8b546120` (24/12 07:48, ultimo post-deploy):
  ```
  stage=PUBLISHING_DOCUMENTS code=PUBLISHING_DOCUMENTS_FAILED
  remote job job_156ac6938ea90816 ended FAILED:
  preparation task ... ended FAILED: compiled_plan_asset_resolution_failed
  video.source.certify.v1: resolve source: common asset resolver:
  assets[0].uri: failed to download velox asset
  final-fragment-eb0873be5c9d4b4c83f4d6ac161defdd: asset not found
  (source=master_asset_bridge)
  ```
- Variante spool (3 job): `job_1798064961586438675_15c17a39`
  `upload task outputs: worker artifact upload: mark spool ready: spool: lifecycle CAS conflict`
  (code `ENQUEUE_FAILED`).

## Causa radice

1. Il Producer prepara i frammenti finali con
   `internal/platform/media/finaljob/segment_prepare.go` e li nomina
   `final-fragment-<sha256[:32]>` in `internal/platform/media/finaljob/placement.go:197`.
2. I frammenti vengono pubblicati in Objectstore (firma in
   `internal/capabilities/scripts/finaljob/final_job_objectstore.go`) ma il payload di
   PREPARE/FINALIZE arriva al Master **prima** che l'asset sia visibile nel
   `master_asset_bridge` (registrazione asincrona). Il worker chiede l'asset e riceve
   404 (`asset not found`).
3. `internal/platform/remotejob/client_admission.go` ritenta solo il caso testuale
   `is not admitted` / `asset_not_registered`; **non** riconosce
   `asset not found (source=master_asset_bridge)`, quindi il fallimento è terminale.
4. La CAS conflict sullo spool del worker (`mark spool ready`) non è ritentata: due
   tentativi di pubblicazione sullo stesso spool si sovrascrivono la lifecycle.

## Soluzione file-per-file

### 1. Rendere visibile l'asset prima di FINALIZE (Producer)

`internal/app/modules/script/remote_final_job.go` (fase di handoff, dopo la creazione
del `prewarmmanifest` e prima di `a.client.PrepareJob`):
```go
// attesa di visibilità dell'asset bridge: nessun PREPARE finché il Master non
// risolve tutti gli asset runtime (evita 404 final-fragment-*)
if err := a.awaitRuntimeAssetsVisible(ctx, pre); err != nil {
    return scriptgen.RemoteFinalJobResult{}, err // errore stabile FINAL_ARTIFACT_NOT_VISIBLE
}
```
Nuovo metodo in `internal/app/modules/script/remote_final_job_visible.go` (nuovo file):
```go
func (a *RemoteFinalJobAdapter) awaitRuntimeAssetsVisible(ctx context.Context, pre remotejob.PrepareRequest) error {
    deadline := time.Now().Add(30 * time.Second)
    for {
        missing, err := a.client.ProbeAssets(ctx, assetIDs(pre)) // nuovo metodo client
        if err == nil && len(missing) == 0 { return nil }
        if time.Now().After(deadline) { return ErrFinalArtifactNotVisible }
        select { case <-ctx.Done(): return ctx.Err(); case <-time.After(500 * time.Millisecond): }
    }
}
```

### 2. Client: errore tipizzato e retry del 404 asset bridge

`internal/platform/remotejob/client_admission.go`:
```go
func remoteAdmissionNotVisible(message string) bool {
    lower := strings.ToLower(message)
    return strings.Contains(lower, "is not admitted") ||
        strings.Contains(lower, "asset_not_registered") ||
        strings.Contains(lower, "asset not found") && strings.Contains(lower, "master_asset_bridge")
}
```
Aggiungere un retry backoff 250ms→2s (max 8, tetto 30s) **solo** per il 404
`final-fragment-*` generato da `failedPollResult`; agli altri errori restare fail-fast.
Aggiungere `var ErrFinalArtifactNotVisible = errors.New("FINAL_ARTIFACT_NOT_VISIBLE")`
e il mapping in `internal/capabilities/scripts/runner_retry.go` come retryable con
`class=transient`.

### 3. Registrazione esplicita prima della pubblicazione

`internal/capabilities/scripts/finaljob/final_job_objectstore.go`: dopo il PUT/HEAD
dell'oggetto, publishare l'evento di certificazione asset (outbox `asset.certification.decision`,
già gestito da TP-04 `AckOnlyOutboxHandler` in `internal/app/wiring/buildbundle/build_outbox_handlers.go`)
prima di rispondere a FINALIZE. In aggiunta il Producer deve includere nel PREPARE il
manifest dei fragment con SHA/size (`envelope.Prepare.RuntimeAssets`).

### 4. Spool CAS conflict: rendere idempotente `mark spool ready`

Nel worker/RenderingGen (dove nasce `spool: lifecycle CAS conflict`):
- rendere `mark spool ready` compare-and-set idempotente: se lo spool è già `READY`
  con lo stesso `sha256`/size, rispondere 200 (no-op); solo un contenuto diverso è errore.
- aggiungere retry esterno sul worker per la CAS conflict con backoff esponenziale
  (2 tentativi, 500ms-1s), classificandola transient.

## Test

1. `remote_final_job_visible_test.go` (nuovo): asset mancante → retry → visibile → PREPARE ok;
   timeout → `FINAL_ARTIFACT_NOT_VISIBLE` deterministico.
2. `client_admission_race_test.go` esteso: 404 `final-fragment-... asset not found` rientra
   nel retry e diventa SUCCEEDED.
3. Test worker spool (repo RenderingGen): doppio mark ready stesso sha → 200; sha diverso → 409.
4. Canary end-to-end con asset fragment su Master v1.4.101.

## Criteri di chiusura

- [ ] 0 occorrenze di `final-fragment ... asset not found` nei log per 7 giorni.
- [ ] 0 `lifecycle CAS conflict` su `mark spool ready`.
- [ ] Canary `job_id` `SUCCEEDED` con `PUBLISHING_DOCUMENTS` < 10 s.

## Implementazione

Implementazione 2026-12-24: `remoteAdmissionNotVisible` ora riconosce anche `asset not found ... master_asset_bridge`; retry a backoff esponenziale fino a `VELOX_REMOTE_ADMISSION_WAIT` (default 60s) con errore tipizzato `ASSET_ADMISSION_TIMEOUT`; test ammissione verdi. Spool CAS resta lato worker esterno.

## Nuova evidenza R90 (2026-12-29)

- PipelineGen `c3c2c3812` + BrainRust `f1185650` ha sigillato il piano `run_0e7723b2-e676-5414-b73c-732e215bdea7`:
  gate PASS, 6 SHA-256 immagine distinti, 6 `entity_image` distribuite su 6 scene, `entity_concordance.mismatched=0`.
- Tutti i 14 overlay locali sono stati renderizzati. Il final job ha preparato 51 segmenti (45 clip, 6 overlay) con `handoff_avcc=7201ce80...`.
- Il frammento rifiutato esiste sul Producer in
  `data/final-job-fragments/0f/0fa4158bdd530711f17b928e9dca35049b50d25953910e82163d7d8ae5cc965f.mp4`:
  SHA-256 `230c7607be097acfcc84a1e29a5bcfdea402e2870fe06e3ef2d237bceacd7ba6`, 134.662 byte, 120 frame, 5.000.000 us, profilo `VELOX_ASSEMBLY_READY_V1`.
- Master job `job_4389cdf855a7d24e` è FALLITO durante la preparation task `video.source.certify.v1`, prima di `FINALIZE`:
  `assets[0].uri: failed to download velox asset 230c7607...: asset not found (source=master_asset_bridge)`.
- Telemetria Master: un asset video, `assets_bytes=134662`, `network_bytes_downloaded=0`, `assets_ready=0`, `prefetch_completed_at=null`, `prepared_assets=[]`; il resolver ha quindi usato il bridge e non ha consumato una sorgente HTTPS valida per questo oggetto.
- Il Producer ha poi terminato il polling con `ASSET_ADMISSION_TIMEOUT` e PipelineGen `job_1798586587435824222_3d4e8675` è FAILED in `PUBLISHING_DOCUMENTS`. Nessun MP4 finale è stato consegnato a Drive.
- Analisi del codice Producer: `prewarmmanifest.Build` viene eseguito prima di PREPARE sugli asset runtime già preparati, ma filtrava i ruoli ammessi senza includere `clip`. I frammenti preparati conservano proprio il ruolo `clip` (`prepareFinalJobVideoSegments`), quindi non entravano nel prewarm manifest; `network_bytes_downloaded=0` e `prefetch_completed_at=null` sono coerenti con questa omissione. Il locator HTTPS era invece presente nell'asset runtime del FINALIZE, che il Master non ha raggiunto.

### Cosa dimostra e cosa resta da correggere

Il retry Producer copre il 404 e produce un esito deterministico, ma non può rendere disponibile un oggetto che il Master continua a risolvere solo tramite `master_asset_bridge`. In R90 i byte certificati sono presenti localmente e il frammento è stato creato. La causa locale individuata è che il prewarm selettivo escludeva il ruolo `clip`; il Master riceveva dunque PREPARE senza locator nel piano e senza un prewarm del frammento già accodato. La correzione Producer include ora `clip` nel manifest e lo tratta come asset video prioritario.

1. Il Producer include ora i runtime asset col ruolo `clip` nel prewarm selettivo prima di PREPARE, con locator HTTPS, SHA, size e `certify_video=true`.
2. Ripetere un canary con lo stesso controllo: il Master deve riportare `assets_ready=1`, `prepared_assets` con SHA `230c7607...`, poi il job deve completare `FINALIZE` e consegnare l’MP4 nella sottocartella Drive R90. Solo questo chiude il ticket.

### Stato di chiusura aggiornato

- [x] Il Producer riconosce il 404 `master_asset_bridge` e restituisce `ASSET_ADMISSION_TIMEOUT` dopo il limite configurato.
- [x] Esiste una prova runtime con frammento Producer verificato e errore Master riproducibile (R90).
- [x] Il prewarm selettivo include il ruolo `clip` usato dai frammenti assembly-ready.
- [ ] Il Master usa la sorgente HTTPS firmata per il frammento invece del bridge legacy.
- [ ] Canary final job `SUCCEEDED` e MP4 finale verificato nella cartella Drive.
