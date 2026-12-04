# Compilation arresto v2d: finestra audio oltre la durata della clip

**Status:** FIXED — consegnato con job v2e
**Priority:** P1
**Area:** Clip rendering / original audio duration
**Observed:** 2026-12-04
**Job:** `job_1796392455690714702_94be8029`
**Clip:** `yt_LBvbbmm1aKI_519_625_v1`

## Errore

Il job ha completato script e voiceover, poi è fallito in `COMPILING_AUDIO`: la finestra richiesta era `[0,106000]` ms, mentre l’audio originale dura 105989 ms. Lo scarto di 11 ms ha invalidato la clip 19.

## Causa e correzione

Il segmento usava la durata canonica arrotondata di 106 secondi, più lunga di 11 ms rispetto alla traccia audio misurata. Nel payload v2e il segmento originale conserva la stessa clip e audio, con `duration_ms: 105989` per rispettare il limite fisico.

## Esito

La correzione `duration_ms: 105989` è stata applicata nel payload v2e. Il job
`job_1796393655777275235_69f7167a` ha superato `COMPILING_AUDIO`, completato i
46 render e pubblicato il video finale su Drive:
[`1-3x2a5qctIdRKG9jJAznQQF8XfDNog75`](https://drive.google.com/file/d/1-3x2a5qctIdRKG9jJAznQQF8XfDNog75/view?usp=drivesdk).
