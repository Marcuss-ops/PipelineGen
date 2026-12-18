# 07 — [P0] Preflight a due gate: finestre video e griglia frame prima del render

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP e perdita 15,5 h aggregata local render; non tutto il tempo è attribuibile a questo solo codice. internal/app/wiring/localizedrender/localized_render_request.go:380–385 controlla source_out/max_duration in costruzione request. #121 e #124 già aperti: questo approfondisce #121, collega #124 per certificazione frame.
## Implementazione
1. Creare un compilatore/preflight puro comune alla validazione API, alla compilazione timeline e al localized renderer; input immutabile: revisione script, asset SHA e certificate con frame_count, timebase, fps razionale e duration video effettiva, placement source_in/out, rate, policy e cut. Evitare ricalcoli indipendenti in ms; usare frame index e razionali/tick interi, intervallo semiaperto [start,end), rounding documentato.
2. Gate 1 prima TTS: controllare finestre già note, asset mancanti, overflow, intervalli non validi, scope progetto, policy e budget; rigettare deterministicamente per scena/asset. Per durata TTS sconosciuta, dichiarare vincolo e necessita di gate 2, mai inventare durata.
3. Gate 2 dopo TTS effettivo, prima di schedulare qualunque scena: risolvere TUTTI i placement con durata misurata e revisione timeline congelata; controllare end_frame <= certified_frames, start >=0, durata richiesta/ritaglio, closed GOP e keyframe solo per copy lane; overlay deve renderizzare numero frame esatto. Se eccede, scegliere solo azioni editoriali autorizzate (split, sostituzione stock o nuova finestra valida), riscrivere piano e ripetere l'intero gate. Nessun clamp invisibile/loop.
4. Generare receipt preflight con plan SHA, source SHA, media cert, version e tabella scene; bind all'enqueue. Se source/cert/durata cambia, invalidare e ri-preflight. Tenere guardie tardive come defense in depth, classificarle come invariant violation e segnalare, non ritentarle all'infinito.
5. Restituire lista errori strutturata con scene_id, clip_id, source_in/out richiesto, frame_count reale, delta e remediation; status 422 per payload deterministico, retry separato per probe transitorio; metriche work evitato e causa.
## Accettazione
- Fixture 243 vs 244 frame, 256 vs 257, TTS più lungo, ms non allineati, rate/rounding, cache stale e asset sostituito; anche ultima scena invalida -> 0 render submit.
- E2E 90 scene valide, ripetizione deterministica plan SHA, final job senza window_past_source; test Go della libreria/prober adapter e integrazione con BrainRust #2.
- Gate locale cached target P95 <200 ms, probe esterni misurati separatamente; non promettere zero work prima di TTS. Rollback compatibile dietro shadow mode poi enforce; non rimuovere guardie runtime.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/121
