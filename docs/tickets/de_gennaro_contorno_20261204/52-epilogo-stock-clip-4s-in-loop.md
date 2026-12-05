# Epilogo stock: clip da 4 secondi ripetuto per 33–46 secondi dentro ogni parte

**Status:** ACCEPTED — 18 clip diversi e indicizzati; loop interno noto, prossimo video con clip da 30–60 s
**Priority:** P2 (qualità visiva)
**Area:** Final job / stock epilogue / binding
**Observed:** 2026-12-04
**Job:** `job_1796416392025426393_5e7290f1`
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`
**Video:** [1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view)

## Evidenza

Le 18 scene epilogo hanno durate da **33.240 a 46.128 ms**. Tutti e 18 gli
asset stock selezionati hanno `duration_ms: 4000`:

- 5 da `yt_pR91fQFxIy8` (Maxiprocesso V);
- 4 da `yt_Qjvt-waE_go` (interrogatorio);
- 4 da `yt_hgLYUlIUM8Y` (trasferimento);
- 5 da `yt_h3DQGJ1AfR0` (intervista, finestre a 0/10/20/30/40 minuti).

Il renderer ripete il clip da 4 secondi **8–11 volte** dentro la stessa parte
per coprire la durata. La consegna non usa più un unico clip per tutte le 18
parti (ticket 50), ma ogni parte è ancora un loop di un solo clip.

## Impatto

- La richiesta «non solo 1 clip in loop, abbiamo la cartella stock» è
  soddisfatta a livello di **varietà tra le parti**: 18 clip diverse.
- Non è soddisfatta a livello di **montaggio dentro la parte**: ogni parte è
  un loop di 4 secondi. Il risultato visivo resta ripetitivo per 33–46 secondi
  per parte.

## Causa

- Lo schema `stock_bindings` lega **un asset per scena**; la scena epilogo è
  lunga 33–46 s e il clip è corto.
- Il cap di 50 segmenti impedisce di spezzare ogni parte in più sotto-scene
  senza togliere clip dal corpo.
- La cartella contiene 492 entry, ma la selezione ha privilegiato clip da 4 s
  (le uniche usate negli esperimenti precedenti).

## Opzioni

1. **Clip stock più lunghi** (30–60 s) dalla stessa cartella: nessuna modifica
   di schema, nessun loop (o molti meno repeat). È la soluzione più semplice;
   richiede un audit delle durate nella cartella.
2. **Montaggio multi-clip per scena**: estendere il binding a una lista di
   asset con cut point (es. 3–4 clip da 10 s per parte). Richiede modifiche a
   schema, preflight e renderer.
3. **Pool con shuffle dentro la scena**: riusare `stock_pool_slot` con
   selezione index-only, ma solo dopo il fix del resolver (ticket 50/54).
4. **Lasciare la consegna attuale**: 18 clip diversi, loop interno; va
   documentato come limite noto.

## Raccomandazione

Per il prossimo video, scegliere clip stock da 30–60 s indicizzate (opzione 1).
Se la cartella non ne ha abbastanza, implementare l'opzione 2. Non
reintrodurre il pool shuffle della cartella finché il resolver non filtra i
file non indicizzati.

## Chiusura — 2026-12-05

La consegna resta **ACCETTATA**: le 18 parti usano 18 clip diversi e
indicizzati (nessun clip condiviso, nessun pool shuffle), e il loop interno da
4 s è un limite visivo noto, non un errore di validazione. La durata 36:02 è
dentro la forbice.

Per il prossimo montaggio si adotta l'opzione 1 (nessuna modifica di schema):

- scegliere dalla cartella De Gennaro clip indicizzate da **30–60 s** e
  aggiornare `stock-meta.json` con `start_ms`/`end_ms` coerenti;
- ogni parte lunga 33–46 s viene così coperta da una o due finestre, non da
  8–11 ripetizioni.

L'opzione 2 (montaggio multi-clip per scena) non è stata implementata lato
Producer: il piano remoto sa già emettere più placement per scena, ma la
selezione di più asset per un singolo `stock_binding` è pianificazione stock e
appartiene al Master (vedi `TestFinalJobProducerDoesNotOwnStockPlanning`). Va
progettata insieme al resolver del pool (ticket 50/54), non nel payload.
