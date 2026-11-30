# r15: strict gate policy is configurable only in the server environment

**Stato:** OPEN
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
