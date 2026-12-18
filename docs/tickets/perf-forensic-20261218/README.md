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
| PipelineGen #121 | [07-preflight-timeline-frame-windows](PipelineGen/07-preflight-timeline-frame-windows.md) | [issue](PipelineGen/07-preflight-timeline-frame-windows.issue.md) | Wiring locale completato: frame_count ffprobe/catalogo, Gate1/Gate2, receipt nel piano/fingerprint, barrier streaming, E2E 90 scene e P95 6,937 µs; BrainRust e canary worker 51 restano bloccati dalla capability remota mancante |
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
| PipelineGen #152 (locale) | [24-remote-error-classification-precedence](PipelineGen/24-remote-error-classification-precedence.md) | [issue](https://github.com/Marcuss-ops/PipelineGen/issues/152) | Nuovo 2026-12-18: difetto statico in `remotejob/client.go` poll(), stale prima di permanent-plan; fix e test locali PASS, canary live aperto |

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

## Piano di completamento richiesto

Il completamento si marca solo con il relativo test, benchmark o riscontro operativo. `BLOCKED` significa che il criterio richiede un host o un servizio non disponibile in questo checkout; non equivale a PASS.

### 1. Chronon3d GPU — #72, #73, #74

- [x] Registrare baseline e timestamp GPU per blur, bloom e stack su tre clip indicizzati; 12 frame per variante, percorso Vulkan `full_graph_native`, zero downgrade nelle render GPU. I run da 12 frame sono baseline esplorative; throughput steady-state e canary RenderingGen sono documentati separatamente nell'[evidenza 2026-12-18](chronon3d-gpu-measurements-20261218.md).
- [x] Correggere e validare l'inizializzazione/lifetime Vulkan dell'immagine importata CUDA: blur24 e bloom24 completano 12/12 frame con validation layer e zero errori. Evidenze e fix nell'[evidenza 2026-12-18](chronon3d-gpu-measurements-20261218.md).
- [x] Misurare throughput 120 frame per blur24/bloom24: i pass sono circa 4–10% del render loop. Il gate SSIM ≥ 0,995 è ritirato; piccole differenze visive sono accettate se il risultato resta integro e usabile.
- [x] Controllare frame rappresentativi e decodificare integralmente gli output blur/bloom; nessun frame corrotto o errore di decode. Bloom risulta più intenso; registrato, senza bloccare l'ottimizzazione per pixel-parità.
- [x] Provare 2 e 3 render CLI simultanei da 120 frame: zero OOM, 11.429 MiB massimo a tre render, tutti gli output decodificabili.
- [x] Canary lifetime #73 su 100 clip distinti nello stesso daemon Vulkan persistente, bloom24 strict: 100/100 full-graph native, job e MP4 validi; zero validation error/warning/device lost. Bloom P50/P95 0,901/0,911 ms. Evidenza nel [report Chronon3d](chronon3d-gpu-measurements-20261218.md).
- [x] Edge-case Vulkan con validation: 21/21 output raw, alpha/bordi, canvas odd 1919×1079 e raggi blur/bloom estremi, zero validation finding.
- [x] Profilare lo stack 1080p bloom+scanlines: pass GPU combinati ~1,57 ms contro ~24 ms/frame di render loop; VMA physical allocations stabili a 25 nel run 120-frame.
- [x] Acquisire la trace end-to-end di un episodio reale riuscito (Garlasco ep. 3): wall 338,8 s; audio_compile 35,2%, remote_final_job 34,8%, voiceover 29,7%. Nessuna fase supera il 50%. I 42 record localized render sono tutti cache reuse, quindi la trace vale per il wall time dell'episodio, non per throughput GPU fresco. Evidenza API sanitizzata: [trace episodio](chronon3d-real-episode-trace-20261218.json).
- [x] Misurare pass e throughput GPU con benchmark Vulkan diretti: run da 120 frame e canary persistente da 100 clip; la prova 2/3 CLI misura picco GPU aggregato fino a 11.429 MiB senza OOM.
- [x] Certificare render fresco attraverso admission RenderingGen: job `job_1797607470735688854_8e8dc585`, blur25 con fingerprint nuovo, 5/5 `fresh_gpu`, 4.080 frame, concurrency 3, `wall_ms=172040`, `work_ms=657629`, ~23,72 FPS aggregati per wall. I cinque output 1920×1080/24fps e l'MP4 locale finale hanno hash concordi e decode completo. VRAM campionata durante render attivo: fino a 4.949 MiB sui tre daemon, 5.227 MiB GPU totale, 35% utilizzo massimo nel campione; il campionamento dello stesso fanout blur24 è completo (209 punti/229 s) e osserva 5.093 MiB sui daemon, 5.227 MiB totali e 34% utilizzo. [Ricevuta e misure](chronon3d-renderinggen-fresh-canary-20261218.json).
- [x] Applicare il criterio prestazionale: differenze visive minori sono accettate se l'output resta integro e usabile; priorità alle fasi vicine al 50% del wall time. Blur/bloom sono 4,4% dei frame nel benchmark stack; nell'episodio reale nessuna fase supera il 50%. Nessuna modifica shader è giustificata dai pass misurati.
- [x] #74: verificare il working set fisico bounded nei render a 120 frame: 20–25 VMA allocations stabili, pur con churn degli handle logici.
- [x] #74: attribuire il costo CPU del churn e dei dispatch sullo stack 1080p da 120 frame: le voci registrate per graph prepare, submit/wait Vulkan e surface management sommano circa 65 ms su 2,90 s di render loop (~2,2%). Non emerge un guadagno materiale per pool/fp16/fusion; niente shader o pool aggiunti senza una trace episodio che mostri un costo maggiore.

### 2. RenderingGen GPU — #05, #11

- [ ] Misurare VRAM per processo, modello, daemon e lane; stabilire budget con headroom e cause OOM. **BLOCKED:** la lettura idle (1.481 MiB) non sostituisce la misura peak durante render.
- [x] Verificare il percorso esplicito di unload del modello Ollama a fine fase scene-text nel codice PipelineGen; test locale mirato passato. Resta da misurare admission/release sotto carico misto.
- [ ] Aumentare la concorrenza solo dopo la prova A/B su wave e peak VRAM.
- [ ] Verificare identità avcC/cache/assembly e mantenere il profilo canonico quando gli asset sono misti.
- [ ] Certificare output decodificabile, sincronismo A/V, tempi e rollback su canary.

### 3. PipelineGen locale — #145, #138, #146, #144, #133

- [x] #145 implementazione locale: report denominatori, CLI e API admin protetta, runbook, query di `job_payloads` con `items[].source_language`, e test mirati passati. **Acceptance ancora aperta:** benchmark cold/warm, telemetria GPU/critical path, dashboard/golden e dati live.
- [ ] #138: collegare fencing al commit effettivo di manifest/publish e testare resume/race. Presente un committer in-memory e fencing del lease nel worker; il collegamento del token di fencing alla transazione di commit deve ancora essere dimostrato.
- [x] #146 implementazione di overlap già presente nel working tree: render e audio partono dopo il freeze e il join è differito; test di `internal/capabilities/scripts/...` passati.
- [ ] #146 acceptance residua: validare `plan_sha`/receipt al join, misurare durata/wall time e fare canary con flag di rollback.
- [ ] #144: riconciliare job remoto con idempotency key/stato Master; riprendere checkpoint senza rerender. La classificazione locale #24 è implementata e testata, ma non costituisce riconciliazione.
- [ ] #133: chiudere wake-up/fairness/fallback e misurare wave concorrenti senza OOM. Wake-up atomico uno-per-slot e rilascio concorrente hanno test; A/B lane e wave reale restano.
- [ ] Eseguire `make verify-agent`: **BLOCKED** dal formatter su due file già modificati prima di questo lavoro (`internal/capabilities/assets/texttracks/subtitle_layout.go`, `internal/platform/media/assemblyready/facts.go`). I test mirati API/wiring/performance e `git diff --check` passano. Non è stato riformattato WIP preesistente.

### 4. Master 51 / Worker 57 — ticket server-side

- [x] Individuare il checkout Master: `.external/VeloxEditiingg` su `main`; il sorgente Worker 57 non è presente in questo workspace. Specifiche Master/Worker verificate nei ticket locali e nella documentazione del checkout.
- [x] Verificare il Master esistente: `dry_run=true` sul submit, chiave idempotente nel payload, `DeliveryRunner` asincrono e lease task con rinnovo sono già presenti nel codice/documentazione.
- [ ] Implementare lease heartbeat/progresso/fencing e CAS prewarm incrementale. Le note Master descrivono lease di 30 minuti con heartbeat gRPC ogni 15 secondi; serve riprodurre lo stale concreto prima di toccare il protocollo. Il Worker 57 e il Producer 77 non sono in questo checkout.
- [ ] Implementare/verificare capability in memoria e status long-poll; le ricerche nel checkout non hanno trovato l'endpoint `/api/v1/jobs/capabilities` né un contratto long-poll corrispondente.
- [ ] Completare delivery diretta/asincrona e allineamento avcC con una prova mux/decode su asset misti; la sola presenza del `DeliveryRunner` non dimostra il double-hop risolto.
- [ ] Allineare avcC tra PipelineGen, RenderingGen, Master e Worker con prove di mux/decode.
- [ ] Verificare deploy compatibile e canary; aggiornare le acceptance solo con evidenza osservata.
## Immediate closeout — live drift, WIP, disk

- [x] Capture current service PIDs, binary timestamps, repo heads, working trees, and disk usage. After fetching `origin/main`, PipelineGen is 29 commits ahead (26 at initial inspection; three additional local commits appeared in the shared reflog during this run). No force push or cleanup of those commits.
- [x] Recheck the in-flight PipelineGen job before restart; job `job_1797607179055668447_df554b78` is `completed`.
- [x] Recoverable disk pressure is cleared: `/` is now 54% used with 141 GiB free. This closeout did not issue deletion commands against the yt-dlp mirror, Git pack, models, databases, or canary artifacts.
- [x] RenderingGen WIP: `go test ./internal/vramprobe -count=1` passes; worker and queue binaries compile to temporary build outputs. Install/restart and live health verification remain.
- [x] BrainRust WIP: `PIPELINE_MUSCLES_AUDIO_BLOCK_MIXER=1 cargo test -p pipelinegen-muscles` passes (183 unit, 4 canonical, 4 preflight, 8 audio integration; one long benchmark ignored); release binary builds. Install/restart and consumer pin update remain gated by longform performance acceptance.
- [ ] Chronon3d WIP: release target builds; compile/run the focused C ABI test lane for the changed decoder and recheck Vulkan import/lifetime. No shader edits.
- [ ] Build PipelineGen from a clean worktree at the current `main` SHA; install with rollback copy and verify `/health` reports the expected commit.
- [ ] Commit only the three declared WIP sets and these three Chronon evidence/checklist files; do not stage generated job records or the existing operational retention deletions.
- [ ] Push the resulting fast-forward commits to their configured `origin/main` remotes and verify remote SHAs.
- [ ] Once the render queue is drained, install binaries with timestamped backups, restart PipelineGen, RenderingGen worker/queue, and all three Chronon daemons; verify each process uses the installed binary and passes its health/capability check.
