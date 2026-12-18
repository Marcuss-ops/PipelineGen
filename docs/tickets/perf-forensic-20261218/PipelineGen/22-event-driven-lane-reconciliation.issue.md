# PipelineGen #133 — [P1] Longform lane: misurare 1 vs 2 concorrenti e eliminare attese senza saturare GPU/TTS

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/133

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:02Z

## Evidenza
Al commit c7c399c2d il ticket `docs/tickets/risoluzione-20261216/01-P1-lane-longform-capacity-1.md` è APERTO: 546,8 min attesa contro 362,9 min esecuzione sui 15 successi del 16/12. Storico negativo con tre longform concorrenti. RenderingGen a615af4 porta le lane GPU a 3, ma questo non prova capacità per 3 longform. Il nuovo claim aging/retry sweep è già committato: non riscriverlo.
## Procedura
1. Baseline a 1 lane su due payload riproducibili, stessi asset e profili, separare cache fredda/calda; registrare queue, wall, TTS, Ollama, GPU utilization/VRAM, lease, DB busy, render cache.
2. Verificare `internal/platform/config/jobs.go`, `internal/capabilities/scripts/jobs/longform_lane.go`, wiring e effective config. Test admission 2 slot, terzo deferred e wakeup dopo rilascio, cancel e restart. Usare configurazione esplicita solo dopo drain e check build SHA.
3. Ripetere a 2 lane su identico fixture, verificare overlap TTS e occupazione GPU senza moltiplicare tentativi; controllare i claim stale e il nuovo requeue sweep. Se necessario migliorare wakeup/event-driven sullo scheduler esistente, niente secondo scheduler.
4. Soglie proposte dal ticket sorgente: throughput >=1.5x, wall per episodio <=1.15x, nessun OOM/429/lease scaduto, secondo start <2min se slot libero. Se non passa, tornare a 1 e documentare risorsa saturante. Non alzare a 3 senza terzo A/B.
## Chiusura
`go test ./internal/capabilities/scripts/jobs/... -run TestLongform -count=1`, tabella misure e job IDs, build/config hash e rollback verificato. Nessuna produzione massiva prima della certificazione. Collegare risoluzione 01/02/10/14, non duplicare fix già fatti.

---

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

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/22-event-driven-lane-reconciliation.md) (branch di documentazione, non produzione).
