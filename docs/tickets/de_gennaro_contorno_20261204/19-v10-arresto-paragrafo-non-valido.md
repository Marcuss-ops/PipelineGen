# V10 arresto: segmento 15 non supera la validazione del testo

**Status:** SUPERSEDED — validazione del paragrafo indurita; v2e e trilogia consegnati.
**Priority:** P1
**Area:** Script generation / validazione segmenti
**Observed:** 2026-12-04
**Job:** `job_1796388607197395177_97268b00`
**Payload:** `contorno-arresto-1989-v10.generate.json`
**Scena:** segmento 15 di 50, target 165 parole, minimo 110

## Errore

Il job si è fermato a `GENERATING_SCENE_TEXT` dopo circa 2m13s. Il validatore ha esaurito i tentativi per la scena 15:

```text
segment 15 generate failed: ... segment[0] did not produce one valid paragraph
(target=165 words, minimum=110, requested_minimum=110, maximum=195)
```

## Causa osservata

Il testo prodotto nei tentativi non ha soddisfatto i vincoli di validazione della scena. Il job log non espone i motivi puntuali dei candidati rifiutati, quindi non è possibile attribuire il fallimento con certezza al conteggio parole o alla forma del paragrafo.

## Azione

Ridurre nel prossimo payload il target delle scene lunghe da 165 a 150 parole e il minimo da 110 a 100, mantenendo il minimo complessivo a 5.000 parole. Il target aggregato resta nel range per circa 35–50 minuti al rate TTS scelto.

## Correzione nel codice (2026-12-04 13:00)

- `defaultMaxSegmentRegeneration` portato a 3 tentativi (prima 2).
- Aggiunto il **soft floor** per i soli modelli Gemma e2b/e4b: dopo i 3
  tentativi un segmento entro il -10% del `min_words` viene accettato se il
  piano ha margine aggregato sufficiente (il deficit deve stare dentro
  `(target_words - min_words) / numero_segmenti`). `max_words` e tutti gli
  altri gate restano hard.
- L'errore finale ora include i motivi di validazione dei candidati rifiutati.
- Test: `TestSoftFloorAcceptable` e suite `gencore` verdi; `go build ./...`
  verde.

## Payload v11

Il v11 arresto usa 150/100/180 per le scene lunghe (target aggregato 6.600,
minimo 5.000) ed è in esecuzione. Il v11 carte è pronto con lo stesso budget.

## Esito

Nessun video finale prodotto dal job v10. Il v11 arresto è in esecuzione.
