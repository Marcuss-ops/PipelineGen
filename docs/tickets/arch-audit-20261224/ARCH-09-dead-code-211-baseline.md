# ARCH-09 · Dead code: 211 funzioni irraggiungibili congelate a ratchet

**Stato:** APERTO
**Priorità:** P1
**Area:** dead code, superficie manutenzione, `internal/capabilities/scripts`
**Impatto stimato:** -211 simboli da mantenere; ogni rimozione riduce il rischio di "ghost logic" e la confusione nei refactor

## Evidenza misurata

`scripts/ci/check-deadcode-baseline.sh` fissa `MAX=211` voci simboliche in
`scripts/ci/deadcode-baseline.txt`. Distribuzione per sottosistema (prime righe):

| Sottosistema | Voci |
|---|---:|
| `internal/capabilities/scripts/**` | 55 |
| `internal/platform/sqlite/**` | 15 |
| `internal/capabilities/voiceover/**` | 11 |
| `internal/capabilities/images/**` | 11 |
| `internal/platform/httpserver/**` | 10 |
| `internal/kernel/script/**` | 9 |
| `internal/capabilities/assets/**` | 9 |
| `internal/kernel/observability/**` | 7 |
| `internal/capabilities/cliprender/**` | 6 |
| `internal/capabilities/youtube/**` | 5 |

Esempi (file → simbolo) dal baseline:

```
internal/capabilities/scripts/audio/asset_resolver.go            RandomClipStartSFXIntents
internal/capabilities/scripts/audio/asset_resolver.go            RandomClipStartSFXIntentsWithPool
internal/capabilities/scripts/generation/plan_builder.go         BuildPlans
internal/capabilities/scripts/overlay_plan.go                    CompileOverlayPlanWithRustResolver
internal/capabilities/scripts/overlay_plan.go                    Runner.analyzeSemanticBundles
internal/capabilities/scripts/overlay_plan.go                    Runner.attachVisualSemantics
internal/platform/sqlite/migrations_verify.go                    ...
```

Il guard è già a ratchet **per simbolo** (non per numero): un nuovo irraggiungibile
fa fallire, un simbolo rimosso **obbliga** ad aggiornare il baseline nello stesso
commit. Il debito quindi non cresce, ma resta.

## Causa radice

Conseguenza diretta dei refactor continui (5.026 file toccati in 90 giorni): le
funzioni vecchie vengono sostituite, ma lasciate lì. Spesso sono:
- wrapper pubblici rimasti dopo l'estrazione di un subpackage;
- funzioni di "compatibilità" a loro volta orfane (l'alias è usato, il wrapper no);
- interi helper di processor mai più registrati nel registry.

## Soluzione file-per-file

Il lavoro è meccanico e va fatto per wave di subsistema, non in un unico commit.
Procedura per ogni voce:

### 1. Conferma dell'irraggiungibilità

```bash
# per un simbolo specifico
go run ./cmd/... # oppure:
grep -rn 'BuildPlans' internal cmd --include='*.go' | grep -v _test.go
```

Il tool di deadcode esegue già l'analisi; ci si fida solo del suo output
(`scripts/ci/deadcode-baseline.txt`). Verificare comunque i falsi positivi:
interfacce implementate via reflection o registri `map[string]func`.

### 2. Rimozione fisica

Esempio `internal/capabilities/scripts/audio/asset_resolver.go`:

- eliminare `RandomClipStartSFXIntents` e `RandomClipStartSFXIntentsWithPool`
  (righe del corpo), insieme ai test che li nominano (`grep -n` nel file
  `*_test.go` dello stesso package);
- se restano helper usati solo da esse, rimuoverli in cascata (il tool li
  segnalerà come nuovi irraggiungibili al giro dopo).

Esempio `internal/capabilities/scripts/overlay_plan.go`:

- rimuovere `CompileOverlayPlanWithRustResolver` e i due metodi
  `Runner.analyzeSemanticBundles` / `Router.attachVisualSemantics` se sono
  orfani. Attenzione: sono metodi su `Runner`, file ad alta frequenza di modifica
  (vedi hotspot) → rimuovere in un commit dedicato, con `go build ./...` e i test
  del package prima e dopo.

### 3. Aggiornamento del baseline (obbligatorio)

```bash
DEADCODE_BASELINE_WRITE=1 bash scripts/ci/check-deadcode-baseline.sh
# verifica del diff: MAX deve scendere, mai salire
git diff scripts/ci/deadcode-baseline.txt
bash scripts/ci/check-deadcode-baseline.sh   # verde
```

Regola: il commit che rimuove N simboli abbassa `MAX` di N e aggiorna il
commento di history nel file (es. `# 2026-12-26 (ARCH-09): scripts wave, 211 -> 180`).

### 4. Priorità di rimozione (dal più alto ritorno)

1. **`internal/capabilities/scripts/**` (55)** — è il package più modificato
   (hotspot), rimuovere qui riduce il rumore di `builder.go`/`runner_*`.
2. **`internal/capabilities/voiceover/**` (11) e `images/**` (11)** — contengono
   anche duplicati (vedi ARCH-10).
3. **`internal/platform/sqlite/**` (15)** — attenzione a non rimuovere stub
   referenziati da build tag o comandi `cmd/admin`.
4. Il resto a seguire.

### 5. Prevenzione

- Il ratchet esiste già; aggiungere in `make verify-main` il target
  `verify-deadcode` (oggi è fuori da `verify-agent` perché richiede il binario
  esterno; usare `scripts/ci/check-deadcode-baseline.sh` che è shell-only e
  quindi può girare in CI senza dipendenze).
- In `.github/workflows` aggiungere uno step che esegua lo script.

## Test di regressione

- `bash scripts/ci/check-deadcode-baseline.sh` (fallisce su crescita o
  disallineamento del baseline).
- `go build ./...` e `go test ./<pkg> -count=1` per ogni package toccato.

## Criterio di chiusura della wave

- `MAX` in `scripts/ci/check-deadcode-baseline.txt` pari a 0 (o al residuo
  documentato come falso positivo del tool con motivazione).
- `bash scripts/ci/check-deadcode-baseline.sh` verde.
- Nota: il valore va abbassato **solo** dopo la rimozione reale, mai per
  allineare il file.
