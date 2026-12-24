# ARCH-01 · 115 edge `platform → capabilities`: l'adapter importa il business concreto

**Stato:** APERTO
**Priorità:** P0
**Area:** confini architetturali, hexagonal boundary, `internal/platform`
**Impatto stimato:** elimina 115 dipendenze inverse; rende `platform` sostituibile e testabile senza il business layer

## Evidenza misurata

Import graph reale (`go list -f '{{.ImportPath}} {{join .Imports " "}}' ./...`,
solo import di produzione):

```
platform -> capabilities : 115 edge
kernel   -> capabilities/platform : 0 edge   (kernel pulito)
```

Top offender, con file:riga (verificati):

| Package platform | Edge | Esempio |
|---|---:|---|
| `internal/platform/postgres/media` | 12 | `committer.go:35` → `assets/persistence`, `committer.go:36` → `mediaregistry` |
| `internal/platform/media/rustexec` | 10 | `video_processor.go:14` → `capabilities/audio`, `:15` → `mediaexec` |
| `internal/platform/sqlite/assets/imagesregistry` | 6 | `clips_crud.go:10` → `assets/mutations`, `maintenance_repository.go:12` → `assets/ports` |
| `internal/platform/youtube` | 6 | `hash_adapter.go:15` → `youtube/ports`, `ffprobe_adapter.go:20` → `mediaexec` |
| `internal/platform/jobs/local` | 4 | `broker.go:8` → `capabilities/finalization`, `broker_finalize.go:12,14` |
| `internal/platform/media/processor` | 4 | `processor.go:14-16` → `assets/artifacts`, `delivery`, `mediaexec` |
| `internal/platform/drive` | 3 | `publisher_types.go:13` → `capabilities/delivery`, `artifact_publisher_adapter.go:51` |
| `internal/platform/sqlite/outbox` | 3 | `dispatcher.go:26` → `assets/persistence`, `errors.go:6` → `assets/mutations` |
| `internal/platform/audio` | 2 | `processor.go:20` → `mediaexec` |
| `internal/platform/downloader` | 2 | `media_downloader.go:10` → `capabilities/assets` |
| `internal/platform/httpserver` | 2 | `middleware/middleware_middleware.go:11` → `capabilities/middleware` |

L'architettura dichiarata in `ARCHITECTURE.md` §"Dependency zones" dice:

> `platform` supplies concrete adapters and transport mechanics.
> `capabilities` depend on kernel contracts and typed ports.

Un adapter che importa il package di business **inverte** la freccia: il
"port" è di fatto il package concreto, e sostituire il business obbliga a
ricompilare l'infrastruttura.

Nota importante: **non** esistono cicli di package (Go li vieta). Il problema è
la direzione del confine, non un ciclo del compilatore.

## Causa radice

Le interfacce-porta sono ancora definite **dentro** `internal/capabilities/...`
invece che in `internal/kernel` (condiviso) o in un package `ports` sorella.
Tipico caso `assets/persistence`:

```go
// internal/platform/postgres/media/committer.go:35
"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
```

`PostgresAssetCommitter` implementa `persistence.AssetCommitter` e ne usa i DTO
(`persistence.CommitRequest`, `persistence.CommitResult`,
`persistence.ErrAssetCommitOutboxTerminal`) — quindi l'adapter conosce sia
l'interfaccia sia le struct di trasporto del business.

## Soluzione file-per-file

### Regola generale

Per ogni edge `platform/X → capabilities/Y`:

1. Se il tipo usato è un **contratto/port/DTO** → spostalo in
   `internal/kernel/<dominio>` (se condiviso da 2+ capability) oppure in
   `internal/capabilities/Y/ports` (se consumer-owned da una sola capability) e
   lascia in `platform/X` **solo** l'import del `kernel`.
2. Se il tipo usato è **logica di business** → il codice chiamato dall'adapter va
   spostato o invertito: l'adapter riceve una porta, non la implementa a partire
   dal dominio.

### 1. `internal/platform/postgres/media/` (12 edge, il più grande)

**File coinvolti:** `committer.go:35-36`, `mutations.go:28-30`,
`aux_ports.go:34`, `media_repository.go:13`, `writer.go:19`, `outbox.go:39`,
`clip_delivery_recommit.go:13`, `clip_writer.go:24`, `search/audit_readers.go:23`,
`search/operator_inventory_queries.go:27`, `sound_effect_catalog.go:10`.

**Passo 1 — spostare i tipi condivisi in `internal/kernel`.**

`persistence.AssetCommitRequest`, `persistence.CommitRequest`,
`persistence.CommitResult`, `persistence.Transaction`, `persistence.ErrAssetCommitOutboxTerminal`
sono tipi di contratto fra persistence e business: vivono in `kernel`, non in
capabilities. Creare:

```
internal/kernel/media/commit/
    request.go      // CommitRequest, AssetCommitRequest
    result.go       // CommitResult, CommittedAsset
    errors.go       // ErrAssetCommitOutboxTerminal
    transaction.go  // type Transaction interface{}
    port.go         // type AssetCommitter interface
```

Estratto del contenuto (esempio verificato su `assets/persistence/committer.go`):

```go
// internal/kernel/media/commit/port.go
package commit

import "context"

// Transaction è il minimo denominatore di una transazione: *sql.Tx
// implementa già questa interfaccia in postgres/media.
type Transaction interface{}

type AssetCommitter interface {
    CommitAsset(ctx context.Context, req AssetCommitRequest) (CommittedAsset, error)
    CommitAndIndex(ctx context.Context, req CommitRequest) (CommitResult, error)
    CommitTx(ctx context.Context, tx Transaction, req CommitRequest) (CommitResult, error)
    CommitTxRaw(ctx context.Context, tx Transaction, req CommitRequest) (CommitResult, error)
}

type CommitRequest struct { /* campi esistenti, identici */ }
type CommitResult struct { /* campi esistenti, identici */ }
```

Poi in `internal/capabilities/assets/persistence` si lascia **solo un alias di
compatibilità** (nessun tipo definito lì):

```go
// internal/capabilities/assets/persistence/ocompat.go
package persistence

import "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/commit"

type (
    AssetCommitter          = commit.AssetCommitter
    AssetCommitRequest      = commit.AssetCommitRequest
    CommitRequest           = commit.CommitRequest
    CommitResult            = commit.CommitResult
    CommittedAsset          = commit.CommittedAsset
    Transaction             = commit.Transaction
)

var ErrAssetCommitOutboxTerminal = commit.ErrAssetCommitOutboxTerminal
```

**Passo 2 — cambiare l'import nell'adapter.**

```go
// internal/platform/postgres/media/committer.go
// PRIMA
"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"

// DOPO
"github.com/Marcuss-ops/PipelineGen/internal/kernel/media/commit"
```

e sostituire i qualificatori `persistence.` con `commit.` nel file
(`committer.go:67,72,78,81,92,96,107,112,121,128,130,133,141,175,218,323`).
Lo stesso per `mutations.go`, `writer.go`, `outbox.go`,
`clip_delivery_recommit.go`, `media_repository.go`, `aux_ports.go`.

**Passo 3 — `mediaregistry.IndexRevisionField`** (`committer.go:36`, usato a
`:196`): è una costante di dominio. Spostarla in
`internal/kernel/media/registry/revision.go` e lasciare l'alias in
`capabilities/mediaregistry`.

**Passo 4 — `assets/operator`** (`search/audit_readers.go:23`,
`search/operator_inventory_queries.go:27`): sono query di inventario. Le
funzioni che usano `operator.*` vanno invertite: l'adapter espone una porta
`InventoryQueryPort` definita in `internal/kernel/media/operator`, il business
la consuma. In pratica si spostano i DTO di query in kernel e le query SQL
restano in `platform`.

### 2. `internal/platform/media/rustexec/` (10 edge)

**File:** `video_processor.go:14-15`, `video_processor_cut.go:13`,
`admin_media.go:9-10`, `semantic_engine_editorial.go:11`,
`semantic_engine_search_feedback.go:14`...

`mediaexec` e `audio` sono DTO di contratto verso il worker Rust
(`mediaexec.v2`). Devono vivere in `internal/kernel/media/exec` e
`internal/kernel/audio`. Esempio:

```go
// internal/kernel/media/exec/dto.go  (contenuto spostato da capabilities/mediaexec)
package exec

type RequestV2 struct { /* ... */ }
type ResultV2 struct { /* ... */ }
```

`internal/capabilities/mediaexec` diventa solo ri-esportazione
(`type RequestV2 = exec.RequestV2`), identica alla tecnica di
`contract_aliases.go` già in uso nel repo.

### 3. `internal/platform/sqlite/assets/imagesregistry/` (6 edge)

**File:** `clips_crud.go:10`, `maintenance_repository.go:12`,
`clips_repository.go:6`, `media_asset_mutations.go:10`.
Stesso schema: `assets/mutations`, `assets/ports`, `mediaregistry` →
`internal/kernel/asset/...`. Le interfacce repo (`assets/ports`) sono
consumer-owned dal business: spostarle in `internal/kernel/asset/ports`.

### 4. `internal/platform/youtube/` (6 edge)

**File:** `hash_adapter.go:15` (`youtube/ports`),
`ffprobe_adapter.go:20` (`mediaexec`),
`ollama_clip_metadata_builder.go:37` e `cached_ollama.go:12` (`youtube/metadata`),
`videopipeline_adapter.go:17` (`assets/videomuscles`).
`youtube/metadata` e `youtube/ports` → `internal/kernel/youtube/...`;
`mediaexec` → `kernel/media/exec`; `videomuscles` è business: la chiamata va
invertita, l'adapter dipende solo dalla porta `kernel/asset`.

### 5. Rimozione del gate di guardia

Aggiungere in `cmd/archcheck` una regola hard-fail (esiste già il framework
`percheck_*`): `platform_must_not_import_capabilities`. Esempio di check in
`cmd/archcheck/scan/boundaries/`:

```go
// percheck_platform_no_capabilities.go
// fallisce se un file in internal/platform importa
// github.com/.../internal/capabilities/...
func checkPlatformNoCapabilities(root string) []Violation {
    var out []Violation
    for _, f := range goFilesUnder(root, "internal/platform") {
        for _, imp := range importsOf(f) {
            if strings.Contains(imp, "/internal/capabilities/") {
                out = append(out, Violation{File: f, Rule: "platform_no_capabilities", Severity: "error"})
            }
        }
    }
    return out
}
```

La regola entra in `architecture/policy.yaml` come hard gate **solo dopo** che
gli edge sono a 0, per evitare di rompere il tree durante la migrazione:
prima in modalità report, poi promossa.

## Test di regressione

```go
// cmd/archcheck/scan/boundaries/percheck_platform_no_capabilities_test.go
func TestPlatformImportsNoCapabilities(t *testing.T) {
    v := checkPlatformNoCapabilities("../../../..")
    if len(v) != 0 {
        t.Fatalf("platform -> capabilities edges must be 0, got %d: %v", len(v), v)
    }
}
```

E un test di compilazione del contratto:

```go
// internal/platform/postgres/media/committer_contract_test.go
var _ commit.AssetCommitter = (*PostgresAssetCommitter)(nil)
```

## Criterio di chiusura

```bash
go list -f '{{.ImportPath}} {{join .Imports " "}}' ./internal/platform/... \
  | grep -c '/internal/capabilities/'   # deve stampare 0
go build ./...                            # verde
go run ./cmd/archcheck                    # 0 violazioni nuove
```

Rollback: gli alias di compatibilità mantengono il codice vecchio compilabile,
quindi ogni spostamento è un commit isolato e reversibile per singolo package.
