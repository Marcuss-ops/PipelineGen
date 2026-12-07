# Stock pool: il preflight è verde ma il Master sceglie un file che il suo asset bridge non risolve

**Status:** RISOLTO (2026-12-07) — il Producer non emette più `plan.StockPool`; il Master scarta il prefisso `stockpool:` prima di risolvere il Drive file.
**Priority:** P1 (spreca TTS e 49 render, blocca la pubblicazione)
**Area:** Final job / stock pool / master asset bridge / preflight
**Observed:** 2026-12-06, run `produzioni-20261206`
**Job:** `job_1796547742293643777_b258ca69` (r16)
**Payload:** `ops/jobs/produzioni-20261206/contorno-inchiesta-2026.v29-remy-it-20261206.generate.json`
**Cartella pool:** `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` (De Gennaro)

## Errore

Preflight verde:

```json
{"ok":true,"errors":null,"delivery_mode":"final_video","clips":27}
```

Il job completa script, voiceover e 49 render, poi fallisce in
`PUBLISHING_DOCUMENTS`:

```text
remote final job: remote job job_4a24c896276e0032 ended FAILED:
preparation task ...-source-discovery-... ended FAILED:
compiled_plan_asset_resolution_failed video.source.certify.v1:
resolve source: common asset resolver: assets[0].uri:
failed to download velox asset 1MzozAnr_ZAkRvEzxXvDGBYcGIHxNyoi_:
failed to download velox asset stockpool:1MzozAnr_ZAkRvEzxXvDGBYcGIHxNyoi_:
asset not found (source=master_asset_bridge)
```

L'asset scelto è ancora un **Drive file id grezzo** (`1MzozAnr…`), non un
`yt_…` del catalogo. È la stessa firma del ticket 50, con una differenza
importante: il gate Producer introdotto da quel ticket (preflight e `/generate`
risolvono tutti i file video della cartella con
`MediaSearcher.ResolveByDriveFileIDs`) qui è passato.

## Perché il gate Producer non basta

`PreflightStockPool` (`internal/app/wiring/scriptpreflight/stock_gate.go`)
elenca i file della cartella e li risolve **nel catalogo PostgreSQL del
Producer**. Il final job invece risolve `stockpool:<drive id>` con
`master_asset_bridge`, un registro diverso. Le due letture possono divergere:

1. il Producer certifica il file, il bridge del Master non ha la riga (drift
   tra piani, o bridge che non vede gli asset `ACTIVE` di quella cartella);
2. `ListFiles` elenca un solo livello, mentre l'espansione del pool sul Master
   può raggiungere sottocartelle: il file scelto non è mai stato validato.

Il punto 1 è coerente con tutti i dati disponibili: lo stesso elenco è stato
accettato dal preflight e rifiutato dal bridge. Il punto 2 resta da escludere
verificando se `1MzozAnr…` è figlio diretto di `1QoY…`.

## Impatto

- Un job da 49 scene (circa 38–47 minuti di prodotto) viene speso e perso.
- L'operatore non ha modo di sapere prima se il pool è assemblable: il verde
  del preflight è più debole del contratto che il Master applica davvero.
- Ogni nuovo payload con `stock_pool_slot` su una cartella mista ricade nello
  stesso rischio.

## Criteri di accettazione

1. Il pool è considerato valido solo se **lo stesso registro che risolve
   l'handoff** (`master_asset_bridge`) sa risolvere ogni file che il Master può
   estrarre; in alternativa il Master filtra i candidati agli asset indicizzati
   o risolve direttamente il Drive file.
2. La validazione copre esattamente lo stesso insieme che il Master può
   selezionare (stessa ricorsione/sottocartelle).
3. Un file non risolvibile produce 422 in preflight, non un errore in
   `PUBLISHING_DOCUMENTS` dopo l'85%.
4. Test di contratto: cartella con un file certificato dal Producer ma assente
   dal bridge → submit rifiutato con l'id del file.
5. Il log del final job cita il file scelto e il motivo del miss, non solo
   `asset not found`.

## Implementazione (2026-12-06)

1. **Enumerazione ricorsiva.** `drive.Uploader.ListFilesRecursive` percorre la
   cartella e le sottocartelle con limiti espliciti (500 cartelle, 8 livelli),
   visita ogni folder id una volta e deduplica i file per id.
   `scriptStockFoldersGate` usa il listing ricorsivo quando il lister lo
   espone, quindi il set validato copre ciò che il Master può espandere
   (criterio 2).
2. **Fail-closed.** `checkStockPool` non degrada più a warning: lettore Drive
   assente, registro senza batch lookup, errore Drive o `found=false`
   producono un **problema**, quindi 422 sia in preflight sia su `/generate`
   (criterio 3). Un pool che non si può verificare non è un pool verde.
3. **Test di contratto.** `stock_gate_pool_test.go` copre la sottocartella con
   un file non indicizzato; `handler_preflight_pool_test.go` copre 422 su
   pool non indicizzato, 422 su Drive in errore e 422 su lettore assente;
   `uploader_list_test.go` copre la ricorsione con ciclo di folder. Il caso
   «file certificato dal Producer ma assente dal bridge» (criterio 4) è
   coperto come 422 lato Producer solo per il registro del Producer: il
   bridge è un secondo registro, non presente in questo workspace.

## Chiusura (2026-12-07)

- **Deploy:** la normalizzazione `stockpool:` viaggia su Master 51 `1.4.56`
  (`71e2936b`, digest `e4cbe03e…61c9`) e sul Worker `1f39a3f5` dal rollout
  delle 11:24–11:27 UTC (VeloxEditiingg `9dbb274a`, Level-D smoke 11:24Z).
- **Producer:** un pool folder-only che non produce scene concrete fallisce
  con `STOCK_POOL_NOT_EXPANDED` prima del FINALIZE
  (`final_job_payload_builder.go`); il piano non contiene più
  `plan.StockPool`. Un pool espanso continua a emettere scene e asset
  concreti.
- **Master:** `stockPoolDriveFileID` in
  `DataServer/internal/assets/service.go` rimuove il prefisso prima di
  `NewDeferredDrive`; `DeferredDriveReference` e
  `ResolveDeferredDriveSource` risolvono il Drive file id nudo, non
  `stockpool:<id>`. Il prefetch può continuare a usare l'identità di piano,
  ma il locator che arriva a Drive è quello corretto.
- **Test:** `TestBuildFinalJobPayloadsRejectsUnexpandedStockPool` (Producer);
  `TestStockPoolDriveFileIDUnwrapsPlanIdentity`,
  `TestDeferredDriveReferenceUnwrapsStockPool`,
  `TestAssetServiceResolveDeferredDriveSourceUnwrapsStockPool` (Master).
- **Verifica:** `go test ./internal/capabilities/scripts` (refactored) PASS;
  `go test ./DataServer/internal/assets ./shared/assetref` PASS;
  `go build ./...` in entrambi i repo PASS.

Residuo consapevole: i piani legacy già in coda possono ancora contenere
`stockpool:<id>`; il Master ora li risolve. La selezione/shuffle resta lato
Master per i piani legacy, mentre i nuovi piani arrivano già espansi.
Il criterio 5 (log del miss nel bridge remoto) resta nel repository del Master
ed è coperto dal nuovo errore che nomina l'asset risolto.

## Note

Collegati:
[`../de_gennaro_contorno_20261204/50-stock-pool-file-non-indicizzato.md`](../de_gennaro_contorno_20261204/50-stock-pool-file-non-indicizzato.md)
e
[`../de_gennaro_contorno_20261204/54-stock-pool-failure-late-publishing.md`](../de_gennaro_contorno_20261204/54-stock-pool-failure-late-publishing.md),
entrambi chiusi come RESOLVED con la nota esplicita che la selezione Master
resta aperta. Questo ticket riapre quel residuo con l'evidenza del 2026-12-06.

Verifica runtime (2026-12-06): con il payload
`ops/jobs/contratti-validazione-20261206/payload.generate.json` il Producer
instrada ora il pool folder-only al piano stock del final job, ma il Master
fallisce con `failed to download velox asset
stockpool:1k8GbV9Jg0X_Yi2VR_4wWAyIQWW1GPyhq: asset not found
(source=master_asset_bridge)`. È lo stesso residuo del bridge: nessuna
modifica possibile in `refactored/`. La variante `payload.run.json` usa un
asset concreto e completa la run.
