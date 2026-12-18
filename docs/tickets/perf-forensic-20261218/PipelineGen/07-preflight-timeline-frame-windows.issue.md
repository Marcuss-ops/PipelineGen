# PipelineGen #121 — [P0] Regressione preflight verde: pianificare cap-* sul TTS reale prima del render

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/121

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:45Z

## Evidenza
Un batch di 12 longform è passato al preflight ma è fallito in RENDERING_VIDEO con `LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP`. Raccordi di 10–12 s su clip da 10–15 s; sostituzione con clip 15–20 s e riduzione a 13–15 parole è un workaround, non prova di risoluzione. In `internal/capabilities/script/handler_preflight_visual_coverage.go` il controllo usa 180 WPM (limite inferiore) e salta i binding stock; `internal/app/wiring/localizedrender/localized_render_request.go` rifiuta l'overrun. Collegato a docs/tickets/garlasco-longform-20261214/12-preflight-runtime.md e garlasco-risoluzione-20261215/02-budget-editoriale-e-outro.md.
## Implementazione
1. Riprodurre il payload minimizzato con una clip di durata fisica nota, finestra non-zero e TTS più lungo della copertura; salvare il trace della normalizzazione fino al localized request. Verificare che il guard post-TTS non venga bypassato per cap/placement riusato.
2. Esporre copertura effettiva per placement (frame certificati, source_in/out, rate, margine) e una stima prudenziale per profilo/lingua; se stima incerta classificare `requires_tts_measurement`, non verde definitivo.
3. Appena il TTS viene sintetizzato, misurare la durata dell'artifact effettivo e bloccare TUTTO il fan-out prima di consumare GPU se non coperto. Una sola funzione di validazione condivisa, senza clamp cieco o tolleranze aumentate. Consentire split o stock certificato solo se policy esplicita, senza tagliare audio/parole.
4. Persistenza piano e fingerprint di TTS, clip, finestra e fps; invalidare solo scene dipendenti. Errore strutturato con scene_id, required_ms, available_frames, proposta e classe deterministica.
## Test/chiusura
`go test ./internal/capabilities/script/... ./internal/app/wiring/localizedrender/... -count=1`; fixture TTS più lungo, start offset, frame limite, stock, cache e retry. Canarino con 12 payload in preflight e almeno un longform completo con confronto durata del master, scene e MP4 pubblicato. Ripetere tutti i 12 prima di chiudere; non basta RUNNING 60%.

---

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

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/07-preflight-timeline-frame-windows.md) (branch di documentazione, non produzione).

## Aggiornamento implementazione locale — 2026-12-18

- Completati nel checkout attivo `refactored/`: frame_count misurato da ffprobe
  e pubblicato nei facts catalogo; Gate1 su preflight HTTP; Gate2 con lettura
  certificato corrente prima dell'enqueue; receipt conservato nel piano di
  localizzazione e incluso nel fingerprint cache; barrier streaming multi-scena.
- Verifiche mirate verdi: assemblyready, scriptpreflight, script, scripts,
  framegate, localization, localizedrender e wiring. P95 Gate1 cached su 90
  scene: 6,937 µs (500 campioni).
- Restano non certificabili da questo ambiente: integrazione BrainRust #2 e
  canary reale sul Master/worker 51. L'ultimo riscontro operativo disponibile
  dichiara `capabilities: []` senza `video_source_certification.v1`.
- La ricerca dell'issue #121 nel repository ticket autorizzato
  `Marcuss-ops/VeloxEditiingg` non ha trovato una issue; aggiornati i documenti
  locali del ticket PipelineGen. L'issue remota non è stata modificata.
