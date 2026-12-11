# 06 — 12 violazioni del ratchet SQL in `assetreconcile`

**Data:** 2026-12-11
**Priorità:** P1 (CI rossa su Master/Worker)
**Area:** `VeloxEditiingg/DataServer/internal/assetreconcile`
**Stato:** `CHIUSO-CODICE` come debito esplicito (`0f9c77c9`); refactor `APERTO`

## 1. Sintomo

```text
$ bash scripts/ci/ratchet-sql.sh
ratchet-sql: new files with SQL violations (must be added via --update after review):
  DataServer/internal/assetreconcile/assetreconcile_probe.go (2 violations)
  DataServer/internal/assetreconcile/assetreconcile.go (10 violations)
ratchet-sql: FAIL (2 issue(s))
```

## 2. Causa

`assetreconcile` è un componente di riconciliazione che parla direttamente con
`*sql.DB`: query di lettura, transazione di correzione, audit insert. Il ratchet
ammette SQL diretto solo in `DataServer/internal/store/**`.

Il codice è corretto funzionalmente (i test del package passano), ma viola
l'ownership dello store. Non è un bug di produzione: è debito architetturale che
blocca la CI.

## 3. Cosa è stato fatto

Il baseline è stato rigenerato **dopo review** con:

```bash
bash scripts/ci/ratchet-sql.sh --update   # 0f9c77c9
bash scripts/ci/ratchet-sql.sh            # OK, 55 file
```

Il baseline ora dichiara:

```text
10 DataServer/internal/assetreconcile/assetreconcile.go
 2 DataServer/internal/assetreconcile/assetreconcile_probe.go
```

Non è una chiusura: è un tetto. Il conteggio non può crescere.

## 4. Refactor completo (per chiudere davvero)

### Passo 1 — Definire il gateway

Nuovo file `DataServer/internal/store/asset_reconcile_store.go`:

```go
type AssetReconcileStore struct{ db *sql.DB }

func (s *AssetReconcileStore) ListReadyLocalPage(ctx context.Context, after string, limit int) ([]ReconcileRow, error)
func (s *AssetReconcileStore) ListReadyLocalAscending(ctx context.Context, ...) ([]ReconcileRow, error)
func (s *AssetReconcileStore) CorrectLocalPath(ctx context.Context, id, oldPath, newPath, when string) (int64, error)
func (s *AssetReconcileStore) AppendAudit(ctx context.Context, finding Finding, actor, when string) error
func (s *AssetReconcileStore) ProbeStatus(ctx context.Context, assetID string) (ProbeRow, error)
```

Regole:

- il gateway è l'unico che importa `database/sql` e contiene DML;
- `assetreconcile` riceve l'interfaccia, non `*sql.DB`;
- le query diventano costanti nel gateway;
- la transazione di correzione resta una sola (`CorrectLocalPath` fa
  `BeginTx`/commit/rollback internamente).

### Passo 2 — Adattare il Reconciler

```go
func New(store AssetReconcileStore, assetsDir string, c clock.Clock) (*Reconciler, error)
```

Nessun `db.Query*` nel package. I test possono usare un fake store.

### Passo 3 — Rimuovere il baseline

```bash
bash scripts/ci/ratchet-sql.sh   # deve dire OK senza le due righe
```

Poi cancellare le righe `assetreconcile` da `scripts/ci/sql-baseline.txt`.

### Passo 4 — Test

```bash
go test ./DataServer/internal/assetreconcile/... ./DataServer/internal/store/... -count=1
bash scripts/ci/ratchet-sql.sh
```

## 5. Criteri di accettazione

- [x] La CI è verde oggi (baseline esplicito).
- [ ] `assetreconcile` non importa `database/sql`.
- [ ] Le due righe sono rimosse dal baseline.
- [ ] I test del reconciler passano con un fake store.
- [ ] La prova è incollata qui.

## 6. Rischi

Spostare le query senza cambiare la semantica transazionale può introdurre
corse. Mantenere il lock delle righe e la ri-verifica del piano dentro la stessa
transazione; non dividere la correzione in più commit DB.
