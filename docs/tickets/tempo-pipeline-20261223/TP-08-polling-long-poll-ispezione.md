# TP-08 · Long-poll e strumento unico d'ispezione al posto del polling manuale

**Stato:** PRONTO (codice+test; live metriche da misurare)
**Priorità:** P1
**Area:** polling final job (`remotejob.Poll`, `remote_final_job.go`), `scripts/submit-and-poll.sh`, strumenti operativi in `ops/tools/`
**Evidenza:** 23/12: **385 `GET /api/v1/jobs/{id}`**, ~32 per job, con ~25 s di long-poll lato Master. Nella sessione agente: **32,3 minuti** di `sleep 180/240` in 12 chiamate bash, 167 grep e 81 script Python usa-e-getta.

[Indice della wave](00-INDEX.md) · Correlati: [TP-10](TP-10-stato-prefetch-journal-stale.md), [TP-12](TP-12-coda-longform-capacita.md)

## Problema

Due poller indipendenti, entrambi manuali:
1. il client Producer interroga il final job del Master con GET ripetute ravvicinate (~32 per job) invece di usare un long-poll;
2. l'operatore (o l'agente) lancia `sleep 180; curl ...` in loop, consumando ~25% del wall-clock della sessione e non vedendo nulla tra un poll e l'altro. In assenza di uno strumento di ispezione unico, ogni controllo diventa una raffica di grep/python improvisati con output destrutturato.

## Dove intervenire

- [`client.go`](../../../internal/platform/remotejob/client.go) — `Poll`
- [`remote_final_job.go`](../../../internal/app/modules/script/remote_final_job.go) — attesa del final job
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh) — già polla il job locale; va esteso al final job
- nuovo strumento `ops/tools/job_inspect.py` (o equivalente Go) per ispezione job/coda/asset in un colpo

## Soluzione passo per passo

1. **Long-poll lato Master.** Aggiungere `?wait=25s` (o header `Prefer: wait=25`) sugli endpoint di stato job: la risposta arriva quando lo stato cambia o allo scadere del timeout, con `200` + stato o `304`/`204` se invariato. Il Master non deve tenere occupata una goroutine per richiesta senza limite: usa un notifier interno con broadcast e timeout massimo 25 s.
2. **Client `Poll` con long-poll.** `remotejob.Client.Poll` passa `wait=25s` e considera il timeout del server un "nessun cambiamento", non un errore. Solo errori di trasporto reali sono retryable. Backoff esponenziale piccolo (1→2→5 s) sugli errori.
3. **Una sola attesa nel Producer.** `AttachFinalJobForDelivery` deve usare il nuovo `Poll` e un context cancellabile; `waitToCompletion=false` per una modalità asincrona. Metriche: `final_job_poll_requests_total`, `final_job_wait_ms`, `final_job_poll_errors_total`.
4. **`submit-and-poll.sh` come unico entrypoint.** Deve stampare una riga di stato leggibile a ogni transizione (job padre: stato/fase/%); al passaggio al final job mostra job remoto, SHA, phase; alla fine stampa Drive ID/URL e SHA-256. Niente `sleep` fisso: usa l'endpoint long-poll del Producer (o `curl --max-time 30` sul long-poll). In caso di errore terminale esce non-zero con il codice typed.
5. **Strumento d'ispezione unico.** `ops/tools/job_inspect.py --job <id>|--project <p>|--since <ts>` che in una chiamata produce: stato, fase, % progresso, coda/attesa, ultime righe journal, asset mancanti, reason bloccante, SHA/Drive. Gli operatori e gli agenti smettono di comporre grep a mano; i ticket e le sessioni citano l'output dello strumento.
6. **Meno rumore nei log.** I log di attesa devono essere una riga per transizione, non una per poll.
7. **Verifica del risparmio.** Misurare prima/dopo su un job reale: GET per job da ~32 a ≤ 2–3; minuti di `sleep` in sessione a 0.

## Test da aggiungere

- Fake server con long-poll: `Poll` riceve il cambio di stato in una sola richiesta; timeout senza cambio → ritenta senza errore.
- Server che risponde 404/500 → errore classificato, nessun loop infinito.
- Cancellazione context durante il long-poll → ritorno immediato.
- `submit-and-poll.sh` con server fake: stampa transizioni, esce 0 solo a consegna effettiva.
- `job_inspect.py` su fixture JSON: output completo e deterministico.

```bash
cd refactored
go test ./internal/platform/remotejob ./internal/app/modules/script -run 'Poll|LongPoll|Wait' -count=1
python3 ops/tools/job_inspect.py --help
```

## Criteri di chiusura

- [ ] Un job che attraversa il final job usa ≤ 3 richieste di stato (prima ~32).
- [ ] Nessun `sleep` fisso nel polling di produzione né nella procedura operativa.
- [ ] `job_inspect.py` copre stato, coda, blocco, asset, SHA/Drive.
- [ ] Evidenza live: metriche `final_job_poll_requests_total` prima/dopo su un job reale.

## Non fare

- Non aumentare il timeout del long-poll oltre 30 s (proxy e bilanciatori chiudono prima).
- Non tenere il long-poll senza context/timeout: il worker non deve restare appeso a un job cancellato.

## Stato operativo — 2026-12-23

- `velox poll` ora usa il long-poll leggero `GET /api/jobs/{id}/status?wait=25s&since_revision=N` (`veloxclient.GetJobStatusLongPoll`), con fallback a `/full` sugli build vecchi; test in `pkg/veloxclient/job_status_longpoll_test.go` e `cmd/velox`.
- Aggiunto lo strumento unico `ops/tools/job_inspect.py` (job/progetto, stato, coda, blocco, prefetch, final job, delivery, eventi) con test `ops/tools/tests/test_job_inspect.py` e verifica live su job reale.
- `submit-and-poll.sh` già usa `/status?wait=25s`.
- `job_inspect.py --probe-metrics` legge anche `ffprobe_probe_total{cache}`, `ffprobe_probe_seconds_{sum,count}`, `ffprobe_inflight`, `video_certificate_cache_entries` da `/metrics` (commit `1d7d3812e`, test `parse_probe_metrics` + render).
- Resta: misurare `GET`/job dopo il deploy (atteso ≤3).

**Evidenza live 2026-12-24 (server `d4daf1113`):** il binario distribuito include il long-poll CLI e `job_inspect.py --probe-metrics` (`006e00008`, `1d7d3812e`). Resta la misura dell'attesa residua su un job reale.

**Commit:** `006e00008` + `1d7d3812e` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok. Test Python `ops/tools/tests/test_job_inspect.py` 4 passed.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Long-poll osservato in produzione nei log (`GET /api/jobs/:id/status?wait=25s&since_revision=N`).
- Sui canary del 24/12 il wrapper ha emesso 4–6 richieste di stato per job (job<60s), non ancora ≤3 su un job che attraversa il final job remoto.
- `job_inspect.py` disponibile e testato; `--probe-metrics` operativo. Criterio ≤3 richieste ancora da misurare su un job finale lungo.

### Misura 2026-12-24 (job heavy verbatim)

- `job_1798098609931913442_29653c17` (3m25s): 11 richieste `GET /api/jobs/:id/status` (tutte long-poll `wait=25s`).
- `job_1798098610287116470_da2ad4d3` (2m45s): 15 richieste `GET /api/jobs/:id/status`.
- Anche con long-poll la soglia ≤3 richieste/job **non è ancora rispettata** su job di pochi minuti che attraversano il final job: resta aperto.
