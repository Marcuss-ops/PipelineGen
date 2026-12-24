# Wave ARCH — Audit architetturale · 2026-12-24

**Stato:** wave APERTA (12 ticket: 4 P0, 6 P1, 2 P2)

**Obiettivo:** chiudere i problemi strutturali misurati sul codice `refactored/` il
24/12: inversioni di dipendenza, complessità ciclomatica fuori budget, stato
globale mutabile, primitive obsession, perdita di cancellazione/contesti,
concorrenza non strutturata, dead code, violazioni SSOT, over-decomposizione e
igiene del repository.

**Fonte dati (tutta riproducibile):**

| Comando | Risultato |
|---|---:|
| `git ls-files '*.go' \| wc -l` | 6.399 file (2.995 test, 46,8%) |
| `git ls-files '*.go' \| xargs cat \| wc -l` | 1.151.453 LOC |
| package Go | 529 (257 con ≤2 file di produzione) |
| `git log --since=90.days --name-only -- '*.go' \| sort -u` | 5.026 file toccati (78,5%) |
| `go build ./...` | ✅ verde |
| `go run ./cmd/archcheck` | 0 hard gate, 16 advisory warn, 30 warning |
| `go run ./cmd/cyclo-budget -check` | ❌ **32 regressioni** (baseline 26 funzioni > cc 40) |
| `scripts/ci/deadcode-baseline.txt` | 211 funzioni irraggiungibili ammesse |

**Mappa dei ticket**

| ID | Problema | Priorità | File guida |
|---|---|---|---|
| [ARCH-01](ARCH-01-inverted-deps-platform-to-capabilities.md) | 115 edge `platform → capabilities`: l'adapter importa il business | P0 | `internal/platform/postgres/media/committer.go` |
| [ARCH-02](ARCH-02-capabilities-direct-platform-imports.md) | 157 import diretti `capabilities → platform` (26 target concreti) | P0 | `internal/capabilities/admin/module.go` |
| [ARCH-03](ARCH-03-cyclomatic-hotspots-budget-rossi.md) | 32 funzioni sopra budget cyclo, 5 hotspot > 70 | P0 | `internal/capabilities/scripts/final_job_source.go` |
| [ARCH-04](ARCH-04-global-mutable-state-semafori.md) | 4 canali globali + stato mutabile condiviso non iniettabile | P0 | `internal/app/modules/script/prewarm_batcher.go` |
| [ARCH-05](ARCH-05-primitive-obsession-map-string-any.md) | 1.379 `map[string]any` nel codice di produzione | P1 | `internal/capabilities/overlays/style.go` |
| [ARCH-06](ARCH-06-context-cancellazione-processi.md) | 121 `context.Background/TODO`, 5 `exec.Command` senza Context | P1 | `internal/capabilities/jobs/worker_execution.go` |
| [ARCH-07](ARCH-07-regexp-ricompilate-e-timer.md) | 2 `regexp` ricompilate in funzione + `time.After` in loop di retry (verifica AST) | P2 | `internal/capabilities/images/ingest_utils.go` |
| [ARCH-08](ARCH-08-goroutine-non-strutturate.md) | 81 `go func(` nudi vs 23 `errgroup` | P1 | `internal/platform/sqlite/outboxevents/pool.go` |
| [ARCH-09](ARCH-09-dead-code-211-baseline.md) | 211 funzioni irraggiungibili congelate a ratchet | P1 | `scripts/ci/deadcode-baseline.txt` |
| [ARCH-10](ARCH-10-ssot-duplicazioni-contratti-e-commit.md) | SSOT duplicata: tassonomia canali e doppio commit postgres/sqlite | P1 | `internal/capabilities/channels/contract.go` |
| [ARCH-11](ARCH-11-over-decomposizione-package-sottili.md) | 257/524 package con ≤2 file di produzione, splicing da gate | P2 | `internal/app/wiring/*` |
| [ARCH-12](ARCH-12-igiene-repository-artefatti-stale.md) | Directory stale untracked, 6 GB `data/`, 934 MB `bin/` | P2 | repo root |

## Ordine di esecuzione consigliato

1. **ARCH-03** (budget cyclo rosso oggi) — si sblocca solo estraendo funzioni; è
   prerequisito per toccare in sicurezza `scripts/` negli altri ticket.
2. **ARCH-01** e **ARCH-02** insieme: il confine si sistema una volta sola,
   spostando i contratti in `internal/kernel` o `internal/capabilities/*/ports`.
3. **ARCH-04** e **ARCH-06/07/08**: igiene di concorrenza e contesti, meccanica e
   a basso rischio una volta aperti i file.
4. **ARCH-05**, **ARCH-10**: tipizzazione dei payload e SSOT dei contratti.
5. **ARCH-09**, **ARCH-11**, **ARCH-12**: ratchet e pulizia.

## Regola comune di chiusura

Ogni ticket si chiude solo con: commit pushato su `origin/main`, test unitari
verdi dei pacchetti toccati, `go build ./...` verde e il comando di verifica del
ticket che torna pulito (per ARCH-01/02: `go run ./cmd/archcheck`; per ARCH-03:
`go run ./cmd/cyclo-budget -check`; per ARCH-09: `bash scripts/ci/check-deadcode-baseline.sh`).
