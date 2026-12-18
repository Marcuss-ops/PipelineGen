# RenderingGen #4 — [P0] Budget VRAM condiviso e separazione fase LLM/render

Fonte: https://github.com/Marcuss-ops/RenderingGen/issues/4

Stato GitHub: open; aggiornamento: 2026-12-18T06:41:52Z

# 05 — [P0] Budget VRAM condiviso e separazione fase LLM/render

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** RenderingGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report: 15,55/16 GB VRAM, ~5,35 GB Ollama/llama-server, GPU utilizzo 23–39%, 2–3 daemon. Saturazione non dimostra paging PCIe: servono residency/eviction, errori device memory, transfer e GPU timestamps. renderinggen/config.yaml:12–15 imposta già 3 lane; commenti 57–65 sono rimasti a 2. Collegato a #2/#3 e Chronon3d #70.
## Implementazione
1. Baseline per PID/daemon/model, PCIe traffic e heap budget VK_EXT_memory_budget, p95 peak per stack/risoluzione e warm footprint; correlare al parent_job_id e alla lane. Distinguere inference in corso, modelli idle e context overhead.
2. Introdurre un admission coordinator unico lato host per GPU: riserva stimata per classe di job + safety headroom, lease con TTL/fencing, accounting per device, limiti GPU pipeline/lookahead già presenti. Un render è ammesso solo se memory budget e slot lo consentono; rilasciare su completion/cancel/error e riconciliare su restart. Non usare solo percentuale util.
3. Policy tra inference e render: se i payload sono già pronti, drenare richieste inference, chiedere unload cooperativo via meccanismo supportato (Ollama keep_alive=0 solo quando inattivo; llama-server tramite orchestratore, non kill indiscriminato), verificare memoria effettivamente liberata prima di ammettere wave. Se richieste LLM necessarie, schedulare fase/lease condiviso o mantenere lane ridotte. Preservare code e timeout, warm-up contabilizzato.
4. Configurare fallback 1/2 lane su pressione, hysteresis e cooldown; 3 solo dopo benchmark; non saltare readiness per socket, allineare config/env PipelineGen/RenderingGen e documentazione; esplicitare log motivo deferral GPU_BUDGET e tempi.
## Accettazione
- A/B identiche clip con model resident/unloaded e 1/2/3 lane, non cambiare preset né encoder. Misurare P95 VRAM libera, GPU ms, throughput, queue p95 e carico inference, out-of-device-memory e restart.
- Simulare modello riattivato durante wave, socket morto, render crash, lease scaduta; zero doppie reservation/deadlock, nessun prompt perso. Target iniziale: headroom >=10% o budget derivato dal p99 misurato, zero OOM e miglior throughput reale.
- Rollback: ripristinare limite prudente e modello warm sempre disponibile; nessuna disattivazione controllo di sicurezza. Prima di aumentare concorrenza longform.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/RenderingGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/05-vram-budget-llm-admission.md) (branch di documentazione, non produzione).
