# r15: strict gate policy is configurable only in the server environment

**Stato:** CLOSED (2026-12-10) — implementato e coperto da test; vedi §Chiusura
**Priorità:** P0
**Rilevato:** 2026-11-30, job short EN r15

## Evidenza

Il submit è stato avviato con `PIPELINEGEN_EDITORIAL_GATE_POLICY=strict`, ma
quella variabile era impostata nel processo client. PipelineGen legge la policy
con `os.Getenv` nel processo server; la unit systemd non ha né
`PIPELINEGEN_EDITORIAL_GATE_POLICY` né `VELOX_EDITORIAL_GATE_POLICY`, quindi il
server ha usato il default `warn`.

Il job short EN `job_1796030788102117417_930db3f4` è arrivato a `SUCCEEDED` e
Drive `published` anche se le scene avevano 7, 7 e 8 momenti effettivi. Il
report editoriale non era presente nel risultato pubblicato.

## Risultato richiesto

- Permettere al payload di certificazione di selezionare `strict` per il
  proprio run, con validazione dei soli valori supportati.
- Mantenere la policy server come default quando il payload omette il campo.
- Aggiungere un test che prova che una richiesta `strict` fallisce prima del
  render se un criterio non passa.
- Confermare che la risposta del job esponga `editorial-gate.v1` con
  `policy=strict`.

## Impatto

Un run inviato dal client non può oggi imporre il gate strict. La pubblicazione
di un job `SUCCEEDED` non dimostra quindi che il gate strict sia stato applicato.

## Chiusura (2026-12-10)

Il criterio è soddisfatto in `HEAD`:

- **Selezione per run**: `editorial_gate_policy` è un campo del payload
  (`internal/kernel/script/generation_envelope.go:300`,
  `internal/capabilities/scripts/contract/model.go:121`) e viene propagato a
  `EditorialGatePolicy` (`builder.go:540`,
  `runner_overlay_plan_branch.go:212`, `finaljob/overlay_canvas.go:38`).
- **Default server quando il payload tace**: `editorialGatePolicy`
  (`overlayplan/freeze.go:198-232`) legge `PIPELINEGEN_EDITORIAL_GATE_POLICY` /
  `VELOX_EDITORIAL_GATE_POLICY` e ricade su `warn`.
- **Validazione dei valori**: `strict`, `warn`, `repair_then_warn`; un valore
  invalido fallisce chiuso come `strict`, non viene ignorato.
- **Report nella risposta del job**: `result.EditorialQualityGate` è popolato
  (`freeze.go:135`), esposto come `editorial_quality_gate`
  (`contract/model_result.go:176`) con `SchemaVersion = editorial-gate.v1`
  (`editorialgate/editorial_gate.go:32`) e `Policy` dal selettore sopra.
- **Test**: `go test ./internal/capabilities/scripts/overlayplan/ -run
  TestEditorialGatePolicyJobOverrideAndServerFallback -count=1` → `ok`;
  `go test ./internal/capabilities/scripts/editorialgate/ -count=1` → `ok`.

Con questo, il commento dell'indice ("CLOSED") e la scheda sono allineati.
