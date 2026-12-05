# Uscita da 500 parole non valida

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796385108132419747_aef57f48`  
**Payload:** `v2b, segmento 41`

## Errore

L’outro da 500 parole non ha restituito un paragrafo valido.

## Causa osservata

Il segmento eccede la lunghezza che il modello ha dimostrato di sostenere.

## Azione

Ridurre i segmenti lunghi e distribuire il contenuto su più scene.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
