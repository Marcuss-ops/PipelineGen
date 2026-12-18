# PipelineGen #137 — [P0] Preflight sottotitoli: cue per ogni finestra effettiva prima della wave

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/137

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:31Z

# 08 — [P0] Preflight sottotitoli: cue per ogni finestra effettiva prima della wave

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Codice già contiene assetSubtitleProber.ProbeClipSubtitleWindow (internal/app/modules/media/preflight.go:306–400), e localized_render_enqueuer.go:499 protegge enqueue. Report SOURCE_SUBTITLES_OUT_OF_WINDOW indica possibile bypass, divergenza post-TTS o dato mutato, non assenza totale del controllo. Collegato a #121/#125 e docs/tickets/audit-2026-12-09-strutturale/01-finestra-cue-sottotitoli.md.
## Implementazione
1. Ricostruire job falliti con payload e timeline revision, track id/lingua/hash e cue min/max, source_in/out effettivi al preflight e all'enqueue. Classificare path fixed/cap/stock/overlay, tradotto/sorgente, cache, assenza/NO_SPEECH; stabilire quale ingresso non chiamava il prober o perché finestre divergevano.
2. Riutilizzare prober esistente tramite il gate globale ticket 07: dopo assegnazione finestre reali (TTS se dipendente) ma prima di lanciare qualunque localized render. Normalizzare cue su origine sorgente e unità intere; testare intersezione semiaperta con finestra e stessa tolleranza del compilatore ASS; selezione lingua coerente con rendering.
3. Materializzare on demand la traccia necessaria prima del gate dove manca, dedup per source SHA+lang+recipe, distinguere NO_SPEECH accettabile solo per policy/piano esplicito, READY con cue fuori finestra, traduzione mancante e errore transitorio. Se fuori finestra, proporre start/end vicino al parlato o sostituzione; non aggiungere caption fittizie.
4. Congelare track SHA, language e window nel certificate, verificare digest all'enqueue e invalidare su cambi asset/track/timeline; tutti gli errori riportati insieme con scene_id, track coverage, expected range e reason. Bloccare fallback non richiesto a lingua errata.
## Accettazione
- Fixture cue 20–24s vs richiesta 0–6,917s, boundary esatto, cue parziale, NO_SPEECH, traccia cambiata, scena 90 errata, source_in non zero, traduzione on-demand concorrente, cache READY vecchia.
- Test esistenti preflight_subtitles, localized_render_enqueuer e integration intero episodio; 0 job render emessi per input noto invalid e nessun falso rifiuto su golden validi. Monitor fallimenti tardivi distinti da missing track.
- Rollback shadow/feature flag per binding nuovo, guardie attuali restano; non chiudere senza riprodurre almeno un errore reale o fixture equivalente documentata.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/08-preflight-subtitle-window-all-scenes.md) (branch di documentazione, non produzione).
