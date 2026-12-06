# 19 — Il pool stock non veniva espanso dal Producer (falliva sul bridge del Master)

**Data:** 2026-12-06
**Area:** `internal/capabilities/scripts/finaljob`, `internal/app/modules/script`
**Impatto:** bloccante — ogni job con `stock_folder_id` moriva in `PUBLISHING_DOCUMENTS`
**Stato:** risolto

## Sintomo

Il job di Al Bano e Romina r2 (`job_1796563267645781886_d01a355c`) ha completato
voce e render, poi è fallito alla pubblicazione dei documenti:

```
stockpool:13jfYPcHfzcGeGWE_PPFz_ae0un6mI8MN: asset not found (source=master_asset_bridge)
```

Il Producer compilava una scena con `stock_pool_slot: true` e lasciava al Master la
risoluzione di `stockpool:<drive file id>`. Il Master non conosce quel prefisso: il
suo asset bridge risolve solo riferimenti che ha già in catalogo, e il bridge è
fuori da questo repository (vedi ticket 03/18), quindi non era correggibile lì.

## Causa

Il pool era trattato come un rinvio opaco al worker remoto, mentre il Producer ha
già tutto il necessario per sceglierne il contenuto: la libreria Drive, le righe di
catalogo delle clip e la durata esatta della scena. Due difetti si sommavano:

1. **Nessuna espansione.** `final_job_payload_builder.go` emetteva un solo slot
   per l'intera scena, quindi il Master avrebbe dovuto orchestrare un pool di 132
   sorgenti da sé, cosa che non sa fare.
2. **Listing non ricorsivo.** La libreria di Al Bano è organizzata in 11
   sottocartelle (una per video sorgente). `ListFinalJobStockFolder` leggeva un
   solo livello: alla radice della libreria ci sono solo cartelle, quindi 0 clip.
   Qualunque espansione sarebbe stata vuota e il job sarebbe ricaduto nello slot
   opaco. Lo stesso vale per ogni libreria organizzata per sorgente.

## Fix

**Producer espande il pool** (`internal/capabilities/scripts/finaljob/final_job_payload_builder.go`):

- `FinalJobStockFolderLister` + `ResolveFinalJobStockAsset`: il Producer lista la
  cartella, cicla le clip in ordine stabile di nome e crea una scena `kind=stock`
  concreta per ogni finestra da `finalJobPoolChunkMS = 4800` ms (sotto i 5 s delle
  clip, per non chiedere al Master un trim oltre la sorgente).
- L'ultima finestra della scena prende il resto esatto della durata, così la somma
  delle scene rimane identica alla timeline canonica.
- `poolExpanded` sopprime `plan.StockPool` / `planStockPoolFolderID`: un pool
  espanso non deve essere rimescolato di nuovo dal Master.
- **Nessun fallback opaco** (2026-12-06, seconda parte): se il resolver non sa
  listare la cartella, la lista è vuota o la lettura Drive fallisce, il builder
  restituisce `STOCK_POOL_NOT_EXPANDABLE` / `STOCK_POOL_EMPTY` prima del render.
  Lo slot `stockpool:` non viene più emesso.

**Listing ricorsivo** (`internal/app/modules/script/remote_final_job_resolve.go`):

- `driveStockFolderRecursiveLister` usa `ListFilesRecursive` quando il reader lo
  espone, con fallback a `ListFiles`. È lo stesso insieme che valida il gate stock
  (ticket 03), quindi l'espansione non sceglie da un sottoinsieme diverso da
  quello che il preflight ha approvato.

**Nessuna lavorazione locale dello stock.** L'espansione legge solo metadati Drive
e righe di catalogo e scrive riferimenti `velox-drive://<id>` / HTTPS con SHA-256
e durata certificate: il download, il trim e l'encode restano interamente del
worker remoto. Nessun byte di stock passa dal Producer.

## Verifica

- `go test ./internal/capabilities/scripts/finaljob/` — PASS, inclusi
  `TestFinalJobExpandsStockPoolIntoDistinctConcreteScenes` (scena da 10 s → finestre
  da 4800+4800+400 ms, asset distinti, nessuno slot),
  `TestFinalJobRejectsPoolWithoutFolderLister`, `TestFinalJobRejectsEmptyStockPool`
  e `TestFinalJobRejectsPoolListingError`.
- `go test ./internal/app/modules/script/` — PASS.
- Run reale: payload Al Bano/Romina r3, `job_1796564810741910631_dd3a1181`.

## Nota

Resta aperto il ticket 18 (libreria registrata ma non ingerita): senza le righe di
catalogo `ResolveFinalJobStockAsset` rifiuta la clip con
`has no saved media registry entry`. L'espansione non sostituisce quell'ingest,
lo presuppone.
