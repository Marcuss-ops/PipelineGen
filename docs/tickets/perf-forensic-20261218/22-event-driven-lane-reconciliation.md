# 22 — [P1] Scheduling longform: certificare wake-up event-driven e fallback anti-storm

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report 17.488 deferral il 16/12, 5s polling, poi mitigazione 60s e 2 lane. internal/platform/config/jobs.go:239–244 ha già default 60 e commenta LongformLane.SetOnRelease; doc perf-max-speed-audit-20261216/06 dichiara deploy RequeueDueRetries atomico, singolo sweeper, RequeueDeferredLongform e slim events. config.example.yaml:319 contiene ancora 5. Non riscrivere feature esistente senza riprodurre gap. #133 già aperto.
## Implementazione
1. Verificare binario/config/env risolti e log della wave 17/12: occupancy, deferred rows e causa, requeue reason, claim-to-start lag, attempts per job, DB writes/WAL; distinguere coda reale da busy polling e retry non-lane.
2. Audit claim/requeue atomico e SetOnRelease firing: transizione condizionale RETRY_WAIT→QUEUED per motivo specifico e revision/lease, notificare scheduler dopo commit. Non riattivare CANCELLED/RUNNING/altre attese. Se più istanze, evento durable o notifier cross-process/outbox; fallback singolo sweeper bounded 60s con jitter, nessun loop per job. Correggere config.example.yaml e doc se divergenti.
3. Misurare fairness/heavy/light priority, evitare risveglio indiscriminato di tutte le righe per slot singolo (thundering herd); claim/admission limitato al numero slot realmente rilasciati, ordinamento stable + starvation cap, backlog spill. Event coalescing e metrics counters, non event DB ad ogni deferral.
4. Coordinare con RenderingGen ticket 05/06: test longform 1 vs 2 con 1/2/3 GPU lane sostenibili, scelta su throughput e p95 queue+wall, non singolo job. Capacity resta prudente finché VRAM budget certificato.
## Accettazione
- Con 31 job e una lane, slot release porta prossimo eligible a claim senza attesa del timer (target p95 <1s locale), no 17k DB attempts; simulate missed wakeup/restart con fallback <=60s+poll budget, cancel/retry race, concurrent release e due writer.
- Zero doppie claim/lost wakeup, bounded writes (~O(completamenti), non O(depth×tempo)), misure WAL/claim p95, nessuna starvation. A/B su wave reale senza aumento OOM.
- Rollback al default prudente 60s, 1 longform; non riportare polling a 5s per risolvere lag. Retention/ticket 01 separati.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/133
