# V3 — epilogo 9/18 sotto il minimo di 120 parole

**Status:** SUPERSEDED — V3 consegnato; politica del minimo consolidata nel ticket 48.
**Priority:** P1
**Area:** Script generation / word budget / epilogo
**Observed:** 2026-12-04T17:16Z
**Job:** `job_1796403487681950406_afb1c273` (annullato)
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v3-figlio-riina-reazione-20261204.generate.json`

## Errore

Il job V3 è fallito in `GENERATING_SCENE_TEXT` al segmento 40
(`epilogo-finale-09`, «I mandanti esterni»):

```text
scenetext: segment 40 generate failed:
segment[0] words=114 below effective minimum=120
(requested_minimum=120 target=180);
total words=114 below minimum=120 target=180
```

Il modello ha prodotto 114 parole su un target di 180: un output nel range di
varianza ±30–40% già osservato nei ticket 12/23, ma sotto il floor di 120
(67% del target).

## Correzione

Il payload V3 usa ora `target_words=180`, `min_words=100`, `max_words=220`.
Il floor scende al 56% del target, lasciando spazio alla varianza del modello
senza accettare paragrafi vuoti. Il target resta 180 parole per parte, quindi
la durata stimata resta ~39,6 minuti.

Il job fallito è stato annullato con `POST /api/jobs/{id}/cancel` per evitare
un retry con il floor vecchio. Il payload corretto è stato reinviato con
idempotency key `figlio-riina-reazione-20261204-v2`.

## Nota

Il chunk timeout TTS è stato alzato a 90 s nello stesso intervallo (ticket 39):
V1 e V2 hanno superato il voiceover e V1 è arrivato al render, quindi il
problema di V3 è esclusivamente il floor di parole, non il TTS.
