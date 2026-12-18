# PipelineGen #145 — [P1] Telemetria: attribuire localized_render correttamente e certificare benchmark end-to-end

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/145

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:00Z

# 23 — [P1] Telemetria: attribuire localized_render correttamente e certificare benchmark end-to-end

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report localized_render attribuito allo stage voiceover, 32–105 min vs TTS 13–32s; totali ore job sono cumulativi e non wall, categorie errori possono sovrapporsi; 978/5g ≠ risparmio EN intero. Non ho accesso ai DB live, validare prima di usare stime.
## Implementazione
1. Inventariare emitters per script.generate e stage duration, run_operation_observations, resource_observations, job events, remote and rendering logs. Identificare span parent/child e clocks; usare monotonic durations per processo e UTC correlate con trace id; parent job/attempt/scene/lane/asset/plan revision, code SHA/config digest, cache cold/warm.
2. Distinguere queue/admission, TTS, post-TTS plan/preflight, localized_render (per-scene + aggregate), audio_compile, handoff, remote queue/exec/poll/download, local assembly, verification, delivery. Non attribuire video a voiceover; mantenere labels backwards compatible o versione schema; stage siblings sovrapposti non sommati come wall. Conservare total exclusive critical path e attempted compute per risorsa.
3. Correggere producer emitters e report aggregation/UI/queries, definire state transitions e typed error at source, sampled resource/GPU/VRAM metrics per host/process; limitare cardinalità, retention e WAL bytes. Test cancellation, retry, deferred (no phantom work), missing spans e mixed versions. Non registrare payload o token.
4. Creare benchmark riproducibile con fixture 40m 90 scene, stessi asset/preset/LLM state/codec, release SHA e hardware, cold 1 run + >=3 ripetizioni, warm cache e 12-video wave separati. Capture p50/p95/failure by cause, work CPU/GPU cumulato vs wall, throughput, queue and delivery, quality gate/frame count/A-V sync. Baseline prima e dopo ogni flag, compute confidence/varianza.
## Accettazione
- Trace nota: TTS 25s, render 30m, audio 2m overlap, final 3m: report voiceover=25s, localized_render=30m, audio 2m ma wall non somma overlap; test unit e golden JSON/UI, comparabilità tra versioni.
- Query denominatore failure per attempt e unique job separati, no doppio conteggio, percentuali coerenti, report costo EN-only e GPU bandwidth misurata distinta da logical loads.
- Dashboard operativa e runbook con risultati e quality gates; nessuna affermazione 10–20x, 150–300 FPS o 2,5–4,5min dichiarata raggiunta finché wave non dimostrata. Rollback schema versionato e query precedenti; dipendenza trasversale per ogni performance ticket.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/23-correct-stage-telemetry-benchmark.md) (branch di documentazione, non produzione).
