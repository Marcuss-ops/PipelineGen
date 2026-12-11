# 05 — Il Master va in loop su contratto invalido invece di fallire

**Data:** 2026-12-11
**Priorità:** P0 (job fermi 17–62 minuti e lane longform occupata)
**Area:** `VeloxEditiingg/DataServer/internal/grpcserver/preparation_gate.go`,
`handler_placement.go`
**Stato:** `RISOLTO-CODICE` su `origin/main`, integrato in
`integration/20261211`; deploy 51 `APERTO`.

## Aggiornamento 2026-12-11 — verifica sul sorgente

```text
DataServer/internal/grpcserver/preparation_gate.go:417
  return pg.rejectInvalidContract(ctx, candidate, "TASK_CONTRACT_INVALID", err)
```

Il gate valida il contratto prima della coda e rifiuta con un codice
strutturato; non c'è più il percorso che attendeva il timeout. Il fix è in
`origin/main`, quindi il branch di integrazione lo contiene senza cherry-pick.
Residuo: la prova live (job invalido terminale in < 1 s) richiede il Master
deployato.

## 1. Sintomo

Quando `taskContract.Validate(spec)` fallisce, il Master restituisce
`PreparationWaiting` e il placement continua a riprovare. Il job resta
`RUNNING` per decine di minuti, la lane longform è occupata e il log ripete
`GRPC_PLACEMENT_FAILED` ogni circa 10 secondi. Alla fine il job viene chiuso
`CANCELLED` con errore vuoto.

Esempio reale:

```text
video.assemble.copy.v1: invalid compiled render plan:
video_tracks[0].segments[29]: source_range_out_of_bounds
(expected source_in_us + source_duration_us <= 3333334, observed 0 + 3791666)
```

Job `run_0021e023…` è rimasto fermo **62 minuti**; `run_b41784ce…` 17 minuti;
`run_c26646cc…` 14 minuti.

## 2. Evidenza verificata

- `preparation_gate.go:412-414`:

```go
if err := taskContract.Validate(spec); err != nil {
    return PreparationWaiting, fmt.Errorf("preparation gate: task contract rejected: %w", err)
}
```

- `handler_placement.go:226` tratta `PreparationWaiting` come `blocked` e
  rimette il candidato in coda, senza distinguere un errore transitorio da
  un contratto deterministicamente invalido.
- DB: 1 job con l'errore esatto e 3 job con la stessa classe di durata.

## 3. Causa

`PreparationWaiting` è usato per due significati diversi:

1. "asset non ancora pronti, riprova" (transitorio);
2. "il contratto è invalido" (deterministico, non riproverà mai).

Il secondo caso deve essere un fallimento immediato e tipizzato, non un
attesa. Il log ogni 10 s non è un retry utile: consuma lane e nasconde
l'errore all'operatore.

## 4. Procedura completa

### Passo 1 — Aggiungere una decisione di rifiuto

File: `DataServer/internal/grpcserver/preparation_gate.go`.

- Aggiungere `PreparationRejected` all'enum `PreparationDecision`.
- Restituire `PreparationRejected, fmt.Errorf("preparation gate: task contract rejected: %w", err)`
  quando `Validate` fallisce con un errore deterministico (contratto, schema,
  range, firma video), non quando il payload non è ancora leggibile.
- `EnsurePrepared*` restituisce già `(PreparationDecision, error)`: il secondo
  valore trasporta il messaggio esatto, senza cambiare la firma.

Classificazione minima:

| Errore | Codice |
|---|---|
| `source_range_out_of_bounds` | `SOURCE_RANGE_OUT_OF_BOUNDS` |
| `invalid compiled render plan` | `INVALID_COMPILED_PLAN` |
| decode/JSON malformato | `TASK_PAYLOAD_DECODE_FAILED` |
| asset mancante non ancora risolto | `PreparationWaiting` (resta transitorio) |

### Passo 2 — Fallire il task nel placement

File: `DataServer/internal/grpcserver/handler_placement.go`.

**L'ordine dei controlli è parte del fix.** Oggi il codice fa
`if err != nil { log; return }` prima dello `switch`, quindi un errore di
contratto finirebbe nel ramo di log e il task resterebbe `READY` per sempre.
Gestire `PreparationRejected` **prima** del controllo generico:

```go
decision, err := gate.EnsurePreparedWithReservations(ctx, workerID, candidate, cachedReservations)
if decision == PreparationRejected {
    reason := "preparation gate rejected task contract"
    if err != nil {
        reason = err.Error()
    }
    if failErr := h.taskRepo.Fail(ctx, candidate.TaskID, reason, candidate.Revision); failErr != nil {
        logGRPCf(ctx, logging.LevelError, logging.CodeGRPCPlacementFailed,
            "[PLACEMENT] fail task after contract rejection worker=%s task=%s: %v",
            workerID, candidate.TaskID, failErr)
        return
    }
    if failErr := h.jobsRepo.Fail(ctx, candidate.JobID, reason); failErr != nil {
        logGRPCf(ctx, logging.LevelError, logging.CodeGRPCPlacementFailed,
            "[PLACEMENT] fail job after contract rejection worker=%s job=%s: %v",
            workerID, candidate.JobID, failErr)
    }
    return
}
if err != nil {
    logGRPCf(ctx, logging.LevelError, logging.CodeGRPCPlacementFailed, "[PLACEMENT] preparation gate check failed worker=%s task=%s: %v", workerID, candidate.TaskID, err)
    return
}
```

Poi lo `switch` gestisce solo i casi normali:

```go
case PreparationReady, PreparationNotRequired:
    // claim consentito
case PreparationWaiting, PreparationExpired:
    blocked = true
}
```

Usare i writer canonici già presenti su `Handler`: `h.taskRepo.Fail`
(`taskgraph.Writer`, che registra `task_attempts` e l'evento del task) e
`h.jobsRepo.Fail` (`jobs.Writer`, che scrive `jobs.error`, `completed_at` e
`job_events`). Non scrivere SQL a mano. Il task deve passare a `FAILED` e il
job padre deve ricevere lo stesso errore nel `jobs.error`.

### Passo 3 — Propagare al job e al Producer

- Il job padre non deve restare `RUNNING` quando il task è terminale:
  `h.jobsRepo.Fail(ctx, candidate.JobID, reason)` va chiamato nello stesso
  punto del fallimento del task (un errore "job già terminale" non è un
  fallimento del gate).
- `/api/v1/jobs/{id}` deve restituire:
  `error_code=SOURCE_RANGE_OUT_OF_BOUNDS`,
  `error="video_tracks[0].segments[29]: ..."`,
  `completed_at` non nullo.
- Il Producer deve smettere di pollare appena vede `FAILED` (ticket 06).

### Passo 4 — Test

1. Unit `preparation_gate`: contratto invalido → `PreparationRejected`, non
   `PreparationWaiting`.
2. Unit `handler_placement`: `PreparationRejected` → `taskRepo.Fail` e
   `jobsRepo.Fail` chiamati una volta, candidato non riaccodato.
3. Integrazione: job con `source_range_out_of_bounds` → `FAILED` in <1 s dal
   primo `Validate`; `completed_at` valorizzato; lane libera.
4. Regressione: asset non ancora pronto → resta `PreparationWaiting` e il
   retry funziona.

## 5. Verifica

```bash
cd VeloxEditiingg/DataServer
go test ./internal/grpcserver/ -run 'Preparation|Placement' -count=1
```

Live: inviare un payload con una finestra oltre la durata dell'asset e
misurare il tempo tra submit e `FAILED`. Deve essere <1 s, con il campo
esatto nel messaggio.

## 6. Criteri di accettazione

- [ ] Un contratto invalido produce `FAILED`, mai `PreparationWaiting`.
- [ ] Il job riporta il path esatto (`video_tracks[0].segments[N]`).
- [ ] La lane longform è libera subito dopo il fallimento.
- [ ] Un asset non pronto continua a usare l'attesa transitoria.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Un `PreparationRejected` troppo largo può fallire job che sarebbero
  guariti con un retry: classificare solo gli errori deterministici e
  lasciare `PreparationWaiting` per decode/asset mancante.
- Il fallimento deve essere atomico: task, job e `completed_at` nella stessa
  transazione, altrimenti il Producer vede uno stato e il DB un altro.
