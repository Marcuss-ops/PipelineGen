# Compilation carte v2e: finestra audio oltre la durata per la clip 13

**Status:** RESOLVED — asset sostituito in v2g/v2h
**Priority:** P1
**Area:** Clip rendering / original audio duration
**Observed:** 2026-12-04T14:53Z
**Job:** `job_1796395466480460823_bf0f301d`
**Payload:** `contorno-compilation-carte-de-gennaro-v2e-20261204.generate.json`

## Errore

Il job ha completato script, voiceover e i 38 render, poi è fallito in
`COMPILING_AUDIO`:

```text
prepare original clip audio failed:
scene clip-originale-13 clip yt_1qjQUuvJAYE_518_624_v1
fixed playback validation failed:
source window [0,106000]ms exceeds original audio duration 105549ms
```

Lo scarto è di 451 ms, molto più degli 11 ms del caso arresto (ticket 28).

## Causa

Il payload v2e non imposta `duration_ms` sul segmento `clip-originale-13`;
il motore usa la durata canonica arrotondata di 106 s, mentre la traccia audio
reale dura 105.549 s. La validazione della finestra fissa rifiuta la clip e
blocca l’intera compilation.

## Correzione

Nel payload v2f:

- impostare `duration_ms: 105549` sul segmento `clip-originale-13`;
- verificare allo stesso modo ogni clip con finestra a 106 s;
- a livello di codice, valutare un clamp con tolleranza per gli arrotondamenti
  di container, senza mascherare scarti grandi.

## Correzione applicata (2026-12-04 14:54)

Il payload
`contorno-compilation-carte-de-gennaro-v2f-20261204.generate.json` imposta
`duration_ms: 105549` sul segmento `clip-originale-13`; il job
`job_1796396080808814768_39300fee` è in esecuzione. Al momento del controllo:
script 29/44, nessun errore.

## Esito

Il job v2f ha superato `COMPILING_AUDIO` con `duration_ms: 105549`, ma è
fallito in `PUBLISHING_DOCUMENTS`: la clip localizzata dura 105541 ms e il
final job la confronta con la finestra fissa da 106000 ms (ticket 33). Il video
“carte” non è stato pubblicato; il video “arresto” resta consegnato.

## Esito finale (2026-12-04 15:25)

La clip `yt_1qjQUuvJAYE_518_624_v1` è stata sostituita con `yt_4IpB8dN6p9Y_13_25_v1`, già attiva e processata. Il v2h ha completato compilazione e pubblicazione senza trim: `job_1796397244239700472_0b90bfa2`.
