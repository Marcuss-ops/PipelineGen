# Uscita da 350 parole non supera il controllo di paragrafo

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796384815164690913_e17c79ee`  
**Payload:** `v1, segmento 40`

## Errore

La generazione dell’outro da 350 parole non ha prodotto un paragrafo valido.

## Causa osservata

Il budget troppo lungo e il formato a paragrafo unico non sono stati rispettati dal generatore.

## Azione

Sostituire la coda lunga con più scene brevi e controllare i limiti per scena prima del submit.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
