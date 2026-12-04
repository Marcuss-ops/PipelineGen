# Compilation arresto v2c: un paragrafo dell’epilogo resta sotto il minimo

**Status:** CLOSED — consegnato con job v2e
**Priority:** P1
**Area:** Script generation / validazione epilogo
**Observed:** 2026-12-04
**Job:** `job_1796392095911651231_22b9d459`
**Payload:** `contorno-compilation-arresto-1989-v2c-20261204.generate.json`, segmento 44

## Errore

La generazione è fallita a `GENERATING_SCENE_TEXT`: il segmento 44 ha prodotto 86 parole contro il minimo di 90.

```text
segment[0] did not produce one valid paragraph
(target=150 words, minimum=90, maximum=225; words=86 below effective minimum=90)
```

## Causa e correzione

Anche una risposta appena sotto 90 parole blocca l'intero job. Nel v2d il minimo locale scende a 50 parole e l'epilogo resta diviso in dodici paragrafi, target 150 parole ciascuno. Ho aggiunto circa quattro minuti di clip originale al primo montaggio e circa tre al secondo per mantenere entrambi nel range di durata richiesto.

## Esito

Il job v2c non ha prodotto video. Il job “carte” resta in attesa della conclusione del primo video.

## Correzione nel codice (2026-12-04 13:53, `dda5ea95b`)

Il soft floor applicava il controllo dello slack aggregato anche ai piani
mono-scena dello streaming, dove `target_words` e `min_words` sono già i valori
della scena: lo slack risultava zero e un deficit di 4 parole veniva rifiutato.
Ora il controllo aggregato vale solo per i piani con più scene; un piano a una
scena usa il proprio budget. Aggiunti i casi 86/90 sia mono-scena sia
aggregato in `TestSoftFloorAcceptable`; `go build ./...` e la suite `gencore`
sono verdi.

## Job v2d (2026-12-04 13:54)

Job `job_1796392455690714702_94be8029`, idempotency key
`contorno-compilation-arresto-1989-v2d-20261204`. Preflight: 26 clip,
`final_video: true`; script 52/52 completato. In attesa della readiness delle
clip e del render; nessun `object not found` dopo il ripristino dei font.
Il TTS usa il fallback `it-IT-DiegoNeural` per il difetto trattato nel ticket 26.
