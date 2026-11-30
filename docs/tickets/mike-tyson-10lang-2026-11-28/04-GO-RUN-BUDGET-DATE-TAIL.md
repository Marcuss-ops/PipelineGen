# Go gate: la data finale perde il tail richiesto dal piano

**Stato:** CLOSED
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

Una causa più precisa è emersa nella regola di reanchor in
`overlayplan/phrase_plan_reanchor.go`: una `METRIC_STAT_CARD` può tagliare una
`TIMELINE_DATE_CARD` a 600 ms di distanza, anche quando questo porta la data
sotto il floor leggibile; metriche a meno di 600 ms vengono invece saltate e
possono restare sovrapposte. Il fixture mette `25%` a 400 ms e `$2 million` a
600 ms dall'inizio della data, riproducendo entrambi i rami.

## Risultato richiesto

- Preservare il floor leggibile della data e rimuovere o sequenziare le metriche
  che si sovrappongono senza poter essere collocate dopo la data.
- Conservare il tail attraverso budget, compiler e sealing, oppure aggiornare il
  contratto solo se l'aspettativa di 6.900 ms è dimostrabilmente errata.
- Aggiungere una regressione sul piano finale, non solo sul passaggio isolato.
- Ottenere PASS dal test isolato e dalla suite del package `scripts`.

## Correzione e verifica

Le metriche che collidevano con una data vengono serializzate dopo il suo
intervallo, mantenendo durata e ordine. Il test runner ora certifica
`March 5, 2026` fino a 6.900 ms, `25%` da 6.900 a 7.000 ms e `$2 million` da
7.000 a 7.200 ms. PASS sul test isolato e su
`go test ./internal/capabilities/scripts -count=1`.

## Impatto

La suite Go del package `scripts` resta rossa e una data editoriale può essere
troncata sotto la durata leggibile certificata.
