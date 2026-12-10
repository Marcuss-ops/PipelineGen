# 29 — C12: pausa cieca di 60 s tra un longform e il successivo

**Stato:** fatto nel repository (cadenza 5 s). L'handoff esatto è documentato
come estensione.

## Sintomo

Quando un `script.generate` longform finiva e chiamava `Release()`, il job in
attesa restava fermo fino a 60 s (`ScriptLongformRetrySeconds`). Il semaforo
era libero ma nessuno riprovava.

## Causa

`internal/capabilities/scripts/jobs/longform_lane.go` è un semaforo
process-wide; un job che non ottiene lo slot non attende (non deve tenere il
lease) ma restituisce `job.DeferredAfter(60s, ...)`. Il deferral viene
persistito in `jobs.deferred_until` e `RetryDue` (`scheduling/retry.go`)
rispetta quell'istante. `Release()` non può “svegliare” la riga: non ha né il
repository né l'id del job.

## Fix applicato

- `ScriptLongformRetrySeconds` default 60 → **5** in
  `internal/platform/config/jobs.go`, con commento sul perché.
- `config.yaml`: `jobs.script_longform_retry_seconds: 5`.
- La cadenza è ora “riprova tra 5 s”, che è il massimo che si può fare senza
  riscrivere `deferred_until`.

## Estensione per l'handoff immediato (se serve)

Serve un port, non un canale locale:

1. `LongformLane` espone `OnRelease(func())` e `Release()` lo invoca.
2. Il wiring passa una callback che chiama
   `JobRepository.PromoteDeferred(ctx, reason)` — una query che porta a `now`
   i `deferred_until` dei job accodati sulla lane.
3. Il worker che dorme su `sleepBackoff` viene svegliato dal
   `QueueNotifier.Broadcast()` già esistente.

Senza il punto 2 il broadcast è inutile: `RetryDue` continuerebbe a rifiutare
il job. Per questo il fix attuale è la cadenza, non un wake che sembrerebbe
funzionare ma non cambierebbe nulla.

## Verifica

```bash
cd refactored && go test ./internal/capabilities/scripts/jobs/ -run Longform -v
```

Test atteso: due job longform, il secondo deferito, `Release()` del primo,
il secondo ammesso entro ~5 s (non 60).

## Rollback

Riportare `script_longform_retry_seconds` a 60. Nessun effetto sulla
correttezza: cambia solo la latenza di handoff.
