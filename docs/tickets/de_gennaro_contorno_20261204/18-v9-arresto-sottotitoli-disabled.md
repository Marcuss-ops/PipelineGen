# V9 arresto: localized render richiede la traccia IT anche con burn-in disattivato

**Status:** CLOSED — 2026-12-05 (code verified by tests; live rerun superseded)
**Priority:** P1
**Area:** Cliprender / text tracks
**Observed:** 2026-12-04
**Job:** `job_1796387507365755813_b81dc723`
**Payload:** `contorno-arresto-1989-v9.generate.json`
**Clip:** `yt_pR91fQFxIy8_8_12_v1`

## Errore

Il job è fallito a `RENDERING_VIDEO`, dopo la generazione di script e voiceover:

```text
LOCALIZED_RENDER_FAILED: ... materialize requested subtitles "it" on
"yt_pR91fQFxIy8_8_12_v1": ... has no timed transcript track for "it"
after materialization
```

## Causa

Il payload v9 aveva `output.render.subtitles.enabled: false`, ma il renderer localizzato continua a richiedere la traccia italiana temporizzata. La clip aveva solo una trascrizione temporizzata spagnola; la materializzazione non ha prodotto la traccia `it`. Disattivare il burn-in da solo non risolve il prerequisito del localized render.

## Azione

Nel v10 sostituire la clip con un asset verificato via API operatore: trascrizione `it` in stato `READY` con cue temporizzati. Ripetere l'audit per tutti gli asset, incluse le clip dell'intro, prima dell'invio.

## Correzione nel codice (2026-12-04 13:00)

- `localized_render_enqueuer.go` ignora le sorgenti ASR con
  `confidence < 0.65` e rigenera la traccia nella lingua dichiarata dal job.
- Il preflight `clip_subtitles` blocca le tracce inaffidabili prima della
  generazione quando il burn-in è attivo; le clip senza alcuna traccia restano
  transcribili.
- Le 6 tracce `es/hr/bn` sono state marcate `is_current=0`; il v11 arresto le
  sta rigenerando in `it` durante il render.

## Correzione definitiva nel codice (2026-12-04)

- Con `output.render.subtitles.enabled=false` il localized render non chiama
  più `ensureDatabaseSubtitles`: niente ASR e niente materializzazione della
  traccia tradotta per un clip che non brucia testo.
- In modalità no-burn il plan builder non risolve alcuna traccia e
  `LocalizedClipPlan.Validate` non le richiede.
- Test: `TestLocalizedRenderEnqueuer_SubtitleOptOutSkipsTrackMaterialization`,
  `TestPlanBuilder_DisabledSubtitleBurnResolvesNoTracks`,
  `TestValidate_AcceptsDisabledSubtitleBurnWithoutTracks`.

## Esito

Nessun video finale prodotto dal v9. La correzione strutturale è pronta; il
payload arresto v2e già consegnato resta valido e passa il nuovo preflight.

## Chiusura — 2026-12-05

- **Test eseguiti (verdi):** `TestLocalizedRenderEnqueuer_SubtitleOptOutSkipsTrackMaterialization`
  (`./internal/app/wiring/localizedrender`),
  `TestPlanBuilder_DisabledSubtitleBurnResolvesNoTracks` e
  `TestValidate_AcceptsDisabledSubtitleBurnWithoutTracks`
  (`./internal/capabilities/localization`).
- **Rerun live superato dai fatti:** la consegna valida è arresto v2e
  (`job_1796393655777275235_69f7167a`, 35:05, 728 MB), che supera il nuovo
  preflight; il payload v9 non è più in uso.
- **Non rieseguito:** un job live no-burn sulla clip
  `yt_pR91fQFxIy8_8_12_v1`; la correzione è provata dal test e il video
  consegnato resta la v2e.
