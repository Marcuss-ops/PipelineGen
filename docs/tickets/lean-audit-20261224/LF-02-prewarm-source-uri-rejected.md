# LF-02 · Prewarm asset rifiutato dal Master: `HTTP 400 source_uri_rejected`

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P0
**Area:** prewarm asset, oggetti objectstore, validazione Master
**Impatto:** ogni job fa 1 roundtrip inutile; il prefetch non porta a termine il download,
gli asset vengono riscaricati in FINALIZE (byte/trasferimento doppi).

## Evidenza misurata

- Log 24/12 08:37 (`job_1798101438619252300_0456e596`, v1.4.101):
  ```
  asset prewarm starting run_id=run_3195a472-... worker=host_57_129_132_133 assets=2
  asset prewarm request failed (best effort) ... assets=2 refreshed=0
  err=HTTP 400: {"error":"source_uri_rejected","index":0,"ok":false}
  ```
- Presente su tutti i job del 23/12 sera e 24/12 (identico `assets=2`).
- Il fix `a70b20d04` (preferire `drive_file_id` in `remote_final_job_prewarm.go`) è
  deployato (`6ad4d0278`) ma il 400 persiste: per i fragment/objectstore non c'è un
  `drive_file_id` e viene inviata la signed `source_uri` dell'objectstore.

## Causa radice (file per file)

1. `internal/app/modules/script/remote_final_job.go` (righe ~361-389): il prewarm
   selettivo costruisce `AssetPrewarmItem` da `prewarmmanifest.Build(...)` passando sia
   `DriveFileID` sia `SourceURI`; se la `source_uri` è presente, il Master la valida per
   prima.
2. `internal/capabilities/scripts/finaljob/final_job_objectstore.go::signStoredFinalJobObject`
   produce `url: "velox-asset://<sha>"` e `source_uri: "https://<objectstore>/objects/<sha>?expires=...&sig=..."`.
   Il Master non accetta l'host firmato.
3. `internal/app/wiring/localizedrender` non centra: il problema nasce a monte.
4. Master (`VeloxEditiingg/DataServer/internal/handlers/server/pipeline/asset_prewarm.go`,
   righe 83 e 255-267): `validateAssetPrewarmSourceURI` pretende `https` e poi
   `ValidateExternalURL(raw, cfg.AllowedExternalDomains, ...)`;
   `ssrf_url.go::ValidateExternalURL` accetta già gli schemi interni
   `velox-asset://` / `velox-drive://` (riga 106-113) ma **non** il path https dell'objectstore
   se il dominio non è in allowlist.

## Soluzione completa

### A. Producer — non inviare `source_uri` quando c'è un Drive id

`internal/app/modules/script/remote_final_job.go` (loop prewarmmanifest, righe ~368-389):
```go
for _, m := range batch {
    item := remotejob.AssetPrewarmItem{
        SHA256: m.SHA256, SizeBytes: m.SizeBytes, Kind: m.Kind,
        MIMEType: m.MIMEType, DriveFileID: strings.TrimSpace(m.DriveFileID),
        CertifyVideo: m.CertifyVideo,
    }
    // una sola locator: il Drive id vince e azzera source_uri (il Master rifiuta
    // la source_uri firmata dell'objectstore con 400 source_uri_rejected)
    if item.DriveFileID == "" {
        item.SourceURI = strings.TrimSpace(m.SourceURI)
    }
    if item.DriveFileID == "" && item.SourceURI == "" { continue }
    items = append(items, item)
}
```
Nota: la patch `a70b20d04` in `remote_final_job_prewarm.go` copre già step 1 e 1b; va
applicata anche qui per coerenza (prewarm selettivo dei fragment).

### B. Producer — locator accettato dal Master per asset objectstore

`internal/capabilities/scripts/finaljob/final_job_objectstore.go`:
`signStoredFinalJobObject` deve esporre anche il riferimento canonico `velox-asset://<sha>`
come locator di prewarm (non solo nella URL map del runtime). Aggiungere al manifest:
```go
// prewarmmanifest.Asset
CanonicalURI string `json:"canonical_uri,omitempty"` // "velox-asset://<sha>"
```
e in `Build` valorizzarlo da `ra.URL` quando `strings.HasPrefix(ra.URL, "velox-asset://")`.

### C. Master — accettare lo schema canonico nel prewarm

`VeloxEditiingg/DataServer/internal/handlers/server/pipeline/asset_prewarm.go`
`validateAssetPrewarmSourceURI`:
```go
// prima di pretendere https, accetta i locator canonici interni
if _, err := assetref.ParseCanonicalWire(raw); err == nil {
    return nil
}
parsed, err := url.Parse(raw) // poi il controllo https esistente
```
e in `assetPrewarmAsset` far risolvere il `canonical_uri` con lo stesso bridge usato da
`ValidateExternalURL` (`assetref` → master_asset_bridge), senza scaricare l'URL via rete.

In alternativa immediata (configurazione, nessun codice): aggiungere l'host di
`OBJECTSTORE_PUBLIC_URL` alla variabile Master `VELOX_ALLOWED_EXTERNAL_DOMAINS` e
riavviare il Master. `asset_prewarm` verificherà con `ValidateExternalURL`.

### D. Osservabilità e fail-fast

`internal/app/modules/script/prewarm_batcher.go`: aggiungere
`asset_prewarm_failures_total{reason}` (reason estratto dal corpo HTTP) e loggare il
locator rifiutato (`index`, `has_drive`, `source_host`).
Se il prewarm fallisce con 400, non bloccare il job (è best-effort) ma esporre il
contatore per l'allarme.

## Test

1. Producer `internal/app/modules/script/remote_final_job_prewarm_test.go`:
   - già presente `TestBuildFinalJobPrewarmItemsPrefersDriveIDOverSourceURI`;
   - aggiungere caso prewarmmanifest con `DriveFileID != ""` → `SourceURI` vuota.
2. Master `asset_prewarm_test.go` (repo VeloxEditiingg):
   - `TestValidateAssetPrewarmSourceURIAllowsCanonicalVeloxAsset`;
   - `TestAssetPrewarmRejectsUnknownSourceURI` (non regressione allowlist).
3. Test di integrazione: job canary → log `asset prewarm accepted` e
   `prewarm_offered == prewarm_used` nel timing.

## Criteri di chiusura

- [ ] Nessun `source_uri_rejected` nei log per un job completo (canary).
- [ ] `prewarm_batcher` registra `asset prewarm accepted ... assets=N`.
- [ ] `prewarm_offered/used` coerente (>=1 asset usato, 0 mismatch SHA).

## Implementazione

Implementazione 2026-12-24: il prewarm manifest invia un solo locator (Drive id vince e azzera `source_uri`) in `remote_final_job.go`; Master accetta `velox-asset://` canonico in `validateAssetPrewarmSourceURI`; test prewarm verdi. Manca canary live.

**Verifica post-deploy 2026-12-24 08:56 UTC (server `4a8555f99`):** canary `job_1798102611562933506_efcec988` → log `asset prewarm starting ... assets=2` e `asset prewarm request failed (best effort) ... refreshed=0 err=HTTP 400: {"error":"source_uri_rejected","index":0}`. Il fix Producer è attivo ma il rifiuto persiste: il blocco residuo è l'allowlist Master (`VeloxEditiingg`, host objectstore `77.93.152.122` non in `VELOX_ALLOWED_EXTERNAL_DOMAINS`, commit Master `2c1f9aec` in attesa di push/release). Ticket resta IN CORSO/BLOCCATO lato Master.
