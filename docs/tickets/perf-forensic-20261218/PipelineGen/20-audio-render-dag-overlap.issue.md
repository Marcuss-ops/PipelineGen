# PipelineGen #146 — [P1] DAG generazione: audio compile in parallelo al render quando il piano è congelato

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/146

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:03Z

# 20 — [P1] DAG generazione: audio compile in parallelo al render quando il piano è congelato

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report audio_compile 100–260s seriale dopo localized_render; docs/tickets/risoluzione-20261216/11-P1-code-finali-audio-compile-remote-final-job.md conferma storico audio. TTS rapido non garantisce tutti input audio risolti: se dipende da video generato, timing/insert, audio originale o deadline, il DAG deve rispettare queste dipendenze.
## Implementazione
1. Mappare dati e dipendenze da script/TTS a timeline frame+sample, clip audio source/cert, BGM/ducking, localized render e final plan. Dopo TTS misurato risolvere e congelare plan rev (gate 07/09/10), materializzare source audio certificate e assets; definire per-node input hash e outputs.
2. Definire DAG esplicito: TTS→resolve+preflight→{video scene renders, audio compile}→join receipts→final assembly→delivery. Se input audio dipende da un render, creare edge preciso e avviare i nodi indipendenti; non duplicare mix se revisione cambia.
3. Implementare orchestration con bounded CPU pool e IO/disk budget (ticket 01), GPU pool separato, structured concurrency/context cancellation, error propagation. Fail deterministico in un ramo cancella quello non necessario e salva artifact certificati; transient retry del solo nodo. Non tenere DB transazione aperta durante compute.
4. Cache/checkpoint per audio plan hash e certificate; scrittura temp, verify sample duration/codec/hash, atomic result. Join richiede stessi plan_sha e master sample/frame duration, niente final prematuro; resume dopo restart riusa output validi.
5. Telemetria wall critical path e CPU overlap, timestamp start/end per node, eventuale contesa (ffmpeg threads/bandwidth/storage/CPU) e flag per fallback seriale.
## Accettazione
- Timeline 90 scene e BGM: audio parte dopo gate 2 senza aspettare video, output A/V sincronizzato come baseline. Se audio finisce prima video, delta critical path 0 per audio dopo join; se video corto, misurare residuo.
- Test audio error, video error, cancellation, plan changes, restart, non-independent inputs e concurrent episodes; no goroutine/process leak, no wrong-revision join.
- A/B >=3 video, P50/P95 total wall e separate CPU usage, GPU FPS, memory/disk peak; beneficio ~100–260s solo se interamente overlapped. Rollback serial path per flag, mantenere receipt checks.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/20-audio-render-dag-overlap.md) (branch di documentazione, non produzione).
