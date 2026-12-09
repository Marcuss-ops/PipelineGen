# 11 — Contesa fra produzione e job di manutenzione

**Priorità:** P1 (attesa Ollama, CPU, I/O)
**Stato:** APERTO
**File:** `internal/app/modules/lifecycle/maintenance.go`
**Evidenza storica:** 35 job `asset.text.materialize` attivi durante una
produzione; attesa Ollama 30,7 s (ticket 09 di
`pipeline-speed-optimization-2026-12-02`).

## 1. Cosa esiste già

`maintenanceWindowCorrelation()` deduplica i job di manutenzione per finestra
temporale. La deduplicazione dei timer **non** va reimplementata.

Resta da verificare la contesa effettiva fra lavoro in primo piano e
background. L'audit propone di usare le priorità e i gate di ammissione
esistenti, non un secondo scheduler.

## 2. Modello desiderato

| Classe | Esempi | Trattamento |
|---|---|---|
| Produzione prioritaria | script generation, TTS, rendering GPU | risorse riservate in base al carico |
| Lavoro differibile | re-indexing, traduzioni catalogo, cleanup, backup | budget limitato o esecuzione differita |

La manutenzione deve avere una finestra massima di differimento per non
provocare starvation o accumulo di dati.

## 3. Soluzione completa

### Fase A — Misurare la contesa

Aggiungere (o usare se esiste) un campione periodico:

```text
foreground_active_jobs
background_active_jobs
ollama_inflight
ollama_wait_ms_p50/p95
cpu_load_1m
```

Persistire in `run_observability` o nella telemetria esistente. Non creare una
nuova suite di monitoraggio permanente.

### Fase B — Gate di ammissione

Nel punto in cui un job di manutenzione viene accodato:

```go
if gate.ForegroundActive() >= gate.MaxForegroundBudget() {
    return job.DeferredAfter(now.Add(gate.MaxDeferral()))
}
```

Regole:

- se `foreground_active_jobs > 0`, i job differibili vanno in `DEFERRED`;
- il differimento massimo è una costante configurabile (es. 30 min);
- allo scadere, il job viene ammesso anche con produzione attiva, ma con
  concorrenza ridotta (es. 1);
- le traduzioni che usano Ollama condividono lo stesso gate;
- i backup hanno una finestra dedicata e non competono con il render.

### Fase C — Priorità Ollama

Il client Ollama deve avere:

- una coda per classe (foreground/background);
- `foreground` servita prima;
- un limite di concorrenza per classe;
- timeout e retry distinti.

Non serve un broker: basta una coda in-process con priorità e un semaforo.

### Fase D — Starvation

Un test deve simulare 60 minuti di produzione continua e verificare che:

- nessun job differibile resta in coda oltre `MaxDeferral`;
- i backup vengono eseguiti almeno una volta nella finestra;
- il render non supera il budget di attesa.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Produzione attiva + 35 job testo | job differiti, non 35 concorrenti |
| Attesa Ollama foreground | p95 entro il budget |
| Dopo `MaxDeferral` | almeno 1 job background ammesso |
| Backup | eseguito nella finestra |
| Nessuna starvation | coda background non cresce senza limite |

## 5. Comandi di verifica

```bash
cd refactored
go test ./internal/app/modules/lifecycle/ -count=1
go test ./internal/capabilities/jobs/ -run 'Test.*Maintenance|Test.*Defer' -count=1 -v
```

Misura live:

```bash
scripts/with-velox-auth bash -c \
  'curl -sS "$VELOX_BASE_URL/api/artlist/job-consumer" | head -c 500'
admin job-timings --project <p> --last 5
```

## 6. Rischi e rollback

- **Rischio:** il differimento blocca un job di manutenzione necessario.
  Mitigazione: `MaxDeferral` e ammissione a concorrenza 1 allo scadere.
- **Rischio:** il gate misura male il foreground e differisce troppo.
  Mitigazione: metrica e log; il gate è configurabile.
- **Rollback:** disattivare il gate e tornare alla coda attuale.

## 7. Dipendenze

- Misura live sul host di produzione.
- Ticket 10 per distinguere attesa da polling.
