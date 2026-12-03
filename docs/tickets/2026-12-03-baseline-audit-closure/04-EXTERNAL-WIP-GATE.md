# `archcheck` e `verify-main` rossi per WIP non committato di un altro attore

**Data:** 2026-12-03 (riesaminata 2026-12-03, wave di chiusura)
**Priorità:** P1 (blocca `make verify-architecture` e `make verify-main`)
**Stato:** **ESTERNO** — non va corretto abbassando i budget né allentando i gate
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

## 2. Perché non si chiude qui

- `external` significa esterno: alzare `200`, o allowlistare `crypto/sha256`,
  è esattamente ciò che l'audit vieta (godlike/06 e godlike/08).
- Toccare `internal/gen/mediacontracts` o `cmd/gen_media_constants` mentre
  l'autore li sta scrivendo significa sovrascrivere il suo lavoro; è già
  successo con `editorial_attachment_composition_test.go`, poi corretto da lui.

## 3. `make verify-main` sull'albero condiviso (2026-12-03)

Il gate completo **non arriva in fondo** per tre cause esterne, tutte verificate
una per una; nessuna è nel codice di questa wave:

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

1. [ ] `go run ./cmd/archcheck` → `passed: true`, `total_violations: 0`
       — **non raggiunto**: 2 violazioni, entrambe in file non committati di
       un altro attore (§1).
2. [x] Nessun budget alzato e nessuna allowlist aggiunta — anzi, il `pkg_size`
       vidrush che avevo sforato è stato rientrato (§1.2).
3. [ ] `make verify-main` verde sull'albero definitivo — **non raggiungibile
       ora**: si ferma su `verify-no-secrets` per un file non committato di un
       altro attore (§3), e `verify-static`/`verify-architecture` sono rossi
       per lo stesso WIP.
