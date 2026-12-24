# LF-03 · `PUBLISHING_DOCUMENTS_FAILED`: `final-fragment` non trovato dal Master e spool CAS

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P0
**Area:** pubblicazione artefatti, handoff Producer→Master, upload worker
**Impatto:** 15 job falliti dal 23/12 (più 3 `ENQUEUE_FAILED` con spool CAS).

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
