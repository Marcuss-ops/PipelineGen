# 08 — `script_gemma` somma chiamate parallele e sembra il collo di bottiglia

**Data:** 2026-12-14
**Priorità:** P1 (indirizza male l'ottimizzazione: indica lo script dove il costo è il render)
**Area:** `internal/capabilities/scripts/performance/resolver.go` + `format.go`
**Stato:** FATTO (2026-12-14)
**Evidenza (misura prima, 2026-12-14):**

```
# job_1797236537115584066_20889315 (run caldo, 45 clip, 1 lingua)
wall                        = 365,7 s
stage generate              = 135,8 s
somma operazioni ollama      = 359,0 s su 63 chiamate (concorrenza 3)

scripts/with-velox-auth bash -c './bin/admin job-timings --last 3 --format text'
script_gemma  min 358.99s  median 358.99s  max 543.67s  % wall 98.0%
```

`script_gemma` vale **2,6 volte** il proprio stage (`generate` 135,8 s). Un numero
maggiore dello stage che lo contiene non è un tempo di parete: è la somma di
chiamate eseguite in parallelo.

## Sintomo

La tabella del report mette in colonna `% wall` un valore che, per `script_gemma`,
non è una quota del wall. Un operatore legge "lo script è il 98% del job" e va a
ottimizzare l'LLM, mentre il 78% del job freddo è attesa dei render
(`scene_ready_wait_localized_renders`).

Numeri dello stesso giorno che lo confermano:

| Job | wall | stage generate | somma ollama | chiamate |
|---|---:|---:|---:|---:|
| `job_1797236537115584066_20889315` | 365,7 s | 135,8 s | 359,0 s | 63 |
| `job_1797192564668215410_c951e3db` | 1179,5 s | 878,0 s | 488,5 s | 77 |
| `job_1797234361322892125_6f1b656c` | 1250,0 s | 970,0 s | 0 s (tutto da cache) | 0 |

## Causa

`resolver.go:37` documenta la scelta:

```go
// script_gemma: aggregate every Ollama "generate" operation on the run.
gemmaMS := gemmaInferenceMS(run)
...
measure(PhaseScriptGemma, srcOllamaGenerate, gemmaMS, nil),
```

`gemmaInferenceMS` (`resolver.go:77`) somma `DurationMs` di ogni operazione
`ollama/generate`. Con `script_generation_concurrency: 3` (config.yaml:384) la
somma supera il tempo di parete.

`report.go:6` porta solo `DurationMS` in `PhaseMeasurement`, e `format.go:33`
stampa `PctWall` come se ogni fase fosse un tempo di parete. Non esiste un campo
che distingua "durata di parete" da "somma di lavoro".

## Come risolverlo

### Passo 1 — Dichiarare la natura della fase

In `internal/capabilities/scripts/performance/phase.go` aggiungere alla
definizione di ogni fase la sua natura:

```go
// PhaseKind dice come si legge DurationMS: un tempo di parete (una sola
// catena, sovrapponibile ad altre fasi) oppure una somma di lavoro eseguito in
// parallelo (non additiva, non confrontabile con il wall).
type PhaseKind string

const (
	PhaseKindWall PhaseKind = "wall"
	PhaseKindSum  PhaseKind = "sum"
)

func KindOf(p PerformancePhase) PhaseKind {
	switch p {
	case PhaseScriptGemma, PhaseEdgeTTS:
		return PhaseKindSum
	default:
		return PhaseKindWall
	}
}
```

`PhaseEdgeTTS` è anch'essa una somma: `tts_concurrency: 8`, e
`synthesize` ha media 8,9 s su 2.411 chiamate.

### Passo 2 — Portare il campo fino al report

`PhaseMeasurement` (`report.go:6`) e `PhaseStats` (`PctWall` è definito in
`report.go:111`) ricevono `Kind PhaseKind`. `measure()` in `resolver.go:104`
valorizza `Kind: KindOf(phase)`, e l'aggregatore (`aggregator.go`, dove si
calcola `PctWall`) lo propaga.

### Passo 3 — Non calcolare `% wall` su una somma

In `aggregator.go`, dove si calcola `PctWall`, saltare il calcolo quando
`Kind == PhaseKindSum` (lasciare `PctWall = 0` e un flag `PctComparable=false`
accanto al campo in `report.go:111`).
In `format.go:23-38` stampare per quelle fasi `-` nella colonna `% wall` e un
suffisso nel nome:

```
script_gemma (somma)   359.00s  ...  -      2
edge_tts (somma)       372ms    ...  -      3
```

### Passo 4 — Dare all'operatore il numero giusto

Aggiungere una riga esplicita, accanto a `critical path`, con il tempo di parete
dello stage che contiene la somma:

```
stage generate: 135.80s wall (ollama 359.00s su 63 chiamate, concorrenza 3)
```

Il dato esiste già: `steps` contiene gli execution step e
`stepDuration(steps, "SCRIPT")` è già usato per `render_enqueue`
(`resolver.go:66`). Riusare lo stesso lettore.

### Passo 5 — Test

| File | Caso | Asserzione |
|---|---|---|
| `resolver_test.go` (esistente) | due chiamate ollama da 10 s in un run da 15 s | `PhaseScriptGemma.DurationMS == 20000`, `Kind == sum`, `PctComparable == false` |
| `format_test.go` (esistente) | report con fase somma | la colonna `% wall` contiene `-` per quella riga |
| `aggregator_test.go` (esistente) | fase wall e fase somma | `PctWall` calcolato solo per la fase wall |

## Verifica

```bash
go test ./internal/capabilities/scripts/performance/...

scripts/with-velox-auth bash -c './bin/admin job-timings --last 3 --format text'
```

Esito atteso: `script_gemma` e `edge_tts` marcate come somma, `% wall` vuoto, e
la riga `stage generate: … wall` presente.

## Criterio di chiusura

- [x] Nessuna fase di tipo somma riporta una percentuale di wall.
- [x] Il tempo di parete dello stage `generate` è stampato.
- [x] Test verdi; output `job-timings` reale verificato.

## Rischi

- Il cambio tocca il formato testuale: i consumatori che parsano la tabella
  (`format_test.go`, eventuali script) vanno aggiornati nello stesso commit.
- Non togliere la somma: serve per sapere quanto costa l'LLM in totale. Va solo
  etichettata per quello che è.

## Esito (2026-12-14)

**File modificati**

- `internal/capabilities/scripts/performance/phase.go`: `PhaseKind`
  (`wall`/`sum`) e `KindOf`, unico proprietario della decisione. `script_gemma`
  e `edge_tts` sono somme di chiamate concorrenti. Aggiunta la costante
  `PhaseScriptStage` (wall dello step SCRIPT), fuori da `Phases()` perché è un
  valore derivato, non una fase prodotta dal resolver.
- `report.go`: `PhaseMeasurement.Kind`, `PhaseStats.Kind` e
  `PhaseStats.PctComparable`; `AggregatePerformanceReport.ScriptStage`.
- `resolver.go`: `measure()` timbra il `Kind`.
- `aggregator.go`: `PctWall` è calcolato **solo** per le fasi wall;
  `ScriptStage` è aggregato come le altre fasi.
- `format.go`: le somme si chiamano `<fase> (sum)` e la colonna `% wall` mostra
  `-`; sotto la tabella compare `script stage: <mediana> wall (median)`.

**Test**

- `internal/capabilities/scripts/performance/phase_kind_test.go` (nuovo): la
  somma resta riportata ma non ha percentuale; `script_gemma` in tabella mostra
  `-`; la riga dello stage c'è; il registro `KindOf` è fissato.

**Verifica (binario reale)**

```bash
scripts/with-velox-auth bash -c '/tmp/admin-fix job-timings --last 3 --format text'
```

Prima ogni fase era una percentuale del wall, inclusa `script_gemma` (98% su un
job che passava la maggior parte del tempo ad aspettare la GPU). Ora:

```
phase               min      median   ...
wall                326.64s  326.64s  ... 100.0%  2
script_gemma (sum)  358.99s  358.99s  ...  -       1
edge_tts (sum)      372ms    372ms    ...  -       2
rust_mix            105.33s  105.33s  ...  32.8%   2

script stage: 75.67s wall (median) — script_gemma aggregates calls that ran concurrently
```

**Criteri**

- [x] Nessuna fase di somma mostra `% wall`.
- [x] Il wall dello stage SCRIPT è visibile accanto alla somma.
- [x] La somma resta riportata (non viene nascosta).
