# Compilation arresto v2d: superato il limite di segmenti

**Status:** SUPERSEDED — cap di 50 segmenti compensato nei payload consegnati; vincolo documentato nei ticket 38/52.
**Priority:** P1
**Area:** Script generation / validazione payload
**Observed:** 2026-12-04
**Payload:** `contorno-compilation-arresto-1989-v2d-20261204.generate.json`

## Errore

Il controllo locale `payloadlint` ha rifiutato il payload prima dell’invio: 52 segmenti, oltre il limite di 50 (`TOO_MANY_SEGMENTS`). Nessun job è stato lanciato.

## Causa e correzione

Il montaggio contiene 20 coppie narrazione/clip e 12 segmenti di epilogo. Nel v2e l’epilogo è riorganizzato in 10 paragrafi da circa 180 parole, fondendo due coppie di temi affini. Il totale resta 2.300 parole obiettivo e 50 segmenti; l’epilogo rimane lungo.

## Esito

Errore intercettato prima della submission. Il job carte resta in attesa della conclusione del video arresto.
