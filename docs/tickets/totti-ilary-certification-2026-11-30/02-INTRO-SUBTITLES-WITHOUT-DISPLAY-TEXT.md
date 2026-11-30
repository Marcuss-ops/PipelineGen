# Sottotitoli parlati sulle intro senza display text

**Stato:** FIX LOCALE APPLICATO — deploy e verifica live in corso  
**Priorità:** P0, blocca la certificazione intro EN/ES  
**Rilevato:** 2026-11-30

## Problema osservato

Il primo job EN è terminato `SUCCEEDED`, ma ha prodotto una sola localized render: la clip usata dalla scena narrata. Le due clip nell'intro protetta non sono state renderizzate con i sottotitoli EN. Il payload aveva `output.render.subtitles.enabled=true`, ma nessun `intro.display_text`.

## Causa

La policy di `FixedMediaNeedsLocalizedRender` e il piano `runner/subtitles.BuildPlan` richiedevano una display caption non vuota prima di lanciare la render. Anche `SceneRenderSpec` disattivava il burn per una scena fissa senza display text. Questo legava la traduzione del parlato a un testo editoriale separato, non necessario: il localizer ha già i cue temporizzati della clip e può materializzare la traccia nella lingua richiesta.

## Correzione

- Le scene fisse con `subtitles.enabled=true` entrano nel localized render lane anche con `Text` vuoto.
- `BuildPlan` crea un render per ciascuna clip fissa senza richiedere una caption.
- `SceneRenderSpec` mantiene attivo il burn dei cue temporizzati e non usa il testo BODY come fallback.
- Aggiunto test che verifica due render, testo vuoto e sottotitoli attivi per entrambe le clip protette.

## Verifica

- Test mirati `internal/capabilities/scripts/...` superati il 2026-11-30.
- Primo job live pre-fix: `job_1796072662418918382_77933e7c`; `SUCCEEDED`, ma non accettato: solo 1 localized render, 0 per la scena intro.
- Resta da ricostruire/riavviare il servizio e ripetere il job con lo stesso caso. La chiusura richiede conferma dei cue EN tradotti e sincronizzati su entrambe le clip, audio originale preservato e video riproducibile.
