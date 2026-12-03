# Ripristino della baseline verificabile — wave del 2026-12-03

**Data:** 2026-12-03
**Base:** `refactored` @ `15fa6747046b99e32915dda9b41b41a728d432a5` (HEAD) + albero di lavoro della wave
**Origine:** audit statico su baseline, correttezza architetturale, resilienza,
semplificazione e performance.
**Regola della wave:** un criterio è soddisfatto solo con il comando eseguito e
l'output nella scheda. Ciò che richiede una push o un ambiente esterno è
`BLOCCATO` con il motivo, mai `DONE` per deduzione.

## 1. Criteri di accettazione (19)

| # | Area | Criterio | Stato | Evidenza |
|---|---|---|---|---|
| 1 | Baseline | `go build ./...` exit 0 | **OK** | §2 |
| 2 | Baseline | `go vet ./...` exit 0 | **OK (wave) / ESTERNO** | §2, [04](04-EXTERNAL-WIP-GATE.md) §3 |
| 3 | Baseline | `gofmt -l` vuoto sui package toccati | **OK** | §2 |
| 4 | Baseline | `golangci-lint run ./...` = 0 issue | **ESTERNO** | 2 issue, entrambe in un file non committato di un altro attore: [04](04-EXTERNAL-WIP-GATE.md) §3 |
| 5 | Baseline | `make verify-main` exit 0 | **BLOCCATO** | [04](04-EXTERNAL-WIP-GATE.md) §3 |
| 6 | Baseline | Registry generati freschi (`regen_hotspots.py --check`) | **OK** | §2 |
| 7 | Baseline | Checkout pulito riproducibile: fixture mediamemory vendorizzata e validata contro il pin BrainRust | **OK** | [01](../../../make/verify.mk), `testdata/media-ranker/v1/fixtures.json` |
| 8 | Baseline | Nessuna dipendenza implicita da `bin/mediasampler` nei test di wiring | **OK** | `internal/app/wiring/mediasampler_stub_test.go` (`TestMain`) |
| 9 | Architettura | Un solo owner dei conteggi: `catalog.yaml` non duplica i numeri, rimanda al registry generato | **OK** | `architecture/catalog.yaml`, `architecture/current.yaml` |
| 10 | Architettura | Astrazioni senza consumatori rimosse | **PARZIALE** | `golangci-lint` unused = 0; sweep eseguita: 273 → 258 senza perdere un test; i 44 residui sono decisioni di cablaggio, 42 nella wave ED: [01](01-DEADCODE-RATCHET.md) |
| 11 | Architettura | N+1 eliminato: una pagina di ricerca = una sola statement | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) |
| 12 | Architettura | I predicati workspace/lifecycle valgono anche per la riga idratata | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) §3 |
| 13 | Correttezza | Ordine, score, `minScore` e filtri della ricerca invariati | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) §3 |
| 14 | Resilienza | Boot doctor cancellabile e atteso da `Databases.Close()` | **OK** | [07](07-BOOT-DOCTOR-LIFECYCLE.md) |
| 15 | Resilienza | Cleanup dei test chiude l'intero `DatabaseSet` | **OK** | [07](07-BOOT-DOCTOR-LIFECYCLE.md) §3 |
| 16 | Resilienza | Contatori Prometheus asseriti in delta, test ripetibili con `-count=N` | **OK** | [07](07-BOOT-DOCTOR-LIFECYCLE.md) §4 |
| 17 | Performance | Benchmark before/after con numeri reali, non stime | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) §4 |
| 18 | Performance | Allocazioni misurate prima/dopo | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) §4 |
| 19 | Performance | Benchmark riproducibile e documentato (comando + prerequisito) | **OK** | [06](06-MEDIA-SEARCH-NPLUS1.md) §4, [05](05-POSTGRES-GUARD.md) §3 |

## 2. Evidenze eseguite

```text
$ go build ./...                                   → exit 0
$ go vet <10 package toccati dalla wave>           → exit 0 (nessun output)
$ gofmt -l internal cmd pkg                        → nessun output
$ go run ./cmd/cyclo-budget -check                 → ✅ passed: 30 functions above 40, 30 baseline entries
$ python3 scripts/regen_hotspots.py --check        → OK: hotspots fresh
$ scripts/ci/check-deadcode-baseline.sh            → 258 unreachable (max 214): [01](01-DEADCODE-RATCHET.md)
$ go test <10 package della sweep dead-code>        → exit 0, tutti ok (nessun test rimosso)
$ go run ./cmd/archcheck                           → passed=false, 2 violazioni, hard=true: [04](04-EXTERNAL-WIP-GATE.md)
$ golangci-lint run --timeout=10m ./...             → 2 issues (govet printf), entrambe in
                                                     internal/platform/ollama/prompts/builders_chat.go
                                                     (file esterno non committato): [04] §3
$ make verify-main                                → si ferma in verify-no-secrets (file esterno non committato): [04](04-EXTERNAL-WIP-GATE.md) §3
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media \
    -run 'TestCutover|TestHNSW|TestMediaSearcherStatementsDoNotScaleWithPageSize' -count=1 → ok (14.340s)
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media \
    -run '^$' -bench BenchmarkMediaSearcherSearch -benchtime=1x -benchmem → 20.171.613 ns/op, 195.488 B/op, 2818 allocs/op
```

Chiusure di questa wave, con la prova negativa quando esiste:

- [02](02-CYCLO-BUDGET.md) — cyclo budget **CHIUSO**: 10 regressioni → 0;
  baseline rigenerata solo verso il basso (37 → 30 entry, nessun valore alzato,
  nessuna entry aggiunta).
- [05](05-POSTGRES-GUARD.md) — guardia N+1 **CHIUSA**: nuova guardia
  statement-count (fallisce su `1+N`, provato con una sonda temporanea che
  produce `8 → 106` statement) + job CI `postgres-media` con lo stesso pin
  pgvector, fail-closed anche su `SKIP`.

## 3. Residui dichiarati (non nascosti)

| # | Problema | Stato | Scheda |
|---|---|---|---|
| A | CI GitHub non ancora provata: serve una push autorizzata (e il WIP esterno va chiuso prima) | **BLOCCATO** | [03](03-CI-PUSH-PROOF.md) |
| B | Dead-code ratchet: 258 funzioni irraggiungibili contro `MAX=214` (dopo la sweep, −15) | **APERTO** | [01](01-DEADCODE-RATCHET.md) |
| C | Cyclo budget: 10 regressioni (ticket: 2) | **CHIUSO** | [02](02-CYCLO-BUDGET.md) |
| D | `archcheck` rosso: le 3 violazioni del ticket sono chiuse, ne restano 2 nuove di un altro attore | **ESTERNO** | [04](04-EXTERNAL-WIP-GATE.md) |
| E | La guardia N+1 non è imposta in CI senza `TEST_POSTGRES_DSN` | **CHIUSO** | [05](05-POSTGRES-GUARD.md) |

## 4. Nota sull'albero condiviso

Durante la wave un altro attore ha continuato a modificare l'albero mentre i
gate venivano misurati. Effetti osservati e registrati, non nascosti:

- `internal/capabilities/scripts/runner_phase_audio.go` è passato da 8 a 22
  righe di diff *durante* la wave e la sua complessità è rientrata da 42 a ≤40
  per mano dell'autore: la regressione `runAudioCompilePhase` si è chiusa da
  sola.
- `internal/platform/ollama/prompts/builders_chat.go` ha introdotto un
  `fmt.Sprintf` con un argomento in più (24 righe di diff, non committate):
  `go vet ./...` è rosso per quel file, non per questa wave.
- `internal/gen/mediacontracts/` e `cmd/gen_media_constants/` sono nuovi e non
  committati: portano le due violazioni `archcheck` attuali.
- `ops/jobs/de_gennaro_thu_20261203/manifest.json` (non committato, creato alle
  10:50) fa scattare `generic-api-key` in `make verify-no-secrets`.

`make verify-main` va quindi rieseguito dopo che quel WIP è chiuso o
committato: nessuno di questi quattro punti è stato corretto qui, perché sono
file in scrittura di un altro attore, e nessun budget o allowlist è stato
allentato per farli passare.
