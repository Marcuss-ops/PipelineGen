# ARCH-10 · SSOT violation: `channels.Channel` duplica `asset.CategoryChannel` e `CommitIndexRequestTx` esiste due volte

**Stato:** PARZIALE (indexevent.Commit SSOT + parity guard channels)
**Priorità:** P1
**Area:** Single Source of Truth, contratti di dominio, doppio path postgres/sqlite
**Impatto stimato:** elimina due punti di semantic drift: tassonomia canali e commit di indicizzazione

## Evidenza misurata

### A. Due definizioni dello stesso fatto di dominio (channels)

`internal/capabilities/channels/contract.go:64` definisce:

```go
type Channel struct {
    ID                  string `json:"ID"`
    Category            string `json:"Category"`
    // ... 28 campi identici per nome e tipo ...
    Enabled             int    `json:"Enabled,omitempty"`
    ...
}
```

`internal/kernel/asset/category_channel.go:5` definisce:

```go
type CategoryChannel struct {
    ID                  string `json:"id"`
    Category            string `json:"category"`
    // ... stessi 28 campi ...
    Enabled             int    `json:"enabled,omitempty"`
}
```

Stessi campi, stessi tipi, **tag JSON diversi** (PascalCase vs snake_case). Il
clone detector conferma: 14 blocchi di 8 righe duplicati fra i due file.
Conseguenza: esiste una terza copia implicita (la tabella `category_channels`),
e ogni nuovo campo va aggiunto in due struct + mapping + migration.

### B. Due implementazioni dello stesso commit (postgres/sqlite)

```
internal/platform/sqlite/assets/imagesregistry/index_request_committer.go:129  func CommitIndexRequestTx(...)
internal/platform/postgres/media/registry.go:253                               func CommitIndexRequestTx(...)
```

25 blocchi di 8 righe duplicati fra `platform/postgres/media/registry.go` e
`platform/sqlite/assets/imagesregistry/index_request_committer.go`. Entrambi
sono documentati come "sole production emitter for the canonical index request".
Il path sqlite è ancora chiamato da `internal/platform/sqlite/outbox/dispatcher_index.go:251`.

> Nota: `ARCHITECTURE.md` dichiara PostgreSQL come SSOT media e SQLite
> migration-only. La coesistenza dei due emitter è un residuo della migrazione
> non chiusa: è qui che nasce il drift.

## Causa radice

- Il layer capability `channels` ha creato un proprio struct invece di esporre
  il tipo kernel (era un DTO HTTP, ma ha preso il nome del dominio).
- La migrazione sqlite→postgres ha copiato l'emitter invece di far delegare il
  vecchio path al nuovo o di ritirarlo.

## Soluzione file-per-file

### A. Unificare il tipo `Channel`

**1. Scegliere il tipo canonico**: `internal/kernel/asset.CategoryChannel`.

**2. Adottare i tag JSON attuali nel DTO HTTP**: il wire format (PascalCase) è
un contratto con i client HTTP; non va rotto. Quindi il tipo kernel **non**
deve cambiare tag. Si introduce un DTO esplicito di trasporto nella capability:

```go
// internal/capabilities/channels/contract.go
package channels

import "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

// ChannelRequest/ChannelResponse vivono solo al confine HTTP.
type ChannelResponse struct {
    ID                  string `json:"ID"`
    Category            string `json:"Category"`
    // ... solo i campi esposti via HTTP, tag legacy ...
    Enabled             int    `json:"Enabled,omitempty"`
}

func ToResponse(c asset.CategoryChannel) ChannelResponse { /* mapping esplicito */ }
func FromRequest(r ChannelResponse) asset.CategoryChannel { /* mapping esplicito */ }
```

**3. Sostituire ovunque il tipo duplicato**: in
`internal/capabilities/channels/contract.go`:
- `type Channel struct` → rimuovere; tutti i metodi/command che lo usano
  passano a `asset.CategoryChannel` (campo `Channel asset.CategoryChannel`).
- I filtri/list (`ListAllResult`, `ListEnabledResult`) usano
  `[]asset.CategoryChannel`.
- L'adapter sqlite (`internal/capabilities/channels/adapters.go`) già usa
  `*asset.CategoryChannel` (vedi `Repository` interface a riga 36): non cambia.

**4. Test**: aggiungere un test di parità wire:

```go
func TestChannelResponseWireShapeUnchanged(t *testing.T) {
    b, err := json.Marshal(ToResponse(asset.CategoryChannel{ID: "x", Enabled: 1}))
    if err != nil { t.Fatal(err) }
    if !strings.Contains(string(b), `"ID":"x"`) || !strings.Contains(string(b), `"Enabled":1`) {
        t.Fatalf("wire format changed: %s", b)
    }
}
```

### B. Chiudere la doppia `CommitIndexRequestTx`

**Passo 1 — verificare se il path sqlite è ancora raggiungibile in runtime.**

```bash
grep -rn 'CommitIndexRequestTx' internal cmd --include='*.go' | grep -v _test.go
# sqlite/outbox/dispatcher_index.go:251 è l'unico chiamante sqlite
grep -rn 'dispatchIndex\|DispatcherIndex' internal/app --include='*.go' | grep -v _test.go
```

Se `dispatcher_index.go` è raggiunto da wiring solo quando è configurato lo
store sqlite legacy, la strategia è:

**Passo 2 — estrarre la logica pura comune in kernel** (senza DB):

```go
// internal/kernel/media/indexrequest/commit.go
package indexrequest

type Request struct { /* campi del payload di indicizzazione */ }
type OutboxEvent struct {
    EventKey string
    Payload  []byte
}

// BuildOutboxEvent è l'unica determinazione dell'event key deterministico.
func BuildOutboxEvent(req Request) (OutboxEvent, error) {
    // logica comune oggi duplicata nelle due implementazioni:
    // validazione, normalizzazione, calcolo event key
}
```

**Passo 3 — i due emitter diventano thin adapter.**

```go
// internal/platform/postgres/media/registry.go:231
func CommitIndexRequestTx(ctx context.Context, tx *sql.Tx, box outboxRepository, req IndexRequest) (commit.IndexResult, error) {
    ev, err := indexrequest.BuildOutboxEvent(toKernel(req))
    if err != nil { return commit.IndexResult{}, err }
    // solo SQL/inserimento outbox qui (unico path permesso in Postgres)
    ...
}
```

```go
// internal/platform/sqlite/assets/imagesregistry/index_request_committer.go:94
func CommitIndexRequestTx(ctx context.Context, tx *sql.Tx, box outboxRepository, req IndexRequest) (IndexResult, error) {
    ev, err := indexrequest.BuildOutboxEvent(toKernel(req))
    if err != nil { return IndexResult{}, err }
    // solo SQL/inserimento outbox qui (path legacy)
    ...
}
```

Risultato: 25 blocchi duplicati → 1 sola funzione di dominio + 2 wrapper SQL.

**Passo 4 — chiudere il debito**: aggiungere una data di ritiro per il path
sqlite (vedi `architecture/policy.yaml` deprecations) e un test che, quando la
config impone Postgres, il dispatcher sqlite non parta.

### C. Facade di alias (duplicazione intenzionale da limitare)

`internal/capabilities/scripts/adapters/contract_aliases.go` e
`internal/capabilities/scripts/vidrush/contract_aliases.go` ripetono 26 blocchi
di `type X = contract.X`. Sono duplicazione voluta di compatibilità.
Intervento: non riscriverli, ma rendere obbligatorio che **ogni** alias abbia un
owner e una data di rimozione (commento `// alias: compat fino a <data>`), e
verificare con un test che l'elenco alias dei due file resti identico
(guardia contro semantic drift fra le due facade).

## Test di regressione

```go
// channels
func TestChannelContractMatchesKernelModel(t *testing.T) {
    // reflect.DeepEqual fra i campi di ChannelResponse e il mapping atteso
}

// index request
func TestIndexEventKeyStable(t *testing.T) {
    a, _ := indexrequest.BuildOutboxEvent(indexrequest.Request{RunID: "r1", AssetID: "a1"})
    b, _ := indexrequest.BuildOutboxEvent(indexrequest.Request{RunID: "r1", AssetID: "a1"})
    if a.EventKey != b.EventKey { t.Fatal("event key not deterministic") }
}
```

Test di parità fra i due adapter (stesso input → stesso `EventKey`,
`Payload`):

```go
func TestCommitIndexRequestParityPostgresSqlite(t *testing.T) { /* table-driven sui payload di test */ }
```

## Criterio di chiusura

```bash
# A: nessun duplicato del modello nel capability channels
grep -rn 'type Channel struct' internal --include='*.go' | grep -v _test.go   # solo kernel/asset
# B: un solo costruttore di event key
grep -rn 'EventKey' internal/platform/postgres/media internal/platform/sqlite/assets/imagesregistry --include='*.go' | grep -v _test.go
go build ./... && go test ./internal/capabilities/channels/... ./internal/platform/postgres/media/... ./internal/platform/sqlite/assets/imagesregistry/... -count=1
```
