# AC-04 · Doppio envelope `asset.index.requested` (postgres vs sqlite): SSOT unica

**Stato:** APERTO
**Priorità:** P1
**Area:** `internal/platform/postgres/media/registry.go`, `internal/platform/sqlite/assets/imagesregistry/index_request_committer.go`, nuovo `internal/kernel/indexevent/`
**Evidenza:** 36 blocchi duplicati ≥ 8 righe tra i due file. Il drift è **già avvenuto**:

| Campo payload | Postgres (`registry.go:230`) | SQLite (`index_request_committer.go:96`) |
|---|---|---|
| `embedding_model` | `coreembedding.ModelIDMultilingualE5` | `embedding.ModelIDMultilingualE5` |
| `embedding_version` | `coreembedding.ModelRevisionMultilingualE5` | **`embedding.ModelIDMultilingualE5`** (modello, non revisione) |
| `target_index_version` | `collectionVersion = "v3"` (`registry.go:185`) | **`"pgvector-media-v1"`** (unico uso in tutto il repo) |
| schema | `pgmedia.ReindexEnvelopeV1Schema` | `outboxevents.ReindexEnvelopeV1Schema` |

Entrambi gli emettitori scrivono lo stesso evento `asset.index.requested` consumato dallo stesso
worker: due produttori con payload diversi per lo stesso contratto sono una violazione SSOT con
effetti reali sul consumatore (`embedding_version` non canonico ⇒ il worker può rifiutare o
ri-accodare).

[Indice della wave](00-INDEX.md)

## Problema

Il payload dell'evento di indicizzazione esiste in **due copie** identiche nella forma e divergenti
nel contenuto. La duplicazione era già stata riconosciuta per il nome evento (`kernel/event`), ma non
per l'**envelope** (i campi del payload) e per la logica di `EventKeySuffix`.

Il test di parità (`internal/platform/postgres/media/parity_test.go`) non copre questi campi: ecco
perché il drift non è stato visto.

## Dove intervenire

- nuovo package [`internal/kernel/indexevent/`](../../../internal/kernel/indexevent/) — owner unico
- [`internal/platform/postgres/media/registry.go`](../../../internal/platform/postgres/media/registry.go) — usa il builder condiviso
- [`internal/platform/sqlite/assets/imagesregistry/index_request_committer.go`](../../../internal/platform/sqlite/assets/imagesregistry/index_request_committer.go) — usa il builder condiviso
- [`internal/platform/postgres/media/parity_test.go`](../../../internal/platform/postgres/media/parity_test.go) — test di parità payload

## Soluzione passo per passo (codice)

### 1. Nuovo package kernel (stdlib + kernel only)

`internal/kernel/indexevent/request.go`:

```go
// Package indexevent owns the canonical envelope for asset.index.requested.
// One fact, one owner: both storage engines call Build() and neither keeps a
// second copy of the payload map.
package indexevent

import (
    "encoding/json"
    "fmt"
    "time"

    "github.com/google/uuid"

    "github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
    "github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
    "github.com/Marcuss-ops/PipelineGen/internal/kernel/idempotency"
)

// CollectionVersion is the canonical index-schema version stamped in the
// reindex envelope. It mirrors clipindexer.collectionVersion ("v3").
const CollectionVersion = "v3"

type Request struct {
    AssetID        string
    Source         string
    MediaType      string
    SourceVersion  string
    RequestedAt    time.Time
    EventKeySuffix string
    Priority       int
}

type Result struct {
    EventID string
    EventKey string
    Payload []byte
}

// Build derives the canonical event identity, idempotency key and payload.
// This is the ONLY implementation: the two CommitIndexRequestTx wrappers
// call it and then enqueue into their own store.
func Build(req Request) (Result, error) {
    if req.AssetID == "" { return Result{}, fmt.Errorf("indexevent: asset_id is required") }
    if req.SourceVersion == "" { return Result{}, fmt.Errorf("indexevent: source_version is required") }
    if req.RequestedAt.IsZero() { req.RequestedAt = time.Now() }

    eventID := uuid.NewString()
    key, err := idempotency.OutboxKey(event.AssetIndexRequested, req.Source, req.AssetID, req.SourceVersion)
    if err != nil { return Result{}, fmt.Errorf("indexevent: build event_key: %w", err) }

    if s := req.EventKeySuffix; s != "" {
        key += s
    }
    payloadMap := map[string]any{
        "schema_version":       event.AssetIndexRequestedV1Schema,
        "event_id":             eventID,
        "asset_id":             req.AssetID,
        "operation":            "upsert",
        "source_version":       req.SourceVersion,
        "index_revision":       req.SourceVersion,
        "target_index_version": CollectionVersion,
        "requested_vectors":    event.AssetIndexRequestedVectorChannels(),
        "requested_at":         req.RequestedAt.UTC().Format(time.RFC3339Nano),
        "idempotency_key":      key,
        "source":               req.Source,
        "media_type":           req.MediaType,
        "embedding_model":      embedding.ModelIDMultilingualE5,
        "embedding_version":    embedding.ModelRevisionMultilingualE5,
    }
    payload, err := json.Marshal(payloadMap)
    if err != nil { return Result{}, fmt.Errorf("indexevent: build payload: %w", err) }
    return Result{EventID: eventID, EventKey: key, Payload: payload}, nil
}
```

Nota: l'`EventKeySuffix` viene applicato **prima** del marshal nel payload (l'implementazione
postgres oggi ri-marshalla dopo aver decodificato: stessa semantica, senza la doppia decodifica).

### 2. Postgres usa il kernel

`registry.go`:

```go
type IndexRequest = indexevent.Request                 // alias: nessun call-site cambia
type IndexRequestCommitResult = ...                    // resta locale

func CommitIndexRequestTx(ctx context.Context, tx sqlport.WriteTx, box outboxRepository, req IndexRequest) (IndexRequestCommitResult, error) {
    if tx == nil { return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request tx is required") }
    if box == nil { return IndexRequestCommitResult{}, fmt.Errorf("asset committer: index request outbox is required") }

    built, err := indexevent.Build(req)
    if err != nil { return IndexRequestCommitResult{}, err }

    enqueue := func() (*EnqueueResult, error) {
        return box.Enqueue(ctx, tx, EventAssetIndexRequested, req.AssetID, "media_asset", string(built.Payload), built.EventKey)
    }
    if req.Priority > 0 {
        enqueue = func() (*EnqueueResult, error) {
            return box.EnqueueWithPriority(ctx, tx, EventAssetIndexRequested, req.AssetID, "media_asset", string(built.Payload), built.EventKey, req.Priority)
        }
    }
    return commitResult(built, enqueue())
}
```

Rimuovere `assetIndexRequestedPayload`, `collectionVersion` locale e la decodifica per suffix.
Se altri file del package usano `assetIndexRequestedPayload`, sostituirli con `indexevent.Build`.

### 3. SQLite usa il kernel

`index_request_committer.go`:

```go
func BuildIndexRequestEvent(req IndexRequest) (eventID, eventKey string, payload []byte, err error) {
    built, err := indexevent.Build(indexevent.Request{
        AssetID: req.AssetID, Source: req.Source, MediaType: req.MediaType,
        SourceVersion: req.SourceVersion, RequestedAt: req.RequestedAt,
        EventKeySuffix: req.EventKeySuffix, Priority: req.Priority,
    })
    return built.EventID, built.EventKey, built.Payload, err
}
```

`CommitIndexRequestTx` resta come wrapper store-specific (usa il proprio `outboxevents.EnqueueResult`).
Rimuovere le costanti `pgmediaTargetIndexVersion`, `pgmediaEmbeddingModel`, `pgmediaEmbeddingModelVersion`
(righe 224-226) e il blocco payload locale.

### 4. Test di parità (il test che oggi manca)

`internal/kernel/indexevent/request_test.go`:

```go
func TestBuildIsStable(t *testing.T) {
    fixed := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
    out, err := Build(Request{AssetID: "a1", Source: "youtube", MediaType: "video",
        SourceVersion: "v7", RequestedAt: fixed})
    if err != nil { t.Fatal(err) }
    var m map[string]any
    json.Unmarshal(out.Payload, &m)
    for _, k := range []string{"schema_version","event_id","asset_id","operation",
        "source_version","index_revision","target_index_version","requested_vectors",
        "requested_at","idempotency_key","source","media_type",
        "embedding_model","embedding_version"} {
        if _, ok := m[k]; !ok { t.Fatalf("missing field %s", k) }
    }
    if m["embedding_version"] == m["embedding_model"] {
        t.Fatalf("embedding_version must be the revision, got model id: %v", m["embedding_version"])
    }
    if m["target_index_version"] != CollectionVersion {
        t.Fatalf("target_index_version = %v", m["target_index_version"])
    }
}
```

E in `parity_test.go`: due righe su DB reale che chiamano i due `CommitIndexRequestTx` con lo stesso
`Request` e asseriscono `Payload` uguali (una volta fissato `RequestedAt`).

```bash
cd refactored
go test ./internal/kernel/indexevent ./internal/platform/postgres/media ./internal/platform/sqlite/assets/imagesregistry -count=1
```

## Criteri di chiusura

- [ ] `assetIndexRequestedPayload` e il payload locale sqlite non esistono più.
- [ ] Un solo builder (`indexevent.Build`) produce l'envelope.
- [ ] `embedding_version` = revisione canonica su entrambi i piani.
- [ ] `target_index_version` unico (`v3`).
- [ ] Test di parità payload verde su DB reale.

## Non fare

- Non unificare i `CommitIndexRequestTx` (le transazioni sono diverse per store): unificare solo
  l'**envelope**.
- Non cambiare i nomi esportati `IndexRequest` / `IndexRequestCommitResult` senza alias.
- Non introdurre un campo nuovo nel payload per differenziare i piani: il consumatore è uno solo.
