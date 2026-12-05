# Intro con clip mute e burn-in sottotitoli: NO_SPEECH in fase di render

**Status:** CLOSED — 2026-12-05 (code verified by tests; live rerun superseded)
**Priority:** P2
**Area:** Cliprender / fixed media + sottotitoli
**Observed:** 2026-12-04
**Job:** `job_1796386572639885513_3f082e12`, `job_1796386567010008548_da854ac2`
**Payload:** entrambi i `*-v8.generate.json`, scena `scene-intro`

## Errore

Per ogni clip dell'intro il renderer localizzato tenta di materializzare i
sottotitoli e non trova parlato:

```text
clip.render: no speech detected in source audio: empty transcript for
"yt_h3DQGJ1AfR0_8_12_v1"
localized render: source clip has no speech for a timed transcript
scene_id="scene-intro"
error="... NO_SPEECH: ... texttracks: no source transcript acquired
(all 5 priorities exhausted)"
```

Clip coinvolte: `yt_h3DQGJ1AfR0_4_8_v1`, `_8_12_v1`, `_12_16_v1`,
`_16_20_v1`, `_20_24_v1`, `_24_28_v1` (e `_28_32_v1` nei log del run).

## Causa osservata

L'intro usa `audio_mode: original_clip` su un montaggio senza parlato, mentre
`output.render.subtitles.enabled` è globale. `launchFixedMediaRenders` tratta
l'errore di enqueue come un fallimento della fase e lo invia su
`renderErrors`; quindi il job fallisce anche se la clip `contesto-09` viene
corretta. L'errore finale riportato dal job è quello di `contesto-09`, ma
l'errore intro è presente nei log e va risolto in modo indipendente.

## Azione

- Per il rilancio immediato: usare clip intro con parlato, oppure disattivare
  il burn-in sottotitoli per la sola intro muta.
- Correzione strutturale: per una fixed media senza parlato, saltare la
  materializzazione dei sottotitoli e produrre comunque il render (o fallire
  in preflight con `NO_SPEECH` prima della generazione), invece di far fallire
  l'intero job a `RENDERING_VIDEO`.

## Correzione nel codice (2026-12-04)

- `LocalizedRenderInput.FixedMedia` distingue intro/outro dai clip generati.
- Per una fixed media il cui ASR completa senza parlato, il localized render
  ora produce comunque il clip certificato con `DisableSubtitleBurn=true`
  invece di far fallire l'intero job. I media generati restano fail-closed.
- Il plan builder e `LocalizedClipPlan.Validate` non richiedono più tracce
  testuali quando il burn-in è disattivato, quindi un render pulito non
  dipende da una trascrizione che non esiste.
- Test: `TestLocalizedRenderEnqueuer_FixedMediaNoSpeechRendersClean`,
  `TestPlanBuilder_DisabledSubtitleBurnResolvesNoTracks`,
  `TestValidate_AcceptsDisabledSubtitleBurnWithoutTracks`.

## Esito

Nessun video finale dai v8. La correzione strutturale è pronta; resta da
eseguire un rerun live e verificare che l'intro muta produca il frammento
certificato.

## Chiusura — 2026-12-05

- **Test eseguiti (verdi):** `TestLocalizedRenderEnqueuer_FixedMediaNoSpeechRendersClean`
  in `go test ./internal/app/wiring/localizedrender`.
- **Rerun live superato dai fatti:** i payload v8 non sono più in uso. La
  trilogia ha reso lo stesso percorso fixed-media con 5 estratti intro per
  video (finestra 0–9 s, `subtitles.enabled: true`) e le tre consegne sono
  uscite: V1 `aea3a68d` 36:39, V2 `cf48e287` 35:29, V3 `8706a69b` 36:05.
  Un errore di enqueue fixed-media non fa quindi più fallire l'intero job.
- **Non rieseguito:** una intro *certificata senza parlato* sotto burn-in
  (le clip della trilogia hanno parlato). Il ramo `NO_SPEECH → render pulito`
  resta coperto dal test, non da un job live.
