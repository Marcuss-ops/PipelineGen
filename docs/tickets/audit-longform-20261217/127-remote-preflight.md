# [P1] Preflight remoto: separare capability assente da timeout e rendere retry idempotente

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#127](https://github.com/Marcuss-ops/PipelineGen/issues/127)

## Evidenza
`MEDIA_PREFLIGHT` ha restituito `REMOTE_CAPABILITY_MISSING` con `context deadline exceeded` durante lettura inventory worker. Il job è classificato configuration anche quando la capability non è stata osservata. Ripetuti submit manuali e bypass revisione server hanno seguito l'incidente.
## Soluzione
1. Definire stati inventory available / confirmed_missing / unavailable / stale. Timeout, DNS, HTTP 5xx e disconnessioni devono essere transitori; capability assente soltanto con inventario valido e versione compatibile.
2. Applicare deadline per tentativo, backoff con jitter, budget totale e circuit breaker; conservare reason, remote endpoint logico, age inventory, correlation e attempt. Non far passare il gate su cache scaduta; readiness deve esporre stato degradato distinto.
3. Retry dello stesso job/attempt lineage con payload hash stabile, niente nuovo episodio o chiave arbitraria. Se lease persa, riconciliare il job remoto prima di creare altro lavoro. Collegare issue #114 per handoff, senza duplicare il fix di pubblicazione.
4. Contratto condiviso con Master: codici macchina e retryability; test di compatibilità tra release e feature flags.
## Test/chiusura
Server finto con timeout, 503, inventory mancante, inventory sano dopo retry, capability davvero assente, cancel in backoff e riavvio. Verificare che solo l'assenza confermata sia errore permanente; zero job duplicati dopo fault injection; log e metriche separati.
