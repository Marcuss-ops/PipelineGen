# Pool stock misti e normalizzazione non distruttiva

Riferimento operativo per i ticket 05 del postmortem 2026-12-15 e 10/11 della
risoluzione Garlasco. Il comportamento fail-closed resta invariato: nessun job
usa un asset non assembly-ready.

## Preflight e selettore runtime

- Un `stock_bindings` con `folder_id` Drive passa il preflight se esiste almeno
  un asset `READY` + `copy_eligible=true` (`assembly-ready`).
- Un pool misto (es. 24 pronti su 240) produce il warning
  `STOCK_POOL_PARTIAL: 24/240 assets assembly-ready; 216 skipped pending
  non-destructive normalization (...)` e il comando suggerito:
  `admin ingest-stock-folder --folder-id <id> --normalize-mode=derived`.
- Il preflight fallisce (422) solo se il pool non è verificabile, se
  `Certified==0` o se `DriveFiles==0`.
- Il selettore runtime (`stockpool.Verdict`) e
  `stockDriveReference` rifiutano le righe non assembly-ready anche se la
  cartella contiene file validi: il warning non allarga mai la selezione.
- `handler_preflight_stock.go` propaga i warning stock in `report.Warnings`.

## Normalizzazione derivata (default)

`admin ingest-stock-folder` e `admin onboard-folder` accettano:

- `--normalize-mode=derived` (default): i file fuori profilo vengono
  transcodificati nel profilo `assembly-ready` (H.264 closed-GOP 2 s, 24 fps,
  1920x1080) e pubblicati come file nuovi nella sottocartella Drive
  `_normalized/` della cartella sorgente. Il nome è content-addressed; i
  metadata includono `provider.source_asset_id`, `provider.source_drive_file_id`,
  `provider.normalization_mode=derived`, `provider.normalization_profile=assembly_ready_v1`,
  `provider.copy_eligible=true`, `provider.normalized_sha256`. Gli originali non vengono mai
  sovrascritti.
- `--normalize-mode=off` / `--normalize=false`: solo audit/indicizzazione, senza
  derivati (compatibilità con i comandi storici).
- `--normalize-mode=inplace`: riservato; richiede esplicitamente
  `--allow-inplace-overwrite` su `ingest-stock-folder` ed è rifiutato da
  `onboard-folder`. Non usarlo sugli originali dell'utente.

## Wiring admin e prerequisiti

- `internal/app/wiring/compose_admin.go::ComposeAdmin` è l'unico punto che
  collega `CanonicalAssetWriter`/`AssetCommitter` a `root.Outbox.Dispatcher`.
  `onboard-folder`, `ingest-stock-folder` e `index-drive-clip` non fanno più
  rebinding manuale.
- I comandi che scrivono nel catalogo media chiamano
  `requireCanonicalMediaDB` (`cmd/admin/internal/drive/media_prerequisites.go`)
  prima di Drive e terminano con exit 2 e `doctor.ErrPrerequisites` se manca
  `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` o il DSN.
- Wrapper operativo: `scripts/with-velox-media-env <comando>` carica in modo
  sicuro `.env` senza stampare segreti e verifica i due requisiti media prima
  di eseguire il comando.

## Verifica rapida

```bash
go test ./cmd/admin/internal/drive ./internal/capabilities/script ./internal/app/wiring/scriptpreflight -count=1
scripts/with-velox-media-env bin/admin ingest-stock-folder --folder-id <id> --normalize-mode=derived
```
