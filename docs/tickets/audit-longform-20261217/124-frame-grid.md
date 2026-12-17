# [P0] Regressione frame grid: CLIP_FRAME_MISMATCH e window_past_source

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#124](https://github.com/Marcuss-ops/PipelineGen/issues/124)

## Evidenza
Preflight: 243 frame certificati a 24 fps ma la finestra 10.165 ms richiede 244; un altro caso 10.707 ms richiede 257. Un final job ha fallito `LOCAL_ENCODE_FORBIDDEN ... window_past_source` dopo il render, poi sostituzione manuale. Esiste `docs/tickets/audit-2026-12-09-strutturale/12-window-past-source-durata-non-frame-allineata.md`: verificare regressione su output materializzato, non soltanto input.
## Implementazione
1. Tracciare source window richiesta, frame interval half-open, timebase razionale, numero frame fisici e PTS per ogni hop (catalogo → planner → localized artifact → final manifest). Conservare unità separate; niente float o arrotondamento arbitrario -1ms.
2. Definire un'unica conversione razionale e regola endpoint; per 243 frame a 24 fps il limite fisico è 10.125 s. Normalizzare finestre prima della pianificazione; mai ridurre una finestra esplicita senza notificare e rispettare il contratto. Rifiutare se start/out non rappresentabili o frame mancanti.
3. Dopo rendering certificare artifact reale, costruire final plan dai suoi frame/PTS effettivi, non dal tempo nominale della clip di origine. Stessa convalida nel Master/worker; no local encode fallback vietato.
4. Persistire artifact e piano correggibile: retry final-only, senza rigenerare scene sane.
## Test/DoD
Property test su 24, 25, 30000/1001 fps, 243/244 frame, offset e durate non allineate, concat di 100 segmenti, B-frame/VFR rifiutato o normalizzato. Replay fixture storico e render completo; zero richieste oltre i frame certificati e audio/video finali coerenti. Collegare ticket 12 storico, lasciare aperto fino a prova cross-repo.
