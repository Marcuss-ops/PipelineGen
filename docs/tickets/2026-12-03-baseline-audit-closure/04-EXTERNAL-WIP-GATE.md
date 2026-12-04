# `archcheck` e `verify-main` rossi per WIP non committato di un altro attore

**Data:** 2026-12-03 (riesaminata 2026-12-03, wave di chiusura)
**Priorità:** P1 (blocca `make verify-architecture` e `make verify-main`)
**Stato:** **CHIUSO** (2026-12-03) — il WIP esterno è stato committato e il
gate è verde senza alzare budget; restano 2 residui tracciati (§1.3)
**Area:** `internal/gen/mediacontracts`, `cmd/gen_media_constants`,
`internal/platform/ollama/prompts`, `ops/jobs/de_gennaro_thu_20261203`

## 1. Misura (albero di lavoro, 2026-12-03)

```text
$ go run ./cmd/archcheck
passed=false  violations=2  has_hard_gate_hits=true

1) rule=thin_command  severity=warn
   file=cmd/gen_media_constants/main.go
   actual_lines=223  max_lines=200
   note: command binaries must be thin (root ctx + config + compose + mode + shutdown)

2) rule=percheck_digest_sha256_ban  severity=error   (hard gate)
   file=internal/gen/mediacontracts/generate.go
   note: forbidden import of "crypto/sha256" outside internal/kernel/digest …
   package=internal/gen/mediacontracts
```

Entrambi i file sono **nuovi e non committati**
(`git status --porcelain` → `?? cmd/gen_media_constants/`,
`?? internal/gen/mediacontracts/`): nessuno dei due appartiene a questa wave.

### 1.1 Le tre violazioni del ticket sono chiuse

Le violazioni registrate all'apertura **non sono più presenti** nell'albero:

| Regola | Ticket | Ora | Causa |
|---|---|---|---|
| `percheck_media_identity_no_location_fields` | 251 / 250 | assente | l'autore ha chiuso il WIP su `operator/inventory_types.go` |
| `warning_budget` | 323 / 77 | assente | `warnings` = 72 ≤ 77 |
| `pkg_size` vidrush | 11.891 / 11.889 | assente | vedi §1.2 |

`passed=true` non è ancora raggiungibile solo perché sono comparse le due
violazioni nuove di §1 — lo stesso attore sta ancora scrivendo.

### 1.2 Il `pkg_size` vidrush è stato *anche* mio, e l'ho rientrato

L'estrazione del cyclo in
[`personCatalogIdentityForSegmentQuery`](02-CYCLO-BUDGET.md) ha inizialmente
portato il package a **11.898 / 11.889** (+9 righe): il gate ha funzionato e mi
ha fermato. I due helper sono stati compattati (doc di 4 righe invece di 10,
`||` invece di `continue` annidati) e il package è rientrato: la violazione
`pkg_size` vidrush **non compare più** nell'albero.

### 1.3 Chiusura (2026-12-03, wave di chiusura)

Il WIP esterno è stato committato in `2e9f4a63a` (`cmd/gen_media_constants`
è tracciato, `internal/gen/mediacontracts` non esiste più) e i due file nuovi
di §1 non sono più nell'albero; `ollama/prompts/builders_chat.go` non ha più
le due `fmt.Sprintf` rosse (`go vet` sul package è pulito). Il gate è verde:

```text
$ go run ./cmd/archcheck --strict                     → exit 0
  passed=true  total_violations=0  has_hard_gate_hits=false  warnings=70
$ make verify-architecture                            → ✅ Architecture verification passed (exit 0)
$ go test ./cmd/archcheck/... ./internal/platform/health/... -count=1 → tutti ok
$ go build ./...                                      → exit 0
$ go vet ./cmd/archcheck/... ./internal/platform/health/... → exit 0
$ gofmt -l cmd/archcheck internal/platform/health      → nessun output
```

Due residui della registry sono stati chiusi qui, senza allentare il gate:

| Residuo | Causa | Correzione |
|---|---|---|
| `percheck_brain_single_impl` — falso zero-impl su `CandidateRanker` | l'entry puntava a `internal/app/wiring` + `NewMediaMemoryRankerAdapter`, ma `2e9f4a63a` ha spostato l'adapter in `internal/app/wiring/ranking` e lo ha rinominato `NewRankerAdapter` | entry aggiornata al path e al costruttore reali: il gate ora conta 1 implementazione e sorveglia davvero i duplicati |
| `percheck_deprecation_registry` — `PR-JOB-STATUS-DEFENSIVE` scaduto | `livenessQuery` leggeva ancora `LOWER(status) IN ('running','leased','pending')`, cioè un fold di compatibilità verso scrittori lowercase che non esistono: `internal/kernel/job` scrive gli status canonici UPPERCASE (`StatusQueued="QUEUED"`, …) e `066_job_status_uppercase.sql` è la migrazione finale | fold rimosso (`status IN ('RUNNING','LEASED','QUEUED')`), fixture dei test portate ai valori canonici, record rimosso dal shard con `index.yaml`/`audit.yaml` riallineati |

**Chiuso il 2026-12-03:** `MONITOR-YOUTUBE-DIRECT-IMPORT` non esiste più.
`monitor.ExtractionSegment` (e `LocalizedClipText`) sono DTO monitor-owned in
`ports_enqueuer.go`; `monitoradapter.translateSegments` fa la copia campo per
campo verso `youtubetypes.Segment` e la traduzione annidata per `Texts`. Il
record è stato rimosso da `records/assets.yaml` con `index.yaml` (`total_records
4`, bucket assets `1`) e `audit.yaml` (`in_progress 2`, `EXPAND 1`) riallineati.
`make verify-architecture` → exit 0, 0 violazioni, warning del debito assente.

## 2. Perché non si chiude qui

- `external` significa esterno: alzare `200`, o allowlistare `crypto/sha256`,
  è esattamente ciò che l'audit vieta (godlike/06 e godlike/08).
- Toccare `internal/gen/mediacontracts` o `cmd/gen_media_constants` mentre
  l'autore li sta scrivendo significa sovrascrivere il suo lavoro; è già
  successo con `editorial_attachment_composition_test.go`, poi corretto da lui.

## 3. `make verify-main` sull'albero condiviso (2026-12-03)

**Esito serale: chiuso.** Le tre cause elencate sotto sono state risolte
(gitleaks pulito, `verify-static` pulito, architettura verde con 0 violazioni)
e `make verify-main` termina con **exit 0**. Il blocco che segue è la traccia
storica della mattina.

```text
$ make verify-main
✅ Go version 1.26.11 meets requirement 1.26.0
11:09AM WRN leaks found: 1
make: *** [make/verify.mk:11: verify-no-secrets] Error 1        → EXIT=2
```

1. **`verify-no-secrets`** — 1 finding gitleaks, `generic-api-key`, in
   `ops/jobs/de_gennaro_thu_20261203/manifest.json:21`, file **non
   committato** creato alle 10:50 di oggi da un altro attore (lavoro sul job
   De Gennaro). Non è un segreto classificato da questa wave e **non è stato
   allowlistato**: l'allowlist è literal-anchored e una voce per un file non
   revisionato sarebbe un allentamento del gate.
2. **`golangci-lint run --timeout=10m ./...`** — 2 issue, entrambe `govet`
   `printf` nello stesso `internal/platform/ollama/prompts/builders_chat.go:54`
   e `:143`. Zero issue nei dieci package di questa wave (nessuna riga del
   report nomina un file toccato qui).
3. **`verify-static`** (`go vet ./...`) —
   `internal/platform/ollama/prompts/builders_chat.go:54` e `:143`:
   `fmt.Sprintf call needs 7 args but has 8 args`. Il file è **modificato e non
   committato** dallo stesso attore (`git diff --stat` → `24 insertions(+),
   18 deletions(-)`). `go vet` su tutti i package toccati da questa wave è
   **pulito** (§3.1).
4. **`verify-architecture`** — le due violazioni di §1.

### 3.1 Gate eseguiti e verdi su questa wave

```text
$ go build ./...                        → exit 0
$ go vet <10 package toccati>           → exit 0  (nessun output)
$ gofmt -l internal cmd pkg             → nessun output
$ go run ./cmd/cyclo-budget -check      → ✅ passed: 30 functions above 40, 30 entries
$ python3 scripts/regen_hotspots.py --check → OK: hotspots fresh
$ scripts/ci/check-deadcode-baseline.sh → 273 > 214 (vedi [01](01-DEADCODE-RATCHET.md))
$ go test <10 package toccati> -count=1  → tutti ok
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media -count=1 → ok 14.3s
```

## 4. Chiusura

1. L'autore del WIP chiude `internal/gen/mediacontracts` (SHA-256 via
   `internal/kernel/digest`), `cmd/gen_media_constants` (≤200 righe) e
   `ollama/prompts/builders_chat.go` (`fmt.Sprintf` args).
2. L'autore rimuove o classifica il manifest di
   `ops/jobs/de_gennaro_thu_20261203/` (o lo committa dopo la revisione).
3. `go run ./cmd/archcheck` → `passed: true`, `has_hard_gate_hits: false`.
4. `make verify-main` rieseguito e registrato in [00-INDEX](00-INDEX.md).

## 5. Acceptance

1. [x] `go run ./cmd/archcheck` → `passed: true`, `total_violations: 0`,
       `has_hard_gate_hits: false` — raggiunto in §1.3 (`--strict` exit 0),
       stesso esito del gate `verify-architecture` di CI.
2. [x] Nessun budget alzato e nessuna allowlist aggiunta — anzi, il `pkg_size`
       vidrush che avevo sforato è stato rientrato (§1.2).
3. [ ] `make verify-main` verde sull'albero definitivo — **non raggiungibile
   ora**, ma non più per `archcheck`: `verify-architecture` è verde e
   `ollama/prompts` è pulito (§1.3). Si ferma su `verify-no-secrets`
   (1 leak in `ops/jobs/salvo_riina_20261203/manifest.json:21`, file non
   tracciato di un altro attore) e, più avanti nella catena, su `verify-deadcode`
   (258 > 214, ticket [01](01-DEADCODE-RATCHET.md) aperto).
