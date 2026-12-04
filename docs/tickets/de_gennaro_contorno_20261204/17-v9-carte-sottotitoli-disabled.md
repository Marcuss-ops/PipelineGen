# V9 carte: localized render richiede la traccia IT anche con burn-in disattivato

**Status:** OPEN — blocco render
**Priority:** P1
**Area:** Cliprender / text tracks
**Observed:** 2026-12-04
**Job:** `job_1796387512486913362_215d467e`
**Payload:** `contorno-carte-caso-de-gennaro-v9.generate.json`
**Clip:** `yt_pR91fQFxIy8_32_36_v1`

## Errore

Il job è fallito a `RENDERING_VIDEO`, dopo la generazione di script e voiceover:

```text
LOCALIZED_RENDER_FAILED: ... materialize requested subtitles "it" on
"yt_pR91fQFxIy8_32_36_v1": ... has no timed transcript track for "it"
after materialization
```

## Causa

Il payload v9 aveva `output.render.subtitles.enabled: false`, ma il renderer localizzato tenta comunque di acquisire/materializzare la traccia temporizzata italiana richiesta dal piano. L'opzione spegne il burn-in, non elimina questo prerequisito. La clip aveva solo una trascrizione temporizzata spagnola; la materializzazione italiana non ha prodotto la traccia necessaria.

## Azione

Nel v10 sostituire la clip con un asset verificato via API operatore: trascrizione `it` in stato `READY` con cue temporizzati. Ripetere l'audit per tutti gli asset, incluse le clip dell'intro, prima dell'invio.

## Correzione nel codice (2026-12-04 13:00)

- `localized_render_enqueuer.go` ora ignora come sorgente qualsiasi traccia con
  `confidence < 0.65`; se non esiste una traccia `it` corrente, la rigenera
  nella lingua dichiarata dal job invece di tradurre da `es`/`hr`/`bn`.
- Il preflight `clip_subtitles` verifica le tracce timed prima della
  generazione quando `output.render.subtitles.enabled` è true. Le clip mai
  trascritte restano transcribili; una traccia presente ma inaffidabile è un
  errore immediato.
- Le 6 tracce corrotte sono state marcate `is_current=0`; il v11 rigenererà
  `it` al render.

## Esito

Nessun video finale prodotto dal job. Correzione in codice pronta; v11 da
verificare fino alla consegna.
