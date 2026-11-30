# Go gate: phrase hard-limit test disagrees with policy

**Stato:** CLOSED
**Priorità:** P1
**Rilevato:** 2026-11-30, build pulito `PipelineGen@b87fb036d`

## Evidenza

La suite `go test ./internal/capabilities/scripts` fallisce in
`TestEditorialDensityClampsThePhraseCapToTheHardLimit`:

```text
phrase cap = 150, want the certified hard limit 50
```

Il runtime dichiara `MaxPhraseOverlaysHardLimit = 150`, mentre il test continua
a certificare `50`. Il contratto runtime è già stato alzato a 150; anche
`TestCompileResultOverlayPlanBudgetEchoesCallerCeiling` confronta il testo
legacy `requested 50`. Entrambi i test devono usare
`capabilityoverlay.MaxPhraseOverlaysHardLimit` (e `fmt.Sprintf` per il messaggio)
per evitare un nuovo disallineamento quando cambia il limite. I payload Tyson
long-v2 chiedono fino a 120 frasi.

## Risultato richiesto

- Aggiornare entrambi i test per leggere la costante runtime e comporre
  dinamicamente il messaggio atteso.
- Ottenere PASS dai test `TestEditorialDensityClampsThePhraseCapToTheHardLimit`
  e `TestCompileResultOverlayPlanBudgetEchoesCallerCeiling`.

## Impatto

La suite Go del package `scripts` resta rossa e il valore massimo ammesso per le
frasi non ha una certificazione coerente.
