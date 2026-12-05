# Compilation arresto v2: epilogo sotto il minimo di parole

**Status:** SUPERSEDED — consegnato con job v2e; politica del minimo consolidata nei ticket 48/51.
**Priority:** P1
**Area:** Script generation / validazione epilogo
**Observed:** 2026-12-04
**Job:** `job_1796391564761242825_c104dcfd`
**Payload:** `contorno-compilation-arresto-1989-v2-20261204.generate.json`, segmento 38 (prima parte dell’epilogo)

## Errore

La generazione si è fermata a `GENERATING_SCENE_TEXT` dopo 39 segmenti. Il segmento dell’epilogo ha prodotto 332 parole, sotto il minimo di 400:

```text
segment[0] did not produce one valid paragraph
(target=425 words, minimum=400, maximum=500; words=332 below effective minimum=400)
```

## Azione

Nel payload v2b mantenere sei parti consecutive, portare ogni parte a target 250, minimo 175 e massimo 350 parole, e impostare il minimo totale a 1.600 parole. Il montaggio resta una compilation con clip originali, raccordi da 15–35 parole, sottotitoli burn-in con stroke nero e grid.

## Esito

Il job v2 non ha prodotto video. Il secondo job non è stato inviato; attende la conclusione del primo rerun.
