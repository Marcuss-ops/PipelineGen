# Validazione sotto il minimo del segmento iniziale (secondo video)

**Status:** SUPERSEDED — superato dalle consegne v2e/v2h e dalla trilogia; politica word-budget consolidata nei ticket 48/51.
**Priority:** P2  
**Area:** Script generation / word-budget validation  
**Observed:** 2026-12-04  
**Job:** `job_1796386102635521334_e763a99b`  
**Payload:** `v5 carte, contesto 03`

## Errore

Il segmento iniziale non ha raggiunto 65 parole e ha fermato il job.

## Causa osservata

Variabilità del modello su scene brevi con clip associata.

## Azione

Usare floor più basso e budget totale più ampio.

## Esito

Il job non ha prodotto un video finale. La mitigazione è stata inserita nei payload successivi; i job v8 saranno controllati separatamente.
