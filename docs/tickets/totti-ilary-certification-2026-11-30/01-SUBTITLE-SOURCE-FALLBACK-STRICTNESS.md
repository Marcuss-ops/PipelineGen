# Fallback caption intro: falso positivo sul runtime

**Stato:** CLOSED — falso positivo sul runtime  
**Rilevato e chiuso:** 2026-11-30  
**Ambito verificato:** helper della display caption contro traccia sottotitoli temporizzata usata dal burn-in.

## Osservazione iniziale

I test del helper della display caption ammettono il testo sorgente quando manca la caption della lingua target:

- `internal/capabilities/scripts/renderunits/render_units.go`, `FixedCaptionText`: restituisce `scene.Text[lang]` se disponibile, altrimenti `scene.Text[source]`.
- `internal/capabilities/scripts/runner_phase_script_fixed_test.go`, `TestFixedCaptionTextFallsBackToSourceNeverBody`: si aspetta esplicitamente il testo sorgente quando la caption ES non esiste.
- `internal/capabilities/scripts/intro_v2_subs_background_test.go`, `TestIntroV2_EveryRenderLanguageResolvesATranslatedCaption`: tratta come valido il testo sorgente per una lingua target senza traduzione.

Questa osservazione sembrava in conflitto con il requisito EN/ES, ma la verifica del percorso runtime ha mostrato che quel valore non determina il testo dei cue temporizzati del burn-in. Il localizer prende i cue dalla repository delle tracce transcript e seleziona la lingua richiesta.

## Evidenza runtime già presente

- `internal/app/wiring/localizedrender/localized_render_enqueuer.go`, `ensureTargetSubtitleTrack`: se manca la traccia target, avvia la materializzazione canonica e rilegge la traccia.
- Se la traccia resta assente, l'errore dichiara `refusing source-language fallback`; `Localize` non viene chiamato.
- `internal/app/wiring/localizedrender/localized_render_enqueuer_test.go`, `TestLocalizedRenderEnqueuer_RejectsMissingRequestedSubtitleLanguage`: verifica che il render ES senza traccia ES fallisca prima del localizer invece di usare la traccia EN.

`FixedCaptionText` fornisce una display caption per il helper di piano; non sostituisce la traccia transcript localizzata usata per sottotitolare il video. Non è emerso un difetto del runtime da correggere per il requisito “nessun fallback silenzioso”.

## Cosa resta da certificare live

La protezione fail-closed del runtime non sostituisce la verifica dei due job: controllare che i cue EN ed ES siano tradotti correttamente, sincronizzati al parlato e impressi nei rispettivi video; verificare separatamente che l'audio originale resti udibile.

Nessuna modifica di codice necessaria per questa osservazione.
