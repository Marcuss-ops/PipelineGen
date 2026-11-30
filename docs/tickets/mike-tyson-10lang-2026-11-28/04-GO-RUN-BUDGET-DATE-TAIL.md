# Go gate: la data finale perde il tail richiesto dal piano

**Stato:** OPEN  
**Priorità:** P1  
**Rilevato:** 2026-11-30, build pulito `PipelineGen@b87fb036d`

## Evidenza

La suite `go test ./internal/capabilities/scripts` fallisce in
`TestRunner_OverlayPlanAppliesRunLevelEditorialBudget`:

```text
"2500" is not greater than or equal to "6900"
the final grounded date retains its five-second display tail
```

La data finale del piano sigillato dura 2.500 ms invece dei 6.900 ms minimi
attesi dal test. Il problema si riproduce isolando il test:

```sh
go test ./internal/capabilities/scripts -run TestRunner_OverlayPlanAppliesRunLevelEditorialBudget -count=1
```

## Risultato richiesto

- Conservare il tail leggibile della data finale attraverso budget, compiler e
  sealing, oppure aggiornare il contratto solo se l'aspettativa di 6.900 ms è
  dimostrabilmente errata.
- Aggiungere una regressione sul piano finale, non solo sul passaggio isolato.
- Ottenere PASS dal test isolato e dalla suite del package `scripts`.

## Impatto

La suite Go del package `scripts` resta rossa e una data editoriale può essere
troncata sotto la durata leggibile certificata.
