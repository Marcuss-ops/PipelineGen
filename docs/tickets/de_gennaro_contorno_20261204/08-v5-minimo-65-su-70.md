# Validazione sotto il minimo del segmento iniziale

**Status:** OPEN (mitigazione v8 in verifica)  
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796386097736414496_19c1eae6`  
**Payload:** `v5 arresto, contesto 02`

## Errore

Il generatore ha prodotto meno delle 65 parole minime nella scena clip-backed.

## Causa osservata

Il testo di scena è stato generato, ma resta troppo corto per il limite dichiarato.

## Azione

Usare floor più basso e distribuire il totale parole su scene lunghe.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
