# Compilation arresto v2b: segmento 40 dell’epilogo sotto il minimo

**Status:** CLOSED — consegnato con job v2e
**Priority:** P1
**Area:** Script generation / validazione epilogo
**Observed:** 2026-12-04
**Job:** `job_1796391794104846730_20de698b`
**Payload:** `contorno-compilation-arresto-1989-v2b-20261204.generate.json`, segmento 40

## Errore

Il job è fallito a `GENERATING_SCENE_TEXT`: il segmento ha prodotto 140 parole contro il minimo richiesto di 175.

```text
segment[0] did not produce one valid paragraph
(target=250 words, minimum=175, maximum=350; words=140 below effective minimum=175)
```

## Causa e correzione

Il modello non raggiunge con regolarità budget alti per singolo paragrafo. Il payload v2c mantiene l’epilogo lungo ma lo divide in dodici paragrafi da 150 parole, con minimo 90 e massimo 225; il totale pianificato è 1.800 parole.

## Esito

Il job v2b non ha prodotto video. Il formato è stato corretto nei payload successivi e il video finale è stato consegnato dal job v2e.

## Consegna (2026-12-04 14:23)

Job `job_1796393655777275235_69f7167a`, file Drive
[`1-3x2a5qctIdRKG9jJAznQQF8XfDNog75`](https://drive.google.com/file/d/1-3x2a5qctIdRKG9jJAznQQF8XfDNog75/view?usp=drivesdk).
Durata 2.105,292 s, 728.242.069 byte, SHA-256
`783486e6e451b0928ae29379a448bfd0c76d49711e144579027a2b2ee75b0843`.
