# Ticket prestazioni — indice locale

23 ticket scaricati dal branch `docs/perf-forensic-20261218` dei rispettivi repository, con issue GitHub e commenti. I documenti originali sono conservati integralmente.

**Ambito autorizzato: 22 ticket. PipelineGen #141 è escluso per richiesta esplicita: non implementare assemblaggio locale.** Nessun ticket è considerato risolto dal solo download; chiusura subordinata ai test e benchmark richiesti.

| Ticket | Specifica originale | Issue e commenti | Ambito / stato al download |
| --- | --- | --- | --- |
| BrainRust #3 | [21-bounded-sample-accurate-mixer](BrainRust/21-bounded-sample-accurate-mixer.md) | [issue](BrainRust/21-bounded-sample-accurate-mixer.issue.md) | Da verificare / open |
| Chronon3d #72 | [02-gaussian-blur-tile-pyramid](Chronon3d/02-gaussian-blur-tile-pyramid.md) | [issue](Chronon3d/02-gaussian-blur-tile-pyramid.issue.md) | Da verificare / open |
| Chronon3d #73 | [03-bloom-radius-parity](Chronon3d/03-bloom-radius-parity.md) | [issue](Chronon3d/03-bloom-radius-parity.issue.md) | Da verificare / open |
| Chronon3d #74 | [04-postfx-fusion-fp16-surface-pool](Chronon3d/04-postfx-fusion-fp16-surface-pool.md) | [issue](Chronon3d/04-postfx-fusion-fp16-surface-pool.issue.md) | Da verificare / open |
| PipelineGen #136 | [01-disk-wal-admission-retention](PipelineGen/01-disk-wal-admission-retention.md) | [issue](PipelineGen/01-disk-wal-admission-retention.issue.md) | Parziale: checkpoint incompleto rilevato e testato; live 77%/72 GB liberi; admission, retention e finestra 72 h restano |
| PipelineGen #121 | [07-preflight-timeline-frame-windows](PipelineGen/07-preflight-timeline-frame-windows.md) | [issue](PipelineGen/07-preflight-timeline-frame-windows.issue.md) | Da verificare / open |
| PipelineGen #137 | [08-preflight-subtitle-window-all-scenes](PipelineGen/08-preflight-subtitle-window-all-scenes.md) | [issue](PipelineGen/08-preflight-subtitle-window-all-scenes.issue.md) | Da verificare / open |
| PipelineGen #123 | [09-preflight-original-audio](PipelineGen/09-preflight-original-audio.md) | [issue](PipelineGen/09-preflight-original-audio.issue.md) | Da verificare / open |
| PipelineGen #140 | [10-final-plan-v2-dryrun](PipelineGen/10-final-plan-v2-dryrun.md) | [issue](PipelineGen/10-final-plan-v2-dryrun.issue.md) | Da verificare / open |
| PipelineGen #138 | [12-shutdown-drain-resume](PipelineGen/12-shutdown-drain-resume.md) | [issue](PipelineGen/12-shutdown-drain-resume.issue.md) | Da verificare / open |
| PipelineGen #139 | [13-youtube-copy-first-ingest](PipelineGen/13-youtube-copy-first-ingest.md) | [issue](PipelineGen/13-youtube-copy-first-ingest.issue.md) | Parziale: resolver copy-first e rollback configurabile con test; corpus, metriche e benchmark restano |
| PipelineGen #135 | [14-youtube-delivery-outbox](PipelineGen/14-youtube-delivery-outbox.md) | [issue](PipelineGen/14-youtube-delivery-outbox.issue.md) | Parziale: deferral senza occupare lo slot e riuso cache; integrazione end-to-end outbox e prova operativa restano |
| PipelineGen #142 | [15-youtube-section-staging](PipelineGen/15-youtube-section-staging.md) | [issue](PipelineGen/15-youtube-section-staging.issue.md) | Parziale: staging per finestre e budget disco con test; corpus reale, fallback e benchmark restano |
| PipelineGen #143 | [16-subtitle-language-demand-driven](PipelineGen/16-subtitle-language-demand-driven.md) | [issue](PipelineGen/16-subtitle-language-demand-driven.issue.md) | P1, parziale: query corretta su `items[].source_language` (837 it→en / 8,02 h); runtime non equivale a spreco. Codice on-demand testato; mancano motivo di enqueue, override live e p95 |
| PipelineGen #141 | [17-local-copy-assembly-async-delivery](PipelineGen/17-local-copy-assembly-async-delivery.md) | [issue](PipelineGen/17-local-copy-assembly-async-delivery.issue.md) | ESCLUSO: assemblaggio locale |
| PipelineGen #134 | [18-remote-handoff-prewarm-incremental](PipelineGen/18-remote-handoff-prewarm-incremental.md) | [issue](PipelineGen/18-remote-handoff-prewarm-incremental.issue.md) | Da verificare / open |
| PipelineGen #144 | [19-remote-stale-lease-recovery](PipelineGen/19-remote-stale-lease-recovery.md) | [issue](PipelineGen/19-remote-stale-lease-recovery.issue.md) | Da verificare / open |
| PipelineGen #146 | [20-audio-render-dag-overlap](PipelineGen/20-audio-render-dag-overlap.md) | [issue](PipelineGen/20-audio-render-dag-overlap.issue.md) | Da verificare / open |
| PipelineGen #133 | [22-event-driven-lane-reconciliation](PipelineGen/22-event-driven-lane-reconciliation.md) | [issue](PipelineGen/22-event-driven-lane-reconciliation.issue.md) | Parziale: wake-up atomico uno-per-slot e rilascio concorrente testati; A/B lane e wave di 31 job restano |
| PipelineGen #145 | [23-correct-stage-telemetry-benchmark](PipelineGen/23-correct-stage-telemetry-benchmark.md) | [issue](PipelineGen/23-correct-stage-telemetry-benchmark.issue.md) | Da verificare / open |
| RenderingGen #4 | [05-vram-budget-llm-admission](RenderingGen/05-vram-budget-llm-admission.md) | [issue](RenderingGen/05-vram-budget-llm-admission.issue.md) | Da verificare / open |
| RenderingGen #3 | [06-lane-throughput-cache](RenderingGen/06-lane-throughput-cache.md) | [issue](RenderingGen/06-lane-throughput-cache.issue.md) | Da verificare / open |
| RenderingGen #5 | [11-target-avcc-before-render-cache](RenderingGen/11-target-avcc-before-render-cache.md) | [issue](RenderingGen/11-target-avcc-before-render-cache.issue.md) | Da verificare / open |
| PipelineGen (locale) | [24-remote-error-classification-precedence](PipelineGen/24-remote-error-classification-precedence.md) | — (da aprire su GitHub) | Nuovo 2026-12-18: difetto statico in `remotejob/client.go` poll(), stale prima di permanent-plan |

## RemoteMasterWorker — ticket server-side (nuovi 2026-12-18)

Controparte Master 51 / Worker 57 delle ottimizzazioni remote; architettura invariata, nessun assembly locale (#141 resta escluso) e nessun worker aggiuntivo finché il Master è il collo di bottiglia. Indice e specifiche in [RemoteMasterWorker/00-INDEX.md](RemoteMasterWorker/00-INDEX.md).

| Ordine | Ticket | Server | Priorità |
| --- | --- | --- | --- |
| 1 | [01-preparation-lease](RemoteMasterWorker/01-preparation-lease.md) | 51 | P0 |
| 2 | [02-idempotent-prepare](RemoteMasterWorker/02-idempotent-prepare.md) | 51 | P0 |
| 3 | [03-persistent-cas-prewarm](RemoteMasterWorker/03-persistent-cas-prewarm.md) | 51–77 | P0 |
| 4 | [04-capabilities-avcc](RemoteMasterWorker/04-capabilities-avcc.md) | 51–57 | P1 |
| 5 | [05-async-drive-delivery](RemoteMasterWorker/05-async-drive-delivery.md) | 51–57 | P1 |
| 6 | [06-status-longpoll-dryrun](RemoteMasterWorker/06-status-longpoll-dryrun.md) | 51–77 | P1 |
| 7 | [07-worker-concurrency](RemoteMasterWorker/07-worker-concurrency.md) | 57 | P2 |

Mappatura problemi → ticket esistenti (nessun duplicato aperto): disco/WAL → #136; preflight frame-windows/sottotitoli/audio → #121/#137/#123; dry-run piano → #140; avcC prima del render → RenderingGen #5; VRAM → RenderingGen #4; lane/throughput GPU → RenderingGen #3; Chronon3d blur/bloom/postfx → #72/#73/#74; mixer BrainRust → BrainRust #3; YouTube ingest/outbox/staging → #139/#135/#142; sottotitoli on-demand → #143; prewarm incrementale → #134 (+ RemoteMasterWorker 03); stale/lease/idempotenza → #144 (+ RemoteMasterWorker 01/02); audio-render overlap → #146; classificazione errori remoti → **24 (nuovo)**.

## Immagini Docker

Le build locali PipelineGen e RenderingGen, i digest, gli smoke test e il blocco Vulkan sono registrati in [IMMAGINI-DOCKER-20261218.md](IMMAGINI-DOCKER-20261218.md). Non sono state pubblicate né distribuite.

La prima lettura live in sola lettura di `job-timings` è riassunta in [EVIDENZA-LIVE-20261218.md](EVIDENZA-LIVE-20261218.md); mostra fasi mancanti e non certifica ancora un miglioramento o la chiusura dei ticket.
