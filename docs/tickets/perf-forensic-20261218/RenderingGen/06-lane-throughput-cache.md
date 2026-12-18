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

## Tracciamento
https://github.com/Marcuss-ops/RenderingGen/issues/3
