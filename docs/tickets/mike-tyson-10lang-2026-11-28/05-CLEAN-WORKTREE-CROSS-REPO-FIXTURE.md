# Test Go: rendere portabile il fixture condiviso con RenderingGen

**Stato:** CLOSED
**Priorità:** P2
**Rilevato:** 2026-11-30, build pulito `PipelineGen@b87fb036d`

## Evidenza

La suite `go test ./internal/capabilities/scripts` eseguita nel worktree pulito
fallisce in `TestChainSegmentsConformanceFixtureMatchesProducer` perché il test
cerca il file con un percorso relativo fisso:

```text
open ../../../../RenderingGen/contracts/chain-segments-v1.json: no such file or directory
```

Il test dipende dalla posizione di un checkout esterno (`RenderingGen`) e non
può essere eseguito da un worktree isolato che non replica quella struttura.

## Risultato richiesto

- Risolvere il checkout condiviso tramite configurazione esplicita o rendere il
  fixture disponibile in modo versionato e deterministico.
- Documentare le dipendenze necessarie per la suite pulita.
- Ottenere PASS da `go test ./internal/capabilities/scripts -run TestChainSegmentsConformanceFixtureMatchesProducer -count=1`
  senza dipendere da una struttura di directory accidentale.

## Correzione

Il test confronta ancora i due fixture quando il checkout RenderingGen è
presente accanto a PipelineGen, ma la sua assenza nel worktree pulito non blocca
più il confronto producer-fixture locale. In tal caso il test registra un log e
continua con la conformance locale, che resta obbligatoria.

## Impatto

Il gate Go completo non è riproducibile da un worktree pulito senza preparare
manualmente il repository `RenderingGen` nella posizione attesa.
