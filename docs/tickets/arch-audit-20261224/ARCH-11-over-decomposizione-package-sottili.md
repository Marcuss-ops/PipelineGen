# ARCH-11 · Over-decomposizione: 257/524 package con ≤2 file, 146 package senza test, splicing da gate

**Stato:** APERTO
**Priorità:** P2
**Area:** struttura dei package, manutenibilità, gate architetturali
**Impatto stimato:** riduce il costo di navigazione e le "viti" di import; elimina package che esistono solo per rispettare un contatore

## Evidenza misurata

```bash
# solo file di produzione
python3: 524 package prod, 257 con <=2 file prod, 146 con 1 solo file prod
```

Esempi di frammentazione strutturale (stessa capability spezzata in package
minuscoli con lo stesso shape):

```
internal/capabilities/assets/clips/module.go             (2 files?)
internal/capabilities/assets/clips/bulk/module.go        93 LOC
internal/capabilities/assets/clips/catalog/module.go     166 LOC
internal/capabilities/assets/clips/ingest/module.go       97 LOC
internal/capabilities/assets/clips/operations/module.go  114 LOC
internal/capabilities/assets/clips/processing/module.go   92 LOC
internal/capabilities/assets/clips/publication/module.go  88 LOC
internal/capabilities/assets/clips/submodule/submodule.go 150 LOC
```

`internal/app/wiring/*` è frammentato in 15 sottopackage (`bootstrap`,
`creatorruntime`, `finalization`, `finalizedrive`, `mediahttp`, `vscomposition`…)
e `internal/capabilities/assets/clips/*` in 7.

Cause documentate negli hotspot (`architecture/package_hotspots.json`): i gate
`max_files_per_package: 65` e `max_lines_per_file: 1000` hanno prodotto wave di
split; `internal/capabilities/scripts` ha 68 file prod (registrato hotspot con
deadline 2027-03-31) e `internal/app/wiring` 43. Lo split ha alleggerito il
package radice ma ha creato 146 package mono-file.

Stato dei gate: `go run ./cmd/archcheck` è verde sugli hard gate ma riporta 16
advisory, tra cui `cmd/folderhierarchy/main.go` 435 LOC contro `cmd_main_max_lines: 200`
(regola `thin_command`).

## Causa radice

- Lo split è stato fatto **per file** (per far scendere un contatore), non **per
  responsabilità**: nascono package `module.go` con un `Dependencies` bag e un
  `Register()` che è un semplice wrapper.
- I package mono-file di soli tipi (`ports.go`, `contract.go`, `types.go`) sono
  a volte legittimi (consumer-owned ports), ma molti sono cloni di struttura.

## Soluzione file-per-file

### 1. Criterio di consolidamento (regola oggettiva)

Un package va **unito** al genitore quando:
- ha ≤2 file di produzione, **e**
- non è un package di soli contratti consumato da ≥2 capability, **e**
- non ha un confine di adapter (platform) o di composizione (app).

Un package di soli tipi (`ports`, `contract`) resta separato **solo** se è
importato da package di zone diverse (kernel/capabilities/platform): in quel
caso il posto giusto è comunque `internal/kernel`.

### 2. `internal/capabilities/assets/clips/*`

I 6 sottomoduli (`bulk`, `catalog`, `ingest`, `operations`, `processing`,
`publication`) hanno tutti la forma:

```go
// module.go
type Dependencies struct { ... } // 5-7 campi (vedi warning archcheck)
type Module struct { deps Dependencies }
func NewModule(d Dependencies) *Module
func (m *Module) Register(r Registry)
```

Sono fasi della stessa capability `clips`. Consolidare in un solo package
`internal/capabilities/assets/clips` con un file per fase:

```
internal/capabilities/assets/clips/
    module.go            (il Module unico con Dependencies)
    phase_bulk.go        (contenuto di bulk/module.go)
    phase_catalog.go
    phase_ingest.go
    phase_operations.go
    phase_processing.go
    phase_publication.go
```

Il `Dependencies` unico somma i campi (7-8 al massimo, vedi `max_struct_deps: 8`);
in alternativa si tiene un `Dependencies` per fase dentro lo stesso file.
Aggiornare i 6 import in `internal/app/wiring` e i test che importano i
sottomoduli. Effetto: -6 package, -6 `Register()`, 1 solo punto di wiring.

### 3. `internal/app/wiring/*` (15 sottopackage)

Non tutti vanno uniti. Regola: i sottopackage che contengono **solo** una
funzione di build (`vscomposition/composition.go` 69 LOC,
`bootstrap/types.go` 126 LOC) tornano in `internal/app/wiring` o nel modulo
`internal/app/modules/<dominio>`. I sottopackage con logica reale
(`localizedrender`, `scriptpreflight`, `buildbundle`) restano, perché hanno test
e responsabilità proprie.

Verifica candidati:

```bash
for d in internal/app/wiring/*/; do
  n=$(find "$d" -name '*.go' ! -name '*_test.go' | wc -l)
  loc=$(find "$d" -name '*.go' ! -name '*_test.go' -exec cat {} + | wc -l)
  echo "$n $loc $d"
done | sort -n | head -20
```

Unire solo i package con `n == 1` e `loc < 150` che non hanno test.

### 4. `cmd/folderhierarchy/main.go` (435 LOC > 200)

La regola `thin_command` vuole il main come "root ctx + config + compose + mode
+ shutdown". Estrarre:

```
cmd/folderhierarchy/main.go          (≤120 LOC: flag, ctx, call Run)
cmd/folderhierarchy/run.go           (compose + mode)
cmd/folderhierarchy/service.go       (logica)
```

e aggiungere `cmd/folderhierarchy/run_test.go` con un test sul compose a
dipendenze false. Stesso trattamento per gli altri `cmd/*` che superano i 200
(verificare con `go run ./cmd/archcheck`, regola `thin_command`).

### 5. Non generare nuovi split artificiali

`architecture/policy.yaml` già dichiara `max_files_per_package` e
`max_lines_per_file` **advisory** (non bloccanti) dal 2026-11-16. La conseguenza
pratica: quando un package supera la soglia, la scelta corretta è **estrarre una
responsabilità**, non spostare un file. Aggiungere al ticket di policy una nota:
"nessun nuovo package senza un file `README.md` di una riga che spieghi la
responsabilità e il motivo per cui non sta nel genitore".

## Test di regressione

- `go build ./...` e `go test ./internal/capabilities/assets/clips/... -count=1`
  dopo ogni merge.
- `go run ./cmd/archcheck` deve restare a 0 hard gate e **non** aumentare i
  warning (30 attuali).
- Test di wiring: `internal/app/wiring/*_test.go` esistenti devono continuare a
  passare (sono il contratto di composizione).

## Criterio di chiusura

- Numero di package con un solo file di produzione (in `internal/capabilities` e
  `internal/app`) ridotto almeno del 30%.
- `cmd/folderhierarchy/main.go` ≤ 200 LOC.
- `go run ./cmd/archcheck`: nessuna nuova violazione `thin_command`.
