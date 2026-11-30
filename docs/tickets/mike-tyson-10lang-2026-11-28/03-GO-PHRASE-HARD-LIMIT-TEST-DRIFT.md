# Go gate: phrase hard-limit test disagrees with policy

**Stato:** OPEN  
**Priorità:** P1  
**Rilevato:** 2026-11-30, build pulito `PipelineGen@b87fb036d`

## Evidenza

La suite `go test ./internal/capabilities/scripts` fallisce in
`TestEditorialDensityClampsThePhraseCapToTheHardLimit`:

```text
phrase cap = 150, want the certified hard limit 50
```

Il runtime dichiara `MaxPhraseOverlaysHardLimit = 150`, mentre il test continua
a certificare `50`. I payload Tyson long-v2 chiedono fino a 120 frasi, quindi il
contratto del limite deve essere deciso e reso coerente prima del rollout.

## Risultato richiesto

- Definire il limite massimo supportato dal contratto attuale.
- Allineare costante, test, documentazione e payload al valore scelto.
- Ottenere PASS da `go test ./internal/capabilities/scripts -run TestEditorialDensityClampsThePhraseCapToTheHardLimit -count=1`.

## Impatto

La suite Go del package `scripts` resta rossa e il valore massimo ammesso per le
frasi non ha una certificazione coerente.
