# 03 — `ListFilesRecursive` live su Drive a ogni run, senza cache

**Data:** 2026-12-07
**Priorità:** P1 (17,4 s di `handoff_resolve` solo per listare un pool che il
catalogo PostgreSQL ha già)
**Area:** `scriptpreflight` stock gate, `remote_final_job` resolve, Drive API
**Impatto:** r17b: `handoff_resolve_ms = 17.438` con pool da 132 clip in 11
sottocartelle; `012a213c`, che usa asset ID concreti, risolve in 430 ms.
**Stato:** APERTO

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

## Note

Il ticket [05 dell'audit Lean](../audit-lean-20261207/05-avcc-profilo-canonico-unico.md)
usa lo stesso indice per il gate assembly-ready: la sonda GOP va calcolata
in ingest, non al resolve.
