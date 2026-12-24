# ARCH-02 · 157 import diretti `capabilities → platform` su 26 target concreti

**Stato:** APERTO
**Priorità:** P0
**Area:** confini architetturali, port/adapter, dependency inversion
**Impatto stimato:** rimuove 157 dipendenze dal business verso adapter concreti; rende ogni capability testabile con fake locali

## Evidenza misurata

`go list` sul codice di produzione: `internal/capabilities/**` importa
`internal/platform/**` con **157 edge distinti su 26 target**. I target più
usati:

| Target platform | Import (prod) | Esempio file:riga |
|---|---:|---|
| `platform/delivery` | 40 | `internal/capabilities/admin/handler_drive_canary.go`, `admin/module.go` |
| `platform/observability` | 28 | `internal/capabilities/assets/finalizer/artifact_preparation.go` |
| `platform/httpserver` | 27 | `internal/capabilities/admin/module.go`, `adminconsole/module.go` |
| `platform/config` | 22 | `internal/capabilities/assets/ingest/service.go` |
| `platform/sqlite/assets/channels` | 11 | `internal/capabilities/assets/assettree/service.go`, `assets/deletion/deletion.go` |
| `platform/filesystem` | 11 | `internal/capabilities/assets/foldermemory/service.go` |
| `platform/media/assemblyready` | 8 | `stockpipeline/core/clip_certifier.go` |
| `platform/httpserver/transport` | 6 | `assets/clips/bulk_upload_transport.go` |
| `platform/drive` | 6 | `cliprender/adapters/cliprender_adapters.go`, `clips/download.go` |
| `platform/checksum` | 5 | `assets/ingest/image.go`, `assets/ingest/service.go` |
| `platform/duckduckgo` | 4 | `capabilities/images/search/provider_duckduckgo.go` |
| `platform/instaeditcalendar` | 4 | `capabilities/jobs/runner.go`, `jobs/worker.go` |

Anche l'import `internal/capabilities → internal/kernel` è sano (445 edge); il
problema è che **26 adapter concreti** sono usati direttamente dentro il
business layer invece che dietro un'interfaccia.

## Causa radice

Tre pattern ricorrenti, tutti meccanici:

1. **HTTP handler scritti dentro la capability usando i tipi di `platform/httpserver`.**
   La capability chiama `httpserver.JSON(c, ...)`, `*gin.Context`-like wrapper o
   `transport.WriteError`. Il layer web è cablato nel business.
2. **Config struct letto direttamente.** La capability fa
   `cfg := config.SomeSection{}` e ne dipende il layout.
3. **Client concreti (delivery, drive, downloads, fs)** istanziati o tipizzati
   dentro la capability (`*drive.Client`, `*filesystem.Store`).

## Soluzione file-per-file

### Regola generale (vale per tutti i 26 target)

Per ogni capability `C` che importa `platform/P`:

1. Definisci in `C` (package `ports`, file `ports_<dominio>.go`) **solo**
   l'interfaccia e i DTO che `C` consuma.
2. L'adapter `platform/P` implementa quell'interfaccia (senza importare `C`: si
   veda ARCH-01).
3. `internal/app/wiring` costruisce l'adapter e lo inietta nella capability.

### A. `platform/httpserver` (27 import)

Esempio reale: `internal/capabilities/admin/module.go`.

```go
// PRIMA — il business conosce il server concreto
import "github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver"

func (m *Module) Register(rg *httpserver.RouterGroup) {
    rg.POST("/drive/canary", m.handleDriveCanary)
}
```

```go
// DOPO — porta minima consumer-owned
// internal/capabilities/admin/ports_http.go
package admin

import "context"

type Route interface {
    Method() string
    Path() string
    Handle(ctx context.Context, req Request) Response
}

type Request struct { Body []byte; Params map[string]string }
type Response struct { Status int; Body []byte }

// internal/capabilities/admin/register.go
func (m *Module) Routes() []Route { return []Route{ /* ... */ } }
```

L'adapter HTTP resta in `internal/platform/httpserver/transport/adapter_admin.go`:

```go
// internal/platform/httpserver/transport/adapter_admin.go
package transport

import (
    "net/http"
    adm "github.com/Marcuss-ops/PipelineGen/internal/capabilities/admin" // ammesso: solo se la porta vive in kernel, vedi nota
)
```

> Nota: perché ARCH-01 non torni, i DTO `Route`/`Request`/`Response` vanno in
> `internal/kernel/httpapi`. `transport` importa `kernel/httpapi`; `admin`
> importa `kernel/httpapi`. Nessuno dei due importa l'altro.

Applicare lo stesso schema a `adminconsole`, `jobs/m2m_module.go`,
`assets/operator/m2m_module.go`, `assets/clips/bulk_upload_transport.go`
(`httpserver/transport` → `kernel/httpapi`).

### B. `platform/config` (22 import)

Esempio: `internal/capabilities/assets/ingest/service.go`.

```go
// PRIMA
import "github.com/Marcuss-ops/PipelineGen/internal/platform/config"

type Service struct { cfg *config.Config }

// DOPO
// internal/capabilities/assets/ingest/config.go
package ingest

type Config struct {
    Concurrency int
    MaxBytes    int64
    TempDir     string
}
```

`internal/app/wiring` mappa `platform/config` → `ingest.Config`:

```go
// internal/app/wiring/wire_assets.go
svc := ingest.New(ingest.Config{
    Concurrency: cfg.Assets.Ingest.Concurrency,
    MaxBytes:    cfg.Assets.Ingest.MaxBytes,
    TempDir:     cfg.Paths.Temp,
}, deps...)
```

Il file `internal/capabilities/assets/ingest/service.go` smette di importare
`platform/config` completamente. Lo stesso vale per `assets/maintenance/service.go`
e per i 20 file restanti (cercarli con `grep -rl 'internal/platform/config'
internal/capabilities --include='*.go'`).

### C. `platform/observability` (28 import) → `kernel/observability`

Il package `internal/kernel/observability` **esiste già** ed è la sede corretta.
Passaggio meccanico:

```bash
# sostituzione di import, nessun cambio di firma
grep -rl 'internal/platform/observability' internal/capabilities --include='*.go' \
  | xargs sed -i 's#internal/platform/observability#internal/kernel/observability#g'
```

Poi in `internal/platform/observability` restano solo gli adapter concreti
(exporter, sink) che implementano i tipi del kernel. Verificare con
`go build ./...` che nessun simbolo fosse solo nel platform.

### D. `platform/filesystem` e `platform/checksum` (16 import)

Sono utility pure: spostare le funzioni in `internal/kernel/fs` e
`internal/kernel/checksum` (o `pkg/` se non hanno dominio) e lasciare
`platform` come wrapper. Le capability importano il kernel.
Esempio: `internal/capabilities/assets/ingest/image.go` usa
`checksum.SHA256` → diventa `kernel/checksum.SHA256`.

### E. Client concreti: `delivery` (40), `drive` (6), `duckduckgo` (4),
`instaeditcalendar` (4)

Per ciascuno definire una porta nella capability (o in `kernel`):

```go
// internal/capabilities/delivery/ports_publisher.go
package delivery

type Publisher interface {
    Publish(ctx context.Context, ref ArtifactRef) (PublishedRef, error)
}
```

e in `internal/app/wiring`:

```go
func wireDelivery(reg *Registry, pub *platformdrive.Publisher) {
    reg.Delivery = delivery.New(pub) // *platformdrive.Publisher implementa delivery.Publisher
}
```

Le 40 chiamate a `platform/delivery` nelle capability vanno reindirizzate
all'interfaccia `delivery.Publisher`; le struct concrete spariscono dai campi
delle capability (`*delivery.Client` → `delivery.Publisher`).

### F. Gate di guardia (dopo il raggiungimento di 0)

```go
// cmd/archcheck/scan/boundaries/percheck_capabilities_no_platform.go
// regola: capabilities può importare solo platform/* dichiarati in
// architecture/policy.yaml `allowed_platform_deps` (inizialmente vuoto).
```

## Ordine operativo (per non aprire troppe fronti)

1. `observability` e `checksum/filesystem` (meccanici, 44 edge).
2. `config` (22): solo mapping in wiring.
3. `delivery`/`drive`/`duckduckgo`/`instaeditcalendar` (54): porte + iniezione.
4. `httpserver` (33): il più invasivo, `kernel/httpapi` condiviso.

## Test di regressione

```go
// cmd/archcheck/scan/boundaries/percheck_capabilities_no_platform_test.go
func TestCapabilitiesImportNoPlatform(t *testing.T) {
    if v := checkCapabilitiesNoPlatform("../../../.."); len(v) != 0 {
        t.Fatalf("capabilities -> platform edges must be 0, got %d", len(v))
    }
}
```

Test unitario per porta (esempio delivery):

```go
type fakePublisher struct{ calls int }
func (f *fakePublisher) Publish(context.Context, ArtifactRef) (PublishedRef, error) {
    f.calls++; return PublishedRef{ID: "x"}, nil
}

func TestDeliveryUsesPortNotConcreteClient(t *testing.T) {
    fp := &fakePublisher{}
    svc := delivery.New(fp)
    if _, err := svc.PublishClip(t.Context(), ArtifactRef{}); err != nil { t.Fatal(err) }
    if fp.calls != 1 { t.Fatalf("calls=%d", fp.calls) }
}
```

## Criterio di chiusura

```bash
go list -f '{{.ImportPath}} {{join .Imports " "}}' ./internal/capabilities/... \
  | grep -c '/internal/platform/'   # 0
go build ./...
go run ./cmd/archcheck
```
