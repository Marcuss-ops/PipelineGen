# Minimo rigido sul testo clip-backed

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796386233807062213_7d753e5c`  
**Payload:** `v6 arresto, contesto 02`

## Errore

La scena ha prodotto meno di 65 parole nonostante il target 70; ripetuti tentativi non hanno raggiunto il minimo.

## Causa osservata

La correzione del budget globale non basta se il minimo locale resta rigido.

## Azione

Allargare min_words e conservare il vincolo complessivo di durata.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
