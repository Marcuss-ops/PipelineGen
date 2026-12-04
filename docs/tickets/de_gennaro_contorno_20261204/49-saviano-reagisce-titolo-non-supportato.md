# «Saviano reagisce ai nuovi video di Contorno che uccide De Gennaro»: reazione e omicidio non supportati

**Status:** OPEN — titolo editoriale mantenuto, nessuna reazione o omicidio inventati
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

L'epilogo non usa più un solo clip in loop. Le 18 parti sono legate
singolarmente alla cartella stock De Gennaro
`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` (131 clip da 4 secondi) con 18 binding
`stock_pool_slot: true`. Il final job costruisce `stock_pool` con
`selection: shuffle`, quindi il Master seleziona clip diversi dalla cartella per
le varie parti invece di ripetere un unico spezzone. La scena resta
caption-free per contratto: i sottotitoli burn-in coprono intro e clip, non le
scene stock.

## Rischio residuo

Il titolo promette un contenuto che il materiale non contiene. Un utente che si
ferma al titolo può fraintendere. La variante minima, se l'operatore vuole
allineare titolo e contenuto, è «Saviano e il caso De Gennaro: le carte, i
video e le domande aperte».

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
