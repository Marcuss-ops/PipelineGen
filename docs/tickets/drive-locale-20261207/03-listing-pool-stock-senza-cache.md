# 03 — `ListFilesRecursive` live su Drive a ogni run, senza cache

**Data:** 2026-12-07
**Priorità:** P1 (17,4 s di `handoff_resolve` solo per listare un pool che il
catalogo PostgreSQL ha già)
**Area:** `scriptpreflight` stock gate, `remote_final_job` resolve, Drive API
**Impatto:** r17b: `handoff_resolve_ms = 17.438` con pool da 132 clip in 11
sottocartelle; `012a213c`, che usa asset ID concreti, risolve in 430 ms.
**Stato:** IMPLEMENTATO in `cbd857251` — criterio `handoff_resolve_ms` **non
provato**: la run live `9c79a502` non ha listato alcuna cartella Drive (zero
righe `listing`/`stock` nel journal) e i suoi 28.031 ms di `handoff_resolve_ms`
sono 7 `resolve` di `cliprender_pg_asset_resolver` (~5 s ciascuno), cioè
catalogo PostgreSQL, non Drive. Serve una run con pool stock multi-cartella,
possibilmente due entro il TTL di 10 minuti.
**Evidenza:** `go test ./internal/platform/drive/ -run 'ListFilesRecursive' -count=1` → `ok` (snapshot condiviso e marker di refresh cross-process)

## Sintomo

```
r17b        handoff_resolve_ms  17.438   # 6 scene, pool stock per cartella
012a213c    handoff_resolve_ms     430   # 6 scene, asset_id già indicizzati
```

Il valore misurato è quasi tutto listing del pool: la cartella viene
attraversata in ampiezza a ogni `/api/script/preflight` e di nuovo in
`PUBLISHING_DOCUMENTS`, con un budget di 500 cartelle e 8 livelli, senza
cache TTL. Su una libreria che non cambia tra un run e l'altro è lavoro
ripetuto che non produce un byte nuovo.

## Causa

Due call site indipendenti chiamano l'API Drive live:

- `internal/app/wiring/scriptpreflight/stock_gate.go:252` (preflight e
  `/generate`);
- `internal/app/modules/script/remote_final_job_resolve.go:278`
  (`PUBLISHING_DOCUMENTS`).

Entrambi ricevono un `ListFilesRecursive(ctx, folderID)` e non consultano
l'indice locale che `admin ingest-stock-folder` / `drive.folder.sync`
mantengono già in PostgreSQL.

## Fix

Due opzioni, in ordine di preferenza:

1. **Catalogo come fonte:** risolvere l'albero della cartella stock dal
   catalogo PostgreSQL (stessa query che usa l'ingest), con un campo
   `indexed_at` e un refresh esplicito via `admin ingest-stock-folder`.
   Il preflight valida sul catalogo; il final job riceve lo **snapshot già
   validato** invece di ri-listare.
2. **Cache TTL come ponte:** se il catalogo non copre ancora tutti i casi,
   una cache TTL (10 minuti) per `folderID`, condivisa tra preflight e
   final job, e invalidata dall'ingest.

In entrambi i casi un pool non indicizzato deve fallire chiuso con
`STOCK_POOL_NOT_INDEXED` (o equivalente), non ripiegare silenziosamente sul
listing live a ogni run.

## Criteri di accettazione

1. Su una run con pool multi-cartella, `handoff_resolve_ms` < 1.000 ms a
   cache/catalogo caldo.
2. Nessuna chiamata `files.list` per la cartella stock in
   `PUBLISHING_DOCUMENTS` quando lo snapshot del preflight è disponibile.
3. Lo snapshot usato dal final job è identico a quello validato dal
   preflight (stessi asset ID).
4. Un refresh dell'indice (nuova clip) è visibile al run successivo senza
   riavvio del servizio.

## Aggiornamento 2026-12-07 — snapshot TTL condiviso tra preflight e final job

Scelta l'opzione 2 (cache TTL come ponte), non l'opzione 1: il catalogo non
indicizza ancora le **cartelle** (solo i file, con `parent_folder_id`), quindi
risolvere l'albero dal catalogo richiede prima uno schema per i nodi cartella.
La cache invece chiude subito il costo misurato.

| File | Modifica |
|---|---|
| `internal/platform/drive/uploader_list.go` | `ListFilesRecursive` serve uno snapshot per `folderID` con TTL `stockListingTTL = 10 min`; `InvalidateStockListing(folderID)` (vuoto = tutte) forza il refresh; le slice restituite sono copie, così un chiamante non può mutare lo snapshot. Un marker su disco più recente dello snapshot (`StockListingRefreshDir`, `WriteStockListingRefreshMarker`) fa rifare il listing al processo server |
| `internal/platform/drive/uploader.go` | nuovo stato `stockListingCache` protetto da mutex, accanto alla cache già esistente `folderIndexCache`, più `stockListingRefreshDir` |
| `internal/app/modules/drive/bundle.go` | il composition root abilita il marker con `StockListingRefreshDir(cfg.Storage.TempPath())`, la stessa root che risolve il CLI admin |
| `cmd/admin/internal/drive/ingest_stock_folder.go` | dopo un ingest che ha indicizzato almeno un file scrive il marker della cartella: best effort, un errore rimanda al TTL |

Entrambi i call site (`scriptpreflight/stock_gate.go` e
`script/remote_final_job_resolve.go`) usano `root.Drive.Reader`, quindi la
seconda lettura della stessa cartella — il preflight e poi
`PUBLISHING_DOCUMENTS` — non produce nessuna `files.list`.

Cosa coprono i test e cosa no:

| Criterio | Stato |
|---|---|
| 1. `handoff_resolve_ms` < 1.000 ms a cache calda | **da misurare live**; il costo Drive residuo a cache calda è zero (test) |
| 2. nessuna `files.list` in `PUBLISHING_DOCUMENTS` con snapshot disponibile | coperto: `TestListFilesRecursiveReusesTheStockSnapshotUntilInvalidated` (1 listing per 2 letture) |
| 3. snapshot identico tra preflight e final job | coperto dallo stesso test (stessa slice, stessi ID) |
| 4. refresh visibile senza riavvio | coperto: `TestListFilesRecursiveSeesAnOutOfProcessRefreshMarker` — un marker scritto da un altro processo fa rifare il listing alla lettura successiva; il marker di un'altra cartella non invalida quella corrente |

### Criterio 4 — invalidazione cross-process

`admin ingest-stock-folder` gira in un processo separato e non può svuotare la
cache in memoria del server. Dopo un ingest che ha indicizzato almeno un file
scrive quindi un marker in `<tempRoot>/drive/stock-listing-refresh/<folder>.refresh`
(`all.refresh` per l'invalidazione globale). `ListFilesRecursive` confronta il
mtime del marker con il `fetchedAt` dello snapshot: se è più recente rifà il
listing. Il marker non porta dati — solo il tempo — e non viene cancellato:
ogni processo server con uno snapshot precedente lo vede.

Il percorso è quello configurato (`storage.temp_dir`), lo stesso da cui il CLI
admin risolve la propria composition root, quindi i due processi si parlano
senza nuova infrastruttura. Con una temp root non condivisa tra i due processi
resta il bound del TTL, che il codice mantiene.

## Note

Il ticket [05 dell'audit Lean](../audit-lean-20261207/archive/05-avcc-profilo-canonico-unico.md)
usa lo stesso indice per il gate assembly-ready: la sonda GOP va calcolata
in ingest, non al resolve.
