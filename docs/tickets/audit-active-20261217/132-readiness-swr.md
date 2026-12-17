# [P1] Certificare readiness SWR senza falso verde o stampede dopo fallimento

**Baseline:** c7c399c2d. **Stato:** aperto; verifica runtime necessaria.
**Issue:** [#132](https://github.com/Marcuss-ops/PipelineGen/issues/132)

## Evidenza sullo SHA attivo
`c7c399c2d`, `internal/platform/httpserver/transport/health.go:400+`: `readyResponse` serve la risposta positiva scaduta mentre un refresh asincrono è in corso; la risposta HTTP non comunica età/stale. `storeReadyResult` azzera il timestamp quando un probe fallisce, quindi tutti i poll successivi possono riattivare probe costosi in sequenza. Non significa che l'intero fix SWR sia sbagliato: il residuo è il contratto di freshness/fail-closed. L'audit del 16/12 (risoluzione 03/14) documenta 3,3–4,4 s per /ready e un fix già committato.
## Implementazione
1. Test con fake clock e probe controllabile: dopo ultimo OK, far cadere una dipendenza critica; chiamare /ready normale e fresh=true simultaneamente, misurare finestre di falso verde e invocazioni. Esporre `probe_checked_at`, `probe_age_ms`, `stale`, `refresh_inflight`, `last_failure` senza confondere le condizioni live (build/handoff/admission).
2. Definire hard max stale esplicito, non superiore al budget di sicurezza concordato; dopo tale limite attendere un probe con deadline o 503. Fresh=true deve ottenere un risultato fresco o 503, mai un vecchio OK. Non consentire submit/deploy basati solo su una risposta stale.
3. Per errore di probe conservare stato failure e retry_not_before breve con jitter e singleflight; evitare sia 60 s di falso rosso sia cascata di probe. Separare timeout transitorio da indisponibilità confermata, senza degradare a OK.
4. Aggiungere metriche probe_count, age, cache hit/stale, latency e refresh errors; documentare il contratto e aggiornare client submit-and-poll.
## Test e chiusura
`go test -race ./internal/platform/httpserver/transport/... -count=1`; burst di 100 poll con cache scaduta, cancel, timeout, fail→recover e fresh. Prova post-deploy con /ready e /ready?fresh=true, senza bypass revision; p95 cache hit <100ms come obiettivo, zero stale oltre limite e nessun invio su readiness critica fallita. Rollback: ripristinare probe sincrono, non disabilitare guardie.
