# Uscita da 250 parole non valida

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796385385417337017_4b57ea95`  
**Payload:** `v2d, segmento 31`

## Errore

La coda documentaria da 250 parole non ha superato la validazione di paragrafo.

## Causa osservata

Anche 250 parole per una scena di coda sono risultate instabili con questo modello.

## Azione

Passare a topic più brevi e limiti hard coerenti con i risultati osservati.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
