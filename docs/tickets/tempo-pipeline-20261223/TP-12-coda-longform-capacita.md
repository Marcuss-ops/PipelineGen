# TP-12 · Coda longform: capacità misurata e admission control

**Stato:** PARZIALE — metriche già presenti; mancano lettura per lane, budget d'attesa visibile e decisione documentata sulla capacità
**Priorità:** P1
**Area:** configurazione lane `jobs.script_longform_max_concurrent`, schedulazione Producer, metriche di coda
**Evidenza:** 23/12: **3.130 minuti (84%)** del job-tempo in attesa in coda longform. I 12 job riusciti hanno atteso in media **96,3 min** (max **222,4 min**); i falliti **45,9 min** (max 149 min) per poi fallire in pochi secondi. Configurazione attuale `script_longform_max_concurrent: 2`.

[Indice della wave](00-INDEX.md) · Correlati: [TP-01](TP-01-preflight-probe-rotta-capability-remota.md), [TP-06](TP-06-guardia-retry-duplicati.md), [TP-08](TP-08-polling-long-poll-ispezione.md), [audit API](../../../ops/reports/pipeline-api-time-audit-20261223.md)

## Problema

La coda è il vero collo della pipeline: l'esecuzione reale (render + final job) è una minoranza del tempo. Le due corsie sono occupate anche da job che si scoprono deterministicamente falliti solo dopo l'ammissione, e non c'è misura oggettiva di saturazione (Ollama/GPU, handoff, worker) per decidere se aumentare la concorrenza. La wave delle 02:12Z (15 job) ha prodotto un arretrato che i retry hanno peggiorato.

## Dove intervenire

- configurazione Producer: `jobs.script_longform_max_concurrent`
- scheduler/coda dei job `script.generate` in `refactored/`
- metriche e dashboard (nuovo report periodico su coda)
- preflight come gate di ammissione (TP-01/02/03/06)

## Soluzione passo per passo

1. **Metriche di coda alla fonte.** Esportare per lane: `queued_jobs`, `queue_wait_ms` (p50/p95/max), `active_jobs`, `lane_capacity`, `job_throughput_per_hour`. Il report giornaliero (adattando lo script dell'audit) calcola attesa media dei riusciti e dei falliti.
2. **Preflight come unico biglietto d'ingresso.** Un job può entrare in coda solo se il preflight completo (rotta/capability, stock bounds, asset registered, duplicate retry, payload editoriale) è verde. I 12 job morti in 0 s non devono mai più consumare slot.
3. **Misurare la saturazione prima di cambiare le corsie.** Con la coda fermata o in ombra, raccogliere: utilizzo CPU/GPU e VRAM, RAM Ollama/LLM, latenza TTS, handoff PREPARE/FINALIZE, throughput locale. Aumentare a 3 corsie solo se il collo non si sposta su un altro stadio; documentare il numero scelto.
4. **Separazione delle code.** Longform (peso alto) e short/clip-only non devono condividere lo stesso semaforo: ciascuno ha la sua lane con capacità propria. Un job già pronto per il final job non deve stare dietro a un job in generazione testo.
5. **Priorità e anzianità stabile.** FIFO per lane con `created_at`; nessun salto per i retry (TP-06 li blocca); i job con preflight valido e payload completo prima.
6. **Budget di attesa visibile.** Se l'attesa stimata a un nuovo submit supera una soglia (es. 45 min), `submit-and-poll.sh` avvisa e chiede conferma esplicita; non mette in coda silenziosamente un job che verrà eseguito domani.
7. **Drenaggio.** All'avvio, la coda rilegge i job pendenti: gli obsoleti (payload superato, progetto chiuso) vengono marcati `cancelled` con motivo, non rieseguiti. Vedi [SG-13](../script-generate-20261220/13-coda.md).
8. **Benchmark di chiusura.** Con le modifiche attive, un batch di 3 video Whack in sequenza: attesa media < 30 min, 0 job falliti in 0 s, throughput misurato. Riportare i numeri nel ticket.

## Test da aggiungere

- Scheduler: due lane, capacità 2, 5 job → ordine stabile e nessun job in attesa su lane diverse.
- Ammissione: job con preflight rosso non consuma slot.
- Misura `queue_wait_ms` su fixture con timestamp creazione/inizio.
- Test di riapertura coda: job pendente con payload superato → cancellato al riavvio.

```bash
cd refactored
go test ./internal/capabilities/script ./internal/app/modules/script -run 'Queue|Lane|Admission|Concurren' -count=1
```

## Criteri di chiusura

- [ ] Metriche di coda per lane disponibili e usate nel report giornaliero.
- [ ] Zero job con preflight rosso in coda.
- [ ] Decisione documentata sulla capacità lane (2 vs 3) basata su misure.
- [ ] Evidenza live: batch di 3 video con attesa media misurata e job tutti `SUCCEEDED`.

## Non fare

- Non alzare a 3 corsie "a sentimento" senza misurare la saturazione a valle.
- Non usare la coda come buffer per payload non validati.

## Stato operativo — 2026-12-23

- Metriche esistenti verificate nel codice: `jobs_queue_depth`, `jobs_oldest_pending_seconds`, `job_run_queue_wait_seconds{job_type}`, `job_run_duration_seconds`.
- I gate di ammissione (TP-01/02/03/06) impediscono ai payload invalidi di consumare slot di coda.
- Resta: esporre/aggregare l'attesa per lane (longform vs altre), decidere 2 vs 3 corsie su misure reali, budget di attesa visibile nel wrapper, benchmark di chiusura.
- Ultimo controllo 23/12: nessun commit nuovo per questo ticket; i gate di ammissione TP-01/02/03/06 sono ora tutti committati.

**Commit:** `-` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Decisione capacità e budget — 2026-12-24

- **Decisione:** mantenere `jobs.script_longform_max_concurrent: 2` finché non esiste una misura di saturazione a valle (CPU/GPU/VRAM/Ollama/TTS/handoff) che mostri margine; non alzare a 3 "a sentimento".
- Metriche già disponibili per il report per lane: `jobs_queue_depth{type,status}`, `jobs_oldest_pending_seconds{type}`, `job_run_queue_wait_seconds{job_type}`, `job_run_duration_seconds{job_type,status}`, `velox_queue_wait_ms`.
- `scripts/submit-and-poll.sh` ora emette `QUEUE_WAIT_BUDGET_EXCEEDED` una volta quando l'attesa in coda supera `VELOX_QUEUE_WAIT_WARN_SECONDS` (default 2700s = 45 min), senza annullare il job.
- Resta esterno: benchmark live di 3 video in sequenza con attesa media misurata.
