# Media search: idratazione nella stessa query (N+1 eliminato)

**Data:** 2026-12-03
**Priorità:** P1
**Stato:** **CHIUSO**
**Area:** `internal/platform/postgres/media/media_searcher.go`

## 1. Problema

`MediaSearcher.Search` e `HybridSearch` ordinavano gli asset con una query e poi
chiamavano `fetchAsset` per ogni hit ammesso: una pagina di 100 risultati costava
**101 statement**. La query di idratazione, inoltre, rileggeva l'asset con la
sola `WHERE id = $1`: i predicati di workspace e lifecycle che avevano ammesso
l'hit non venivano ripetuti, quindi un asset ritirato nel frattempo poteva
ancora essere restituito (divergenza di snapshot).

## 2. Intervento

- Nuova costante `mediaSearcherHydrationColumns` con la proiezione di
  `media_assets` nell'ordine dei campi di `assetRow`, qualificata con l'alias
  `a` perché entrambe le query fanno già `JOIN media_assets a`.
- `assetRow.scanTargets()` restituisce le destinazioni di scan nello stesso
  ordine: la scansione avviene in un colpo solo (`asset_id`, `similarity`, 16
  colonne).
- `Search`: aggiunge la proiezione alla SELECT esistente.
- `HybridSearch`: la CTE `fused` aggrega la subquery `dense ∪ lexical`
  (`SUM(score)`, `GROUP BY asset_id`) e la SELECT finale fa
  `JOIN media_assets a` prima di ordinare e limitare.
- `fetchAsset` e il loop di idratazione per-hit sono stati rimossi.
- `minScore` viene applicato dopo lo scan, come prima; l'ordine e lo score
  restituiti sono invariati.

Effetto: una pagina di ricerca è **una sola statement**, e la riga idratata è
quella che ha superato gli stessi predicati di workspace/lifecycle della
classifica.

## 3. Verifiche

```text
$ TEST_POSTGRES_DSN=postgres://…/pipelinegen_media_test?sslmode=disable \
  go test ./internal/platform/postgres/media \
  -run 'TestCutover|TestHNSW|TestVector' -count=1
ok  …/internal/platform/postgres/media  28.461s
```

Coperti in particolare: `TestCutover_FilteredVectorSearchReturnsCorrectAsset`
(ricerca filtrata), `TestCutover_WorkspaceIsolationFailClosed` (isolamento
workspace), `TestHNSW_FilteredANNRecall` (nessuna pagina vuota falsa) e
`TestHNSW_MediaSearcherPinsProductionFamily`.

## 4. Benchmark before/after (misura reale)

Fixture: 100 asset `image` attivi con embedding, family testuale canonica,
PostgreSQL 18 + pgvector, `Limit=100`, 20 iterazioni, `-benchmem`.

| Forma | ns/op | ms/op | B/op | allocs/op |
|---|---:|---:|---:|---:|
| Prima (1 + N statement) | 53.089.390 | 53,09 | 268.715 | 7.825 |
| Dopo (1 statement) | 9.244.980 | 9,24 | 188.913 | 2.755 |

Riduzione: **-82,6% tempo**, **-29,7% byte**, **-64,8% allocazioni** per pagina.
Il guadagno viene dal numero di round trip (101 → 1), non da una micro-ottimizzazione.

Il benchmark è tracciato in `media_searcher_bench_test.go` e si esegue con:

```bash
TEST_POSTGRES_DSN=postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable \
  go test ./internal/platform/postgres/media -run '^$' \
  -bench BenchmarkMediaSearcherSearch -benchmem
```

Senza `TEST_POSTGRES_DSN` il benchmark fa `Skip` (vedi [05](05-POSTGRES-GUARD.md)).

## 5. Acceptance

1. [x] Una pagina di ricerca usa una sola statement.
2. [x] L'idratazione ripete i predicati workspace/lifecycle della classifica.
3. [x] Ordine, score, `minScore` e filtri invariati.
4. [x] Test pgvector verdi sui package toccati.
5. [x] Benchmark before/after con numeri reali e comando documentato.
