# AC-05 · 115 inversioni di layering `platform → capabilities`

**Stato:** CHIUSO (2026-12-24)
**Priorità:** P1
**Area:** `internal/platform/*` (drive, postgres/media, sqlite/*, rustexec, httpserver, audio, youtube, downloader, …)
**Evidenza:** 115 archi di import da `internal/platform/*` verso `internal/capabilities/*`
(`go list -f '{{.ImportPath}} {{join .Imports " "}}' ./internal/...`). Il flusso corretto è
`app → capabilities → kernel` e `platform` è adapter: oggi `platform` conosce il dominio.

[Indice della wave](00-INDEX.md)

## Problema

Il layer di infrastruttura (Drive, Postgres, SQLite, HTTP, media) importa direttamente i package di
business. Effetti misurati:

- **Testabilità**: un adapter di piattaforma non si testa senza costruire tipi di dominio.
- **Direzione delle dipendenze invertita**: cambiare un tipo di `capabilities/delivery` (es.
  `PublishRequest`) propaga cambi a 8 file di `platform/drive`.
- **Conflitto con i gate**: `archcheck` ha una policy per layer, ma la violazione `platform →
  capabilities` non è oggi tra le regole hard (ecco perché ne convivono 115).

Famiglie per volume:

| Sorgente | Target capabilities | # archi |
|---|---|---:|
| `platform/postgres/media` | 12 package (`assets/*`, `mediaregistry`, `youtube/*`, `checkpoint`, …) | 26 |
| `platform/sqlite/*` | 20+ package | ~55 |
| `platform/media/rustexec` | 11 package | 11 |
| `platform/drive` (+`resolver`) | delivery, adminmedia, finalization, assets/sourcing | 7 |
| `platform/youtube` | artifactcache, mediaexec, video muscles, dto/ports | 6 |
| `platform/httpserver*` | middleware, system/health | 6 |
| altri (`audio`, `overlays`, `downloader`, `jobs/local`, `renderinggen`, …) | vari | ~20 |

## Dove intervenire

Pilota scelto per primo (minimo impatto, massimo segnale): **`platform/drive → capabilities/delivery`**.
File:

- [`internal/platform/drive/publisher.go`](../../../internal/platform/drive/publisher.go)
- [`internal/platform/drive/publisher_types.go`](../../../internal/platform/drive/publisher_types.go)
- [`internal/platform/drive/publisher_resolve.go`](../../../internal/platform/drive/publisher_resolve.go)
- [`internal/platform/drive/uploader_put.go`](../../../internal/platform/drive/uploader_put.go)
- [`internal/capabilities/delivery/types.go`](../../../internal/capabilities/delivery/types.go)
- [`internal/kernel/delivery/`](../../../internal/kernel/delivery/) — nuovo owner dei tipi puri
- `internal/platform/drive/artifact_publisher_adapter.go` (contiene anche delivery + finalization)

## Soluzione passo per passo (codice)

### 1. Regola: il tipo puro vive nel kernel, l'alias resta nel capability

`internal/kernel/delivery/destination.go` (esiste già come leaf; aggiungere ciò che manca):

```go
// DestinationKey is the canonical delivery destination identity. It lives in
// the kernel because infra adapters (Drive) must import the vocabulary
// without importing the business capability.
type DestinationKey string

const (
    DestinationFailure       DestinationKey = "failure"
    DestinationRenderedClip  DestinationKey = "rendered_clip"
    // … i valori già presenti in capabilities/delivery/types.go:39 …
)

type ConflictPolicy int
const (
    ConflictFail ConflictPolicy = iota
    ConflictSkip
    ConflictReplace
)

type PublishRequest struct { /* campi già definiti in capabilities/delivery/types.go:140 */ }
type PublishResult struct { /* campi già definiti in capabilities/delivery/types.go:409 */ }
type UploadOutcome string
```

`internal/capabilities/delivery/types.go` diventa solo un **alias di compatibilità** (stesso schema
usato per gli eventi in `kernel/event/identities.go`):

```go
package delivery

import kerneldelivery "github.com/Marcuss-ops/PipelineGen/internal/kernel/delivery"

type DestinationKey = kerneldelivery.DestinationKey
type ConflictPolicy = kerneldelivery.ConflictPolicy
type PublishRequest = kerneldelivery.PublishRequest
type PublishResult = kerneldelivery.PublishResult
type UploadOutcome = kerneldelivery.UploadOutcome

const (
    DestinationFailure      = kerneldelivery.DestinationFailure
    DestinationRenderedClip = kerneldelivery.DestinationRenderedClip
    ConflictFail            = kerneldelivery.ConflictFail
    ConflictSkip            = kerneldelivery.ConflictSkip
    ConflictReplace         = kerneldelivery.ConflictReplace
)
```

Nessun call-site di `capabilities/delivery` cambia (alias = identità di tipo).

### 2. `platform/drive` importa il kernel

Sostituire in `publisher.go`, `publisher_types.go`, `publisher_resolve.go`, `uploader_put.go`:

```go
- delivery "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
+ delivery "github.com/Marcuss-ops/PipelineGen/internal/kernel/delivery"
```

Per `artifact_publisher_adapter.go`, dove convivono `delivery` (tipo) e `finalization` (logica):
separare l'adapter in due file o spostare l'alias nel kernel e tenere l'import di finalization solo
nel punto che implementa il metodo del capability.

### 3. Gate automatico (forward prevention)

Aggiungere in `architecture/policy.yaml` la regola di layering (oggi assente):

```yaml
- id: platform_must_not_import_capabilities
  severity: error
  from: { glob: "internal/platform/**" }
  forbid_import: { glob: "internal/capabilities/**" }
  note: "platform è adapter: dipende solo da kernel/pkg"
```

E registrarla in `cmd/archcheck` come check con allowlist temporanea per i file non ancora migrati
(vedi punto 4): la allowlist è un elenco esplicito di coppie `(file, target)`, non un glob largo.

### 4. Migrazione per famiglie (ordine)

1. `drive → delivery` (pilota, 4 file) — come sopra;
2. `drive → finalization` (1 file, `artifact_publisher_adapter.go`);
3. `httpserver* → middleware` (spostare i tipi di middleware/health nel kernel);
4. `postgres/media → mediaregistry` + `assets/persistence` (le interfacce sono già in
   `assets/ports` o `ports/`: sostituire l'import con l'interfaccia port e registrare
   l'adapter nel composition root);
5. `sqlite/*` — stesso schema;
6. `rustexec`, `youtube`, `audio`, `overlays`, `downloader`, `jobs/local`.
La allowlist del gate si svuota famiglia per famiglia; nessun blocco totale in un colpo.

## Test da aggiungere

- Un test Go che esegue lo stesso controllo di layering (sul grafo `go list`) come unit test,
  così fallisce in CI anche senza archcheck:

```go
// cmd/archcheck/scan/layering/platform_capabilities_test.go (o package archcheck)
func TestPlatformDoesNotImportCapabilities(t *testing.T) {
    // walk packages, fail listing (src -> import) where src matches
    // internal/platform/** and import matches internal/capabilities/**
}
```

```bash
cd refactored
go test ./cmd/archcheck/... -count=1
go run ./cmd/archcheck --root . | jq '.violations[] | select(.rule=="platform_must_not_import_capabilities")'
```

## Criteri di chiusura

- [ ] `platform/drive` non importa più `capabilities/*`.
- [ ] Regola di policy attiva e `archcheck` la esegue.
- [ ] Allowlist ridotta a zero per la famiglia migrata; le altre famiglie hanno allowlist esplicita
      con ticket di riferimento.
- [ ] `go build ./...` e test di archcheck verdi.

## Non fare

- Non spostare logica di business nel kernel: si spostano solo **tipi/vocabolari** (value object) e
  interfacce; l'implementazione resta in capabilities.
- Non creare pacchetti "compat" per ogni cosa: usare l'alias nel package capability (come già fatto
  per gli eventi) e rimuoverlo quando l'ultimo importatore è migrato.
- Non rompere l'ordine di wiring nel composition root: gli adapter si registrano in
  `internal/app/wiring`.


## Esito parziale — 2026-12-24

- Vocabolario di delivery (`DestinationKey`, `ConflictPolicy`, `PublishRequest`,
  `UploadOutcome`, `PublishAction`, `PublishResult`, `DeriveIdempotencyKey`) spostato in
  `internal/kernel/delivery/publish_contract.go`.
- `internal/capabilities/delivery/types.go` è ora un alias layer (nessun call-site cambiato).
- `platform/drive/publisher_types.go` e `publisher_resolve.go` importano `kernel/delivery`.
- Restano da migrare: `delivery.Publisher` (interfaccia) e `DestinationRegistry`/policy —
  richiedono lo spostamento dell'intero contratto nel kernel (prossimo ticket AC-05b).
- `kernel/delivery` già dichiarato in policy; aggiunti `indexevent` e `concurrency` ai subzones.


## Esito finale — 2026-12-24

- `internal/platform/drive` e `internal/platform/drive/resolver` non importano più alcun
  package `internal/capabilities/*` (verificato con `go list`).
- Vocabolario puro spostato nel kernel con alias di compatibilità:
  - `internal/kernel/delivery`: `Publisher`, `LocationResolverPort` + sentinelle
    `ErrLocationResolver*`, `CanonicalizeDestination`, `ErrDestinationParentMismatch`.
  - `internal/kernel/finalization`: `ArtifactKind`, `ArtifactRequirement`,
    `VerifiedArtifact`, `AssetLocation`, `PublishAction`, `OverlayChildFolder`,
    `PublisherPort`.
  - `internal/kernel/media`: `DriveAudioFile`, `DriveAudioReader`.
- I package capability (`delivery`, `finalization`, `assets/sourcing`, `adminmedia`)
  riesportano i tipi come alias: nessun call-site modificato.
- Nuovo gate `platform_must_not_import_capabilities` + `platform_capabilities_inventory_stale`
  in `cmd/archcheck/scan/boundaries/percheck_platform_capabilities_boundary.go`, registrato
  in `checks.go` e in `architecture/policy.yaml` (hard gates). Allowlist esplicita
  `architecture/platform-capabilities-allowlist.txt` (coppie file -> import, ratchet verso
  il basso; famiglia `platform/drive` = 0 righe).
- Test del gate: 3 casi (nuovo import rifiutato, allowlist+kernel accettati, entry stale).
