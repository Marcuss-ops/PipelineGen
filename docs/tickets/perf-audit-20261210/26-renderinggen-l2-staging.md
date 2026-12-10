# 26 — B9: L2 fredda dopo Put, re-hash in StagingFinalize, fsync inutile

**Stato:** **fatto** nel codice (`RenderingGen` commit `a0c414e`; `PutStagedFile`
era già presente). Resta il deploy del worker RenderingGen.

## 26.1 `syncParentDir` prima di `os.Rename` — **fatto**

`RenderingGen/renderinggen/internal/storage/l2_write.go:92-119` faceva
`syncParentDir(filepath.Dir(p))` **prima** del rename. La directory non
conteneva ancora la entry: l'fsync non persisteva nulla e si pagava su ogni
install L2.

Fix: la chiamata è dopo `os.Rename` (dove ha senso per la durabilità della
entry). `committed = true` resta invariato. Il test storage passa.

## 26.2 L2 non riscaldata dopo `PutReader`/`PutStaged` — **fatto**

`storage.Client.PutReaderFile(ctx, hash, path)` scrive L3 dallo stesso file già
verificato e poi chiama `warmL2File`; i chiamanti con un file locale
(`materialize.go`, `segments.go`, `store_artifact.go`) lo usano al posto di
hash+open+`PutReader`. `PutStagedFile` riscalda già L2 dal sorgente prima di
chiudere lo staging. `putTimingSidecar` usa `Put` per i documenti piccoli e
`PutStagedFile` per i grandi.

`ParentFinalizer.parentInputPaths` scarica i 4 input in parallelo con ordine
preservato (`parentInputFetchConcurrency`); il claim "seriale" dell'audit era
superato. Questa parte è nel **working tree**, non in `a0c414e`, perché
`finalization.go` contiene anche modifiche non mie di un'altra sessione: non
l'ho committata per non mescolare lavoro altrui. La pubblicazione delle immagini
prescalate è passata a un pool di 4 (vedi 28.2) ed è in `a0c414e`.

Residuo consapevole: i `PutReader` generici che hanno **solo** un `io.Reader`
non possono riscaldare L2 senza rileggere i byte; non è stato aggiunto un
secondo passaggio. Chi ha un file usa `PutReaderFile`.

Misura: `l2_hit_ratio` e tempo di finalize su un job con ≥ 4 chunk.

## 26.3 `StagingFinalize` rilegge e ri-hasha — **respinto (motivato)**

`objectstore/internal/store/staging.go:184-...` verifica il digest asserted
rileggendo i byte pendenti. È deliberato: un crash, una scrittura parziale o
un writer esterno possono lasciare byte che non corrispondono al digest
incrementale, e installarli sotto l'indirizzo sbagliato è peggio di una
lettura sequenziale. La decisione è già registrata in
`RenderingGen/docs/tickets/audit-2026-12-05/P3-4-staging-rehash.md` e coperta
da `TestStagingFinalizeRehashesPendingBytes`.

Non rimuovere il re-hash. Se il costo diventa dominante, la strada è un
manifest di chunk con digest per chunk già verificati e un finalize che
ricostruisce l'hash dai digest (non dai byte), non l'eliminazione della
verifica.

## Verifica

```bash
cd RenderingGen/renderinggen && go build ./internal/storage/ ./internal/processor/ && \
  go test ./internal/storage/ ./internal/processor/
```

## Rollback

26.1: rimettere `syncParentDir` prima del rename. Non consigliato.
