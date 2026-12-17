# [P1] Longform lane: misurare 1 vs 2 concorrenti e eliminare attese senza saturare GPU/TTS

**Baseline:** c7c399c2d. **Stato:** aperto; verifica runtime necessaria.
**Issue:** [#133](https://github.com/Marcuss-ops/PipelineGen/issues/133)

## Evidenza
Al commit c7c399c2d il ticket `docs/tickets/risoluzione-20261216/01-P1-lane-longform-capacity-1.md` è APERTO: 546,8 min attesa contro 362,9 min esecuzione sui 15 successi del 16/12. Storico negativo con tre longform concorrenti. RenderingGen a615af4 porta le lane GPU a 3, ma questo non prova capacità per 3 longform. Il nuovo claim aging/retry sweep è già committato: non riscriverlo.
## Procedura
1. Baseline a 1 lane su due payload riproducibili, stessi asset e profili, separare cache fredda/calda; registrare queue, wall, TTS, Ollama, GPU utilization/VRAM, lease, DB busy, render cache.
2. Verificare `internal/platform/config/jobs.go`, `internal/capabilities/scripts/jobs/longform_lane.go`, wiring e effective config. Test admission 2 slot, terzo deferred e wakeup dopo rilascio, cancel e restart. Usare configurazione esplicita solo dopo drain e check build SHA.
3. Ripetere a 2 lane su identico fixture, verificare overlap TTS e occupazione GPU senza moltiplicare tentativi; controllare i claim stale e il nuovo requeue sweep. Se necessario migliorare wakeup/event-driven sullo scheduler esistente, niente secondo scheduler.
4. Soglie proposte dal ticket sorgente: throughput >=1.5x, wall per episodio <=1.15x, nessun OOM/429/lease scaduto, secondo start <2min se slot libero. Se non passa, tornare a 1 e documentare risorsa saturante. Non alzare a 3 senza terzo A/B.
## Chiusura
`go test ./internal/capabilities/scripts/jobs/... -run TestLongform -count=1`, tabella misure e job IDs, build/config hash e rollback verificato. Nessuna produzione massiva prima della certificazione. Collegare risoluzione 01/02/10/14, non duplicare fix già fatti.
