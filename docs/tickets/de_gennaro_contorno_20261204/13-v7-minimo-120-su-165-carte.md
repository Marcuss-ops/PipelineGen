# Scena documentaria appena sotto il floor di 120 parole (secondo video)

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796386308701255933_1091b85b`  
**Payload:** `v7 carte, approfondimento 07-1 (segmento 27)`

## Errore

Il job è fallito dopo 27 scene per un segmento target 165/minimo 120; log mostrano output ricorrenti intorno a 115–119 parole.

## Causa osservata

Floor locale eccessivamente stretto per la variabilità osservata.

## Azione

Abbassare il minimo locale a 110 e mantenere la soglia aggregata del copione a 5.000 parole.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
