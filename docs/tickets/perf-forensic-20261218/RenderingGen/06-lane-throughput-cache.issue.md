# RenderingGen #3 — [P1] Certificare 3 lane GPU e cache cross-episodio sotto carico reale

Fonte: https://github.com/Marcuss-ops/RenderingGen/issues/3

Stato GitHub: open; aggiornamento: 2026-12-18T06:41:57Z

## Evidenza
Commit a615af4 modifica YAML (4 pipeline worker/3 GPU lane), bootstrap e capabilities. PipelineGen audit perf 04 e risoluzione 02/10: pre-deploy 675/1013 render ripetuti su 338 clip, gap GPU e precedente OOM; post-deploy solo readiness 3/3 a riposo. Una clip riusata con parametri diversi NON è automaticamente un cache hit.
## Procedura
1. Baseline 1/2/3 lane con lo stesso lotto deterministico e cache fredda/calda separata. Registrare per lane GPU busy, VRAM peak, RSS, CPU, prep/stage, queue vs execution, encode, socket stall, artifact storage; includere snapshot durante PrepareJob, ASR/embedding/Ollama se co-residenti. Usare configurazione esplicita versionata e stesso profilo.
2. Verificare global admission e budget VRAM effettivo per tutti i daemon, inclusi drop-in e servizi residenti; evitare doppia prenotazione o oversubscription. Se 3 non regge, abbassare slot dichiarati e producer insieme; niente fallback CPU silenzioso.
3. Tracciare render key e reason cache miss su due episodi con placement ripetuti. Identità deve includere byte sorgente, source window/frame grid, plan normalizzato, lingua/cue/font, effetti, renderer/encoder revision e profilo. Riusare solo artifact verificato con HEAD/sha, singleflight per key nel componente che ne possiede la cache. Non inventare una seconda cache nel worker se producer è authority.
4. Provare fault injection: un daemon stall/OOM in staging, cancel, queue lease, artifact già presente, versione diversa, file mancante. Retry solo lavoro necessario; nessuna duplicazione di completamento. Coordinare ticket readiness per-socket.
## DoD
Report A/B/C con p50/p95 wall/frame, lane utilization, cache hit per equivalenza effettiva, VRAM peak sotto budget, zero OOM/lease scadute e parity dei frame/codec. Scelta 2/3 lane basata su throughput misurato e qualità; riusare test esistenti, rollback documentato. Non riaprire native AVCC remux già implementato senza prova regressione.

---

# 06 — [P1] Certificazione lane effettive, cache e throughput sotto carico

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** RenderingGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report concurrency=2 nonostante 3 lane configurate; renderinggen/config.yaml:12–15 e bootstrap.go:144–149 mostrano 3 lane e spread IPC. Commento config:57–65 obsoleto; #2 verifica capability per daemon, #3 già copre lane/cache. Non assumere che 3 lane siano attive o vantaggiose.
## Implementazione
1. Annotare a startup versione binari, config risolta redatta, GPU slots Producer, pipeline_workers, gpu_lanes, socket_count, readiness individuale e semaforo effettivo. Separare GPU lane, CPU prep/post, longform lane e render_concurrency per richiesta; identificare in quale gate si ferma il terzo job.
2. Strumentare claim, prepared/ready, admission wait, socket selection, render/encode/verify/publish, queue/release per lane. Tracciare active GPU count per device; confrontare job simultanei dall'inizio/fine timestamp reali.
3. Dopo budget VRAM (ticket 05) fare A/B 1,2,3 lane su 12 episodi equivalenti, run isolati e wave, effetti identici, cold/warm e stessi asset, registrando cache hit per content+recipe+output identity. Testare saturazione e fairness tra clip e longform; evitare starvation/prefetch eccessivo.
4. Se bottleneck Producer slots correggere source of truth di config e reconciliation e fail readiness su mismatch; se socket non sano escluderlo (non dichiarare capacità fittizia); se memoria, adattare concorrenza senza riavviare job. Aggiornare commenti YAML e template deploy.
5. Cache cross-episodio: chiave include source SHA, finestra, effect/params, tempo/seed, subtitles, binario/profile e avcC desiderato; certificare bytes e versioni su hit, LRU e lease. Singleflight equivalente, niente falso riuso visivamente diverso.
## Accettazione
- Report 1/2/3 lane: throughput totale, P95 stage/queue, VRAM headroom, per-socket busy, hit ratio e mismatch; 3 solo se migliora throughput e non degrada error rate rispetto a 2, altrimenti documentare 2.
- Ripetere restart, cancel, socket unavailable, cache cold e corruption; nessuna doppia esecuzione o falso successo. Rollback a limite 2/1 e cache namespace precedente.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/RenderingGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/06-lane-throughput-cache.md) (branch di documentazione, non produzione).
