# AC-03 · `classifyRunFailure` (CC 56): da catena `if` a tabella di regole

**Stato:** CHIUSO (codice+test)
**Priorità:** P1
**Area:** `internal/capabilities/scripts/jobs/failure_class.go`
**Evidenza:** CC misurata 56 su 200 righe; è il classificatore che decide se un job può essere
ritentato. Un suo falso positivo costa un intero retry (o un render remoto doppio, vedi il caso
`PUBLISHING_DOCUMENTS_FAILED` → `FailureRemoteNotFound` documentato nel file stesso).

[Indice della wave](00-INDEX.md)

## Problema

La funzione è una catena imperativa di ~25 rami `if code == ... || has(...)`, con `switch` annidati e
condizioni multi-stringa. Ogni nuovo caso storico aggiunge un `if` in mezzo agli altri: l'ordine è
significativo ma invisibile, e non esiste un test esaustivo per regola (solo casi sparsi).

Sintomi concreti:
- **ordine implicito**: una regola aggiunta in fondo può essere ombreggiata da una più in alto;
- **nessuna tabella leggibile**: per capire perché un messaggio è `deterministic` bisogna leggere
  200 righe in sequenza;
- **change amplification**: ogni nuova famiglia di errore tocca la funzione, che è già al 56 di CC.

## Dove intervenire

- [`internal/capabilities/scripts/jobs/failure_class.go`](../../../internal/capabilities/scripts/jobs/failure_class.go)
- nuovo [`internal/capabilities/scripts/jobs/failure_class_rules.go`](../../../internal/capabilities/scripts/jobs/failure_class_rules.go)
- nuovo [`internal/capabilities/scripts/jobs/failure_class_table_test.go`](../../../internal/capabilities/scripts/jobs/failure_class_table_test.go)

## Soluzione passo per passo (codice)

### 1. Struttura dichiarativa (`failure_class_rules.go`)

```go
package jobs

import (
    "strings"

    job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// failureRule is one entry of the ordered classifier table. A rule fires when
// its Stage/Code filters match AND its Predicate (if any) is true. The FIRST
// matching rule wins, exactly like the historical if-chain: the order of
// failureRules IS the behaviour.
type failureRule struct {
    Name      string
    Code      string   // exact match on normalized code; "" = any
    CodePrefix string  // optional prefix match (e.g. "EDITORIAL_")
    Stage     string   // optional
    Predicate func(msg string) bool // optional: substring anchors
    Class     job.FailureClass
}

// failureRules is the single decision table. Keep it in evaluation order:
// more specific rules first, generic ones last.
var failureRules = []failureRule{
    {
        Name: "probe_host_verdict", Stage: "",
        Code: "OUTPUT_VALIDATION_UNAVAILABLE",
        Predicate: anchors("ffprobe exec: signal: killed", "signal: killed",
            "probe_timeout", "probe canceled", "probe cancelled",
            "independent output ffprobe failed"),
        Class: job.FailureInfrastructure,
    },
    { Name: "asset_integrity_conflict",
      Predicate: anchors("final_job asset integrity conflict", "conflicting physical metadata"),
      Class: job.FailureDeterministic },
    // … una voce per ogni ramo della vecchia funzione, nello stesso ordine …
    { Name: "word_budget", Code: "WORD_BUDGET_FAILED", Class: job.FailureDeterministic },
    { Name: "editorial_prefix", CodePrefix: "EDITORIAL_", Class: job.FailureDeterministic },
    // ecc.
}

func anchors(needles ...string) func(string) bool {
    return func(msg string) bool {
        for _, n := range needles {
            if strings.Contains(msg, n) { return true }
        }
        return false
    }
}
```

### 2. La funzione diventa un ciclo

```go
func classifyRunFailure(stage, code, message string) job.FailureClass {
    stage = strings.ToUpper(strings.TrimSpace(stage))
    code = strings.ToUpper(strings.TrimSpace(code))
    msg := strings.ToLower(strings.TrimSpace(message))
    for _, r := range failureRules {
        if r.Code != "" && r.Code != code { continue }
        if r.CodePrefix != "" && !strings.HasPrefix(code, r.CodePrefix) { continue }
        if r.Stage != "" && r.Stage != stage { continue }
        if r.Predicate != nil && !r.Predicate(msg) { continue }
        return r.Class
    }
    return job.FailureUnknown
}
```

La CC della funzione scende a ~8; la complessità si sposta in **dati** verificabili.

### 3. Test tabellare esaustivo

```go
func TestFailureRulesTable(t *testing.T) {
    cases := []struct{ stage, code, msg string; want job.FailureClass }{
        {"", "OUTPUT_PROBE_TIMEOUT", "", job.FailureInfrastructure},
        {"", "", "ffprobe exec: signal: killed", job.FailureInfrastructure},
        {"", "WORD_BUDGET_FAILED", "", job.FailureDeterministic},
        {"", "EDITORIAL_ANYTHING", "", job.FailureDeterministic},
        {"", "PUBLISHING_DOCUMENTS_FAILED", "job_not_found", job.FailureRemoteNotFound},
        {"", "PUBLISHING_DOCUMENTS_FAILED", "capability is unavailable", job.FailureConfiguration},
        {"", "TEXT_GENERATION_FAILED", "circuit breaker", job.FailureProvider},
        {"", "UNKNOWN_CODE", "whatever", job.FailureUnknown},
    }
    for _, c := range cases {
        if got := classifyRunFailure(c.stage, c.code, c.msg); got != c.want {
            t.Errorf("%s/%s/%q: got %s want %s", c.stage, c.code, c.msg, got, c.want)
        }
    }
}
```

In più: un test che **legge i casi storici** da un file `testdata/failure_classes.jsonl`
(campione dei 135 job falliti del 2026-11-17..20 citati nel commento di testa) e verifica che
la classificazione sia invariata dopo il refactoring.

### 4. Vincolo di ordine documentato

Aggiungere in testa al file:

```go
// ORDER MATTERS. failureRules is evaluated top-down; a rule added above an
// existing one can shadow it. Every rule MUST carry a unique Name so table
// tests and log lines can identify the fired rule.
```

## Test da aggiungere

- `TestFailureRulesTable` (sopra);
- `TestFailureRulesGoldenCorpus`: corpus JSONL storico ⇒ verdetto identico al pre-refactoring;
- `TestFailureRuleNamesUnique`.

```bash
cd refactored
go test ./internal/capabilities/scripts/jobs -count=1
go run ./cmd/archcheck --root . | jq '.violations[] | select(.file|test("failure_class"))'
```

## Criteri di chiusura

- [ ] `classifyRunFailure` CC ≤ 10.
- [ ] Ogni regola ha un `Name` unico e un test che la copre.
- [ ] Corpus storico classificato identico (golden).
- [ ] Nessun cambiamento osservabile di comportamento (stessi casi ⇒ stesse classi).

## Non fare

- Non cambiare l'ordine o il significato di alcuna regola durante lo spostamento.
- Non introdurre un DSL/parser YAML: la tabella è Go, leggibile e testabile.
- Non rendere `FailureUnknown` non-retryable: la default resta retryable per contratto.


## Esito — 2026-12-24

- `failure_class.go` è ora documentazione di package; la decisione vive in
  `failure_class_rules.go` (`failureRules`, `ruleMatches`) con `Or: true` per le regole che
  storicamente usavano `||` tra codice e ancore testuali.
- `classifyRunFailure` è un ciclo di ~10 righe.
- Test: `TestFailureRulesTable` (27 casi con nome della regola attesa), `TestFailureRuleNamesUnique`,
  più la suite storica `TestClassifyRunFailure_MeasuredMessages` invariata e verde.
