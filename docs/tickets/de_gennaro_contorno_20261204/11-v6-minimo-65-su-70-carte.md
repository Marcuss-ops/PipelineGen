# Minimo rigido sul testo clip-backed (secondo video)

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796386242033555473_bc6df3f6`  
**Payload:** `v6 carte, contesto 03`

## Errore

La scena iniziale è fallita con target 70/minimo 65.

## Causa osservata

Generatore variabile, output troppo corto per il floor impostato.

## Azione

Allargare min_words e mantenere il target complessivo.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
