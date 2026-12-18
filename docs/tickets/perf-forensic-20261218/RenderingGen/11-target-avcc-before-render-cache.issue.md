# RenderingGen #5 — [P0] Negoziare avcC prima del render, evitare doppia codifica e cache incompatibili

Fonte: https://github.com/Marcuss-ops/RenderingGen/issues/5

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:46Z

# 11 — [P0] Negoziare avcC prima del render, evitare doppia codifica e cache incompatibili

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** RenderingGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza verificata cross-repo
RenderingGen renderinggen/config.yaml:134–139 ha già native_avcc_sha256 non vuoto (fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d). canonical_encode.go implementa receipt/remux/encode. PipelineGen docs/operations/canonical-video-profile.md e internal/platform/media/finaljob/identity.go richiedono UNA identità comune per assembly; final_job_plan_prepare.go:325–334 forza lane canonica quando c'è stock Master non ispezionabile. segment_prepare.go v12 proibisce encode runtime. Stock e Clips Process già canoniche: non creare varianti globali.
## Implementazione
1. Ricostruire ogni failure con manifest effettivo, source SHA, cache hit, scene e hash avcC, non dal solo codec h264. Per file realmente scelti: ffprobe -v error -select_streams v:0 -show_streams -show_data_hash sha256 -of json FILE.mp4; verificare extradata, frame_count, GOP/IDR, timebase 1/90000, profile, level, pixfmt, rate e decode. Confrontare con registry certificato. Separare mismatch avcC da window_past_source.
2. Spostare scelta target nel planner prima di render (dopo decisione stock/finestra). Se stock Master non attestato o x264, scegliere canonico x264 (7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a); se tutti gli asset/placement certificati omogenei NVENC e copy windows valide, scegliere native. Target obbligatorio per render+cache+manifest, con plan revision. Se stock certificate affidabile futuro, negoziare solo su prova; niente hash wildcard.
3. Renderer riceve target. Per native certificato, mantenere pacchetti e remux solo timebase se richiesto, verificare bytes/receipt prima publish. Se x264 target, valutare output diretto x264 dal frame pipeline (un encode), misurando eventuale costo GPU→CPU; fallback attuale NVENC→x264 solo se necessario esplicitamente e a monte. Non manipolare avcC senza cambiare bitstream; non forzare digest sbagliato.
4. Cache key include target identity, recipe, source SHA, window, shader/encoder build e cert version; invalidare selettivamente cache incompatibili, non cancellare stock. Su hit verificare receipt e file digest, su mismatch ricostruire solo quella variante in RenderingGen, mai final job.
5. Test interop Producer/Renderer/Master su target entrambi, mix stock x264 + overlay, native-only e cache vecchia; propagare typed incompatibility e metrics skip/remux/x264 reason. Registry e allowlist versionati, deploy coordinato con capability check.
## Accettazione
- 100% frammenti di un assembly con identità comune e window copyable; final job -c copy no encode locale, output decode completo e A/V sync; nessun mismatch indotto da cache.
- Confrontare tempo e qualità per lane, contare transcode evitati solo dove realmente compatibili. Mai promettere native-only su stock x264.
- Rollback al target canonico per tutti i render nuovi; non invalidare asset originali. Dipende da ticket 07/10; serve change coordinato PipelineGen e Master.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/RenderingGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/11-target-avcc-before-render-cache.md) (branch di documentazione, non produzione).
