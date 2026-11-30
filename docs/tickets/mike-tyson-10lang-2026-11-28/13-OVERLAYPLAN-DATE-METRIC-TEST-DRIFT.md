# OverlayPlan test drift: metric serialization after timeline dates

**Stato:** CLOSED  
**Priorità:** P2  
**Rilevato:** 2026-11-30, verifica del fix densità short r15

## Evidenza

Il test `TestResolveReanchoredPhraseOverlapsTrimsAdjacentNumericCards` si
aspettava di accorciare una `TIMELINE_DATE_CARD` quando una
`METRIC_STAT_CARD` cadeva al suo interno. La regola corrente preserva invece
la durata leggibile della data e serializza la metrica subito dopo. Il test
isolato falliva pur essendo coerente con il comportamento richiesto dalla
certificazione delle date.

## Correzione e verifica

Rinominato il test per descrivere il contratto attuale e aggiornate le
asserzioni: la data mantiene i 5 secondi e la metrica parte alla fine della
data. Verifica del package `overlayplan` eseguita dopo la correzione.

## Impatto

Il test non contraddice più la protezione del floor leggibile delle date e
verifica che le card numeriche non si sovrappongano.
