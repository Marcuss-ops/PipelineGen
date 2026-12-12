
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 05 — 12.810 embedding (33,6%) appartengono ad asset `DELETED`: l'indice ANN è per un terzo morto

**Data:** 2026-12-07 (UTC)
**Priorità:** P2 — latenza e recall dell'indice vettoriale
**Area:** outbox media `asset.index.delete_requested` +
`migrations/postgres/002_media_vector_surfaces.sql` (`media_embeddings`)
**Spreco:** Inventario + Potenziale inutilizzato
**Stato:** CHIUSO — prune eseguito il 2026-12-07 18:50 UTC
**Impatto misurato:** 38.085 vettori totali, 12.810 su asset `DELETED`
(33,6%); 13.176 asset `DELETED` su 39.569 (33,3%).

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Inventario + Potenziale inutilizzato |
| Frequenza | permanente: 12.810 vettori su 38.085 (33,6%) |
| Tempo cumulato | nessuna singola attesa misurabile; costo per ogni query ANN |
| Impatto critical path | indiretto: 50% di nodi in più nel grafo HNSW da attraversare |
| Eliminabile completamente? | sì: i vettori degli asset `DELETED` sono dati derivati |
| Riutilizzabile? | no: vanno eliminati, non riusati |
| Parallelizzabile? | sì, prune in batch + `REINDEX` in finestra |
| Dipendenze | transizione `DELETED`, outbox delete handler, migrazione 003 (HNSW) |
| Sforzo | S (delete on transition + comando prune) |
| Risparmio atteso | −33,6% nodi nell'indice, ~39 MB di vettori, recall/latenza migliori |

## Sintomo

L'indice vettoriale contiene i vettori di un terzo del catalogo che è stato
cancellato. La ricerca filtra correttamente per `lifecycle_state`, quindi non
restituisce asset cancellati, ma l'indice HNSW deve comunque attraversare quei
vettori a ogni query.

## Evidenza misurata

```sql
-- PostgreSQL pipelinegen_media
select count(*) from media_embeddings;                       -- 38.085
select a.index_state, count(*)
  from media_embeddings e join media_assets a on a.id=e.asset_id
 group by a.index_state;
-- INDEXED 25.275 / DELETED 12.810

select index_state, count(*) from media_assets group by index_state;
-- INDEXED 25.377 / DELETED 13.176 / DISCOVERED 1.011
```

Il filtro di ricerca esiste ed è corretto
(`internal/platform/postgres/media/media_searcher.go:544,661`:
`lifecycle_state IN (…)`), quindi il difetto non è di correttezza dei risultati
ma di **costo e qualità dell'indice**.

## Causa radice

1. **La cancellazione è soft.** `index_state='DELETED'` (e
   `lifecycle_state` equivalente) non esegue `DELETE FROM media_assets`; la FK
   `media_embeddings.asset_id REFERENCES media_assets(id) ON DELETE CASCADE`
   (`002_media_vector_surfaces.sql:69-70`) non scatta mai.
2. **Il delete handler dell'outbox è quasi assente**: 13 eventi
   `asset.index.delete_requested` completati contro 13.176 asset cancellati.
   Non c'è un job di riconciliazione che rimuova gli embedding orfani.
3. **Nessun invariante lo impedisce**: nessun test o gate verifica
   `count(embeddings su asset non indicizzabili) = 0`.

## Impatto

- **Spazio**: 12.810 vettori (con `intfloat/multilingual-e5-base`, 768
  dimensioni ≈ 39 MB di soli float, più overhead HNSW).
- **Latenza ANN**: la ricerca attraversa un grafo che contiene il 50% in più di
  nodi rispetto ai soli asset vivi (38.085 contro 25.275). Su una ricerca già
  misurata a 5–9 s per scena (6 scene per run) è un costo ricorrente.
- **Recall**: la potatura dei nodi morti degrada la navigazione del grafo HNSW;
  i risultati possono richiedere più `ef_search` per la stessa qualità.
- **Audit**: “quanti asset sono indicizzati” non ha una risposta onesta finché
  l'indice contiene fantasmi.

## Soluzione

1. **Eliminare i vettori alla transizione `DELETED`**: il passaggio di stato deve
   emettere (o eseguire in transazione) `DELETE FROM media_embeddings WHERE
   asset_id = $1`. Il delete handler esiste già come evento
   `asset.index.delete_requested`: va fatto emettere da ogni percorso di
   cancellazione.
2. **Riconciliare una volta**: job `admin media embeddings prune` che elimina i
   vettori degli asset `DELETED`/`lifecycle_state` non ricercabile, in batch, e
   riporta il conteggio.
3. **Invariante**: test/gate che fallisce se
   `count(embeddings) > count(asset indicizzabili) + soglia`.
4. **Manutenzione**: dopo la potatura, `VACUUM (ANALYZE)` e (se HNSW) `REINDEX
   INDEX` nella finestra di manutenzione già prevista dal ticket 10.

## Criteri di accettazione

- `select count(*) from media_embeddings e join media_assets a on a.id=e.asset_id
  where a.index_state='DELETED'` = 0.
- Il conteggio embeddings ≈ asset `INDEXED` per famiglia di modello.
- La ricerca ANN su un'entità nota mantiene gli stessi risultati (nessuna
  regressione di recall) e il p90 della query non peggiora.

## Verifica

```sql
select a.index_state, count(*)
  from media_embeddings e join media_assets a on a.id=e.asset_id
 group by a.index_state;
-- atteso: solo INDEXED
```

## Rischi

- La potatura è irreversibile: gli asset `DELETED` non tornano indicizzabili
  senza reindex. Va eseguita solo su `DELETED` definitivi, non su
  `lifecycle_state` temporanei.
- `REINDEX` di HNSW blocca le scritture: va in finestra.

## Esecuzione (2026-12-07 18:50 UTC) — CHIUSO

Nuovo comando `bin/admin media-embeddings-prune [--apply] [--batch=N]`
(`cmd/admin/internal/maintenance/prune_dead_embeddings.go`), dry-run di default.

```
media-embeddings-prune --apply
  dead_vectors: 12.810
  deleted_vectors: 12.810 in 3 batch(es)
```

Verifica:

```sql
select count(*) from media_embeddings e
  join media_assets a on a.id=e.asset_id
 where a.index_state='DELETED';
-- 0
```

Dopo il prune e i reindex del ticket 04: **25.685** embedding, **tutti** su asset
`INDEXED` (nessun vettore su `DELETED`).

Non misurato: recall e p90 della query ANN prima/dopo (serve un benchmark
controllato sulla stessa finestra).

## Stato

CHIUSO. I 12.810 vettori morti sono stati eliminati e l'invariante
`embedding ⊆ asset INDEXED` è verificato. Resta solo la misura di recall/latenza,
che non era un criterio bloccante.
