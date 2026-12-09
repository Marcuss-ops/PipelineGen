# 01 — Idratazione media: da N query a una query batch

**Priorità:** P0 (latenza e carico DB)
**Stato:** **FATTO nel working tree — NON in HEAD** (verificato 2026-12-09)
**File:** `internal/platform/postgres/media/media_repository.go`
**Test:** `internal/platform/postgres/media/media_repository_batch_test.go`

## 0. Stato reale al 2026-12-09 (leggere prima del resto)

Il fix descritto in questo ticket **non è committato**. La verifica diretta:

```bash
cd refactored
git show HEAD:internal/platform/postgres/media/media_repository.go \
  | sed -n '/func (s \*MediaSearcher) GetAssetsByIDs/,/^}/p'
```

A HEAD il corpo è ancora:

```go
ids := dedupeHydrationIDs(assetIDs)
out := make([]MediaAssetRecord, 0, len(ids))
for _, id := range ids {
    rec, err := s.GetAsset(ctx, id)   // N round trip
    ...
}
```

Nel working tree il corpo usa una sola statement:

```go
rows, err := s.db.QueryContext(ctx,
    `SELECT `+mediaAssetReadColumns+` FROM media_assets WHERE id = ANY($1::text[])`, ids)
```

`git status --porcelain internal/platform/postgres/media/` mostra:

```text
 M internal/platform/postgres/media/media_repository.go
 M internal/platform/postgres/media/clip_writer_helpers.go
?? internal/platform/postgres/media/media_repository_batch_test.go
```

Il file `clip_writer_helpers.go` è modificato da un'altra sessione: **non va
staged**. La procedura di commit selettivo è nel ticket
[15](15-lavoro-non-committato.md).

I test sono stati rieseguiti e passano davvero (output riprodotto):

```text
--- PASS: TestGetAssetsByIDsIsOneStatementAndKeepsOrder (0.42s)
--- PASS: TestGetManyIsOneStatementAndKeepsAuthorization (0.29s)
ok  .../internal/platform/postgres/media  0.769s
```

Nessun chiamante di produzione usa `GetAssetsByIDs` oggi (`grep -rn
"GetAssetsByIDs" internal cmd --include=*.go` trova solo la definizione): il
metodo è corretto, ma il guadagno in produzione arriva da `GetMany`, che è il
percorso di idratazione semantica realmente usato.

## 1. Sintomo

Il metodo si chiama batch ma non lo era:

```go
// prima
func (s *MediaSearcher) GetAssetsByIDs(ctx context.Context, assetIDs []string) ([]MediaAssetRecord, error) {
    ids := dedupeHydrationIDs(assetIDs)
    out := make([]MediaAssetRecord, 0, len(ids))
    for _, id := range ids {
        rec, err := s.GetAsset(ctx, id) // una SELECT per id
        ...
    }
}
```

Lo stesso schema era in `GetMany`, che idratava i risultati della ricerca
semantica chiamando `fetchAssetForWorkspace` una volta per id. Con 35 asset
risolti in un handoff, il costo era 35 round trip seriali; la misura del
2026-12-07 attribuiva a sette risoluzioni una parte rilevante dei ~28 s di
`handoff_resolve` (la cifra include altro, non solo SQL).

## 2. Correzione applicata

### 2.1 `GetAssetsByIDs`

```go
rows, err := s.db.QueryContext(ctx,
    `SELECT `+mediaAssetReadColumns+` FROM media_assets WHERE id = ANY($1::text[])`, ids)
...
byID := make(map[string]MediaAssetRecord, len(ids))
for rows.Next() {
    rec, scanErr := scanMediaAssetRecord(rows)
    ...
    byID[rec.ID] = *rec
}
out := make([]MediaAssetRecord, 0, len(byID))
for _, id := range ids { // ordine deduplicato di input
    if rec, ok := byID[id]; ok {
        out = append(out, rec)
    }
}
```

- La proiezione resta `mediaAssetReadColumns`, la stessa di `GetAsset` e
  `FindByHash`: nessuna colonna può divergere.
- Gli id mancanti sono ancora saltati (idratazione best-effort).
- L'ordine è ricostruito dalla lista deduplicata, non dall'ordine del planner.

### 2.2 `GetMany`

`fetchAssetForWorkspace` è stata sostituita da `fetchAssetsForWorkspace`, che
esegue una sola SELECT con lo stesso predicato di workspace:

```sql
SELECT id, name, title, source, media_type, category, language,
       tags, search_text, duration_ms, lifecycle_state,
       youtube_video_id, youtube_url, start_time, end_time, style,
       asset_kind, semantic_role
FROM media_assets
WHERE id = ANY($1::text[])
  AND workspace_id = $2   -- solo quando l'actor porta un workspace
```

Il filtro `IsSearchableLifecycleState` resta in memoria, esattamente come
prima. Un asset di un altro workspace o non ricercabile non entra nel
risultato.

## 3. Test di regressione

`media_repository_batch_test.go` usa il `statementCounter` già presente nel
package (un `pgx.QueryTracer`) e richiede:

- `GetAssetsByIDs` con 8 id (duplicato e mancante inclusi) → **1** statement;
- `GetAssetsByIDs` con 2 id → **1** statement;
- ordine restituito = ordine deduplicato richiesto;
- `GetMany` con workspace `ws-a` → **1** statement, esclude `ws-b` e
  `ARCHIVED`, preserva l'ordine;
- `GetMany` con `IsSystem` → **1** statement, vede anche `ws-b`.

I test sono gated da `TEST_POSTGRES_DSN` e **skippano** (mai finti verdi) su
`go test ./...` ermetico.

## 4. Comandi eseguiti

```bash
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media \
  -c "CREATE DATABASE pipelinegen_media_test"   # una volta, se assente

cd refactored
TEST_POSTGRES_DSN="postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable" \
  go test ./internal/platform/postgres/media/ -count=1
```

Esito: `ok ... 31.133s`.

## 5. Verifica finale del repository

```bash
cd refactored
make verify-agent
```

Esito: **PASS** (`verify-changed-components ... final=PASS`,
`✅ agent development verification passed`).

Le prime esecuzioni erano fallite per una sessione concorrente che stava
modificando `internal/capabilities/script/`, `scripts/gencore/`,
`scripts/performance/` e `staging/` (errori di sintassi, firme di test non
aggiornate, file non formattati). Dopo la finestra di quiete è stato applicato
solo `gofmt` ai loro file; nessuna modifica di comportamento.

## 6. Cosa resta

- **Committare** il fix e il test con la procedura del ticket 15. Finché resta
  nel working tree, un `git checkout` o un `git stash` lo cancella.
- Nessun chiamante in-tree usa `GetAssetsByIDs` oggi. Il metodo resta perché è
  l'API batch del repository; quando un consumatore idrata più asset deve usare
  questo, non un ciclo su `GetAsset`.
- Per richieste molto grandi (migliaia di id) valutare un chunking esplicito
  (es. 500 id per statement) per non superare il limite di parametri. Non è
  necessario per i batch osservati (35–100).
- `GetMany` continua a filtrare `IsSearchableLifecycleState` in memoria: è
  deliberato, perché la query non deve dipendere dall'allow-list per
  l'autorizzazione. Non spostare quel filtro nella SQL senza un test che provi
  che un asset `ARCHIVED` non entra comunque nel risultato.
