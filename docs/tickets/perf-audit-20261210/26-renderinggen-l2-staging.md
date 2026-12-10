# 26 — B9: L2 fredda dopo Put, re-hash in StagingFinalize, fsync inutile

**Stato:** parziale. Un fix applicato, due decisioni motivate.

## 26.1 `syncParentDir` prima di `os.Rename` — **fatto**

`RenderingGen/renderinggen/internal/storage/l2_write.go:92-119` faceva
`syncParentDir(filepath.Dir(p))` **prima** del rename. La directory non
conteneva ancora la entry: l'fsync non persisteva nulla e si pagava su ogni
install L2.

Fix: la chiamata è dopo `os.Rename` (dove ha senso per la durabilità della
entry). `committed = true` resta invariato. Il test storage passa.

## 26.2 L2 non riscaldata dopo `PutReader`/`PutStaged` — **parziale (sidecar fatto)**

`putTimingSidecar` ora usa `Client.Put` per i documenti ≤ 4 MiB (warm L2/L1) e
`PutStagedFile` per quelli grandi (hash dallo stream + warm dal file sorgente),
con fallback `hash-then-PutReader` se lo staging non è disponibile. Restano da
coprire i `PutReader` generici e il `ParentFinalizer`.

`storage.go:377-385` (`PutReader`) e `staging_client.go:43-49` (`PutStaged`)
non chiamano `warmL2`. I chunk appena scritti sullo stesso worker vengono poi
ri-scaricati da L3 in serie dal `ParentFinalizer`, con SHA-256 e fsync.

**Verificato 2026-12-10:** `ParentFinalizer.parentInputPaths` è già a 4 worker
(`parentInputFetchConcurrency`) con ordine preservato; il claim dell'audit su
quel punto è superato. Restano i `PutReader` generici.

Piano per i chiamanti rimanenti (non “rileggere per scaldare”, che
raddoppierebbe l'I/O):
1. `PutReader` accetta un `io.Reader` già consumato: introdurre
   `PutReaderFile(ctx, hash, path)` per i chiamanti che hanno un file locale
   (es. `store_artifact.go:418`), che scrive su L3 e poi chiama `warmL2File`.
2. Per `PutStaged` usare il file temporaneo dello staging come sorgente di
   `warmL2File` prima di cancellarlo.
3. `ParentFinalizer`: scaricare i chunk in parallelo con
   `errgroup.SetLimit(N)` invece del ciclo seriale.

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
cd RenderingGen/renderinggen && go build ./internal/storage/ && \
  go test ./internal/storage/ ./internal/processor/
```

## Rollback

26.1: rimettere `syncParentDir` prima del rename. Non consigliato.
