# «Saviano reagisce ai nuovi video di Contorno che uccide De Gennaro»: reazione e omicidio non supportati

**Status:** ACCEPTED — titolo editoriale mantenuto, nessuna reazione o omicidio inventati; variante allineata pronta per la pubblicazione
**Priority:** P1 (accuratezza editoriale)
**Area:** Titolo / source_text / epilogo
**Observed:** 2026-12-04
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`

## Problema

Il titolo richiesto è «Saviano Reagisce ai Nuovi Video di Contorno che Uccide De
Gennaro». Nessuna delle due affermazioni è supportata dal materiale:

1. **Non esiste un video di Contorno che uccide De Gennaro.** I «nuovi video»
   del caso sono intercettazioni ambientali, verbali, documenti e servizi
   giornalistici. Contorno fu arrestato nel 1989 a San Nicola l'Arena per un
   covo armato, non per l'omicidio di De Gennaro. La stessa precisazione è già
   nel ticket 36.
2. **Non risulta una reazione registrata di Saviano ai nuovi video.** Il
   materiale disponibile è un approfondimento di Saviano sul caso De Gennaro
   (`yt_xZBdMoRjtKs`, 17 clip: 12 lunghe e 5 hook brevi), che analizza il ruolo
   di De Gennaro, Contorno, le carte, le intercettazioni e il contesto
   istituzionale. Non è una reazione a un video di un omicidio.

## Decisione editoriale

Il payload usa le 12 analisi di Saviano e 4 clip d'archivio su Contorno/De
Gennaro come corpo, con una micro-descrizione parlata dopo ogni clip. Il
`style` e il `source_text` vietano di inventare una reazione o un omicidio; gli
epiloghi 1/18, 2/18, 15/18 e 16/18 spiegano che il titolo è una formula
editoriale e che Saviano è un giornalista, non un inquirente.

## Epilogo e cartella stock

L'epilogo usa 18 binding concreti a 18 clip **diverse e indicizzate** da 4
secondi della cartella De Gennaro `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`: 5 da
`yt_pR91fQFxIy8`, 4 da `yt_Qjvt-waE_go`, 4 da `yt_hgLYUlIUM8Y`, 5 da
`yt_h3DQGJ1AfR0`. Ogni parte ha un clip diverso; il clip da 4 secondi viene
ripetuto all'interno della parte (33–46 s), quindi non è ancora un montaggio
multi-clip: vedi ticket 52. Non si usa più `stock_pool_slot` né
`selection: shuffle` (ticket 50). La scena resta caption-free per contratto:
i sottotitoli burn-in coprono intro e clip, non le scene stock.

Il target dell'epilogo è 150 parole per parte, ma il job ha prodotto 83–109
parole (media 94,3; totale 1.697): vedi ticket 51. La durata finale 36:02
resta nella forbice 35–50 minuti.

## Titolo allineato per la pubblicazione

`Saviano e il caso De Gennaro: le carte, i video e le domande aperte`

Il video consegnato (`job_1796416392025426393_5e7290f1`, 36:02) mantiene il
titolo richiesto e non afferma né una reazione registrata né un video
dell'omicidio. La variante chiude il rischio editoriale senza toccare il corpo
del montaggio: è sufficiente usarla nei metadati YouTube. Nessuna azione di
codice su questo ticket.

## Rischio residuo

Il titolo promette un contenuto che il materiale non contiene. Un utente che si
ferma al titolo può fraintendere. La variante minima, se l'operatore vuole
allineare titolo e contenuto, è «Saviano e il caso De Gennaro: le carte, i
video e le domande aperte».

## Problemi residui

- Epilogo sotto il target di 150 parole: ticket 51.
- Clip stock da 4 s ripetuto dentro ogni parte: ticket 52.
- Meta-commentary/eco delle istruzioni del `source_text`: ticket 53.
- Fallimento del pool stock solo in `PUBLISHING_DOCUMENTS`: ticket 54.

## Verifica

- `go run ./cmd/payloadlint -mode=compilation ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204`
  → `ok` (1 envelope, 2 warning accettati: `CONCURRENCY_PIN_BELOW_DEFAULT`,
  `TARGET_WORDS_WIDE`).
- `POST /api/script/preflight` → `ok:true`, `verified:true`, `items:1`,
  `clips:22`, `delivery_mode:final_video`, `effective_tts_rate:-5%`; warning
  stock/caption-free atteso.
- Job finale: `job_1796416392025426393_5e7290f1`, SUCCEEDED, **36:02**,
  [Drive](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view).
  Il primo giro `job_1796415375126587576_d1e0a41e` è fallito in
  `PUBLISHING_DOCUMENTS` sul pool stock (ticket 50).
