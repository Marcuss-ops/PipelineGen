# Minimo rigido 65 parole su target 70 (secondo video)

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796385927365465018_7ff8950a`  
**Payload:** `v4 carte, contesto 01`

## Errore

Il primo segmento è fallito con target 70, minimo 65; il job non è arrivato al render.

## Causa osservata

Output sotto il minimo hard nella scena iniziale.

## Azione

Stessa correzione del ticket 06: budget più robusto e target totale calibrato.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
