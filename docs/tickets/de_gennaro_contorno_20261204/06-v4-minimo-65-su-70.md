# Minimo rigido 65 parole su target 70

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796385920631004350_20e8db2c`  
**Payload:** `v4 arresto, contesto 02`

## Errore

Il modello produceva circa 48–66 parole; le scene con target 70 e minimo 65 venivano rifiutate.

## Causa osservata

Il limite minimo lasciava troppo poco margine alla variabilità del generatore.

## Azione

Allargare il margine minimo e impostare target più alto per raggiungere la durata aggregata.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
