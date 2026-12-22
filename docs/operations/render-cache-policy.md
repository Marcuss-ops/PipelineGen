# Policy della cache di riutilizzo render — VS-04

**Stato:** documentazione operativa, 2026-12-22 · **Ambito:** `internal/capabilities/localization/render_reuse.go`

## Identità

La chiave è `RenderReuseKey(plan, ass)` = `Fingerprint(plan)` + `:ass:<SHA256 ASS>`. Il fingerprint contiene solo fatti che cambiano i byte: sorgente, finestre/frame, FPS, ASS, stile, lingua, overlay, effetti, avcC richiesto, versione renderer. `RunID`, `SceneID`, `JobID`, `PlanRevision` e ricevuta FrameGate **non** fanno parte della chiave: certificano un utilizzo, non l'artefatto. `CertificateMS` resta nella chiave perché è la durata fisica certificata (`framegate.go:321`), non un timestamp.

## Verifica obbligatoria di un hit

Un hit è accettato solo se: (1) file locale presente e leggibile, oppure hydrate da `StorageKey`/`ArtifactURL`; (2) size uguale a quella certificata; (3) SHA256 ricalcolato uguale; (4) `RequiredExtradataSHA256` compatibile; (5) certificato copy-readiness completo (frame count, duration US, profilo, GOP). Qualsiasi fallimento è un MISS, non un errore di job. La cache è un'ottimizzazione, non l'autorità.

## Conservazione

- I record con `StorageKey` valido sono conservati per tutta la durata di una serie (minimo: tre episodi Sauce Walka).
- La cancellazione o il fallimento di un job **non** elimina i record: gli artefatti certificati sopravvivono al job.
- L'eviction è per SHA e dimensione, non per `run_id`: quando serve spazio, rimuovere prima i record senza locator remoto e poi i meno usati.
- `RenderReuseDir` (`<workdir>/render-reuse`) deve stare su disco persistente; se il workspace è tmpfs, l'hydrate da ObjectStore deve essere abilitato.

## Pubblicazione

Se il record contiene `DriveFileID`/`DriveLink`/`DriveFolderID`, un run successivo riutilizza il file già pubblicato invece di caricare di nuovo gli stessi byte. L'upload resta idempotente per SHA. La verifica remota finale (VS-19) è comunque obbligatoria.

## Osservabilità

`localized_render_reuse_total{result,reason}` è la fonte dei miss: `cache_disabled`, `lookup_error`, `no_entry`, `extradata_mismatch`, `file_missing`, `sha_mismatch`, `size_mismatch`, `bypassed_by_invalidation_scope`. In produzione `cache_disabled` deve essere 0; un valore diverso indica wiring mancante in `internal/app/wiring/localizedrender/localization_service.go`.

## Verifica del wiring

```bash
cd refactored
grep -rn 'WithRenderReuseCache\|WithRenderReuseDir' internal/app/wiring/localizedrender/
go test ./internal/capabilities/localization -run 'RenderReuse|Fingerprint' -count=1
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/metrics" | grep localized_render_reuse_total
```

## Criteri non ancora soddisfatti

Gli hit reali cross-episodio (Sauce 02 dopo Sauce 01) richiedono il binario con `3ff228b71` e un canary: restano nel ticket VS-04.
