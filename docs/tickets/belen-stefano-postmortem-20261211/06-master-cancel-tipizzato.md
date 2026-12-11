# 06 — `CANCELLED` muto e riconciliazione lenta

**Data:** 2026-12-11
**Priorità:** P1 (52 minuti di polling a vuoto e diagnosi impossibile)
**Area:** `VeloxEditiingg/DataServer/internal/handlers/server/pipeline/job_cancel.go`,
`enqueue_persistence.go`, store `jobs`
**Stato:** `RISOLTO-CODICE` upstream + adapter locale, integrato in
`integration/20261211`; deploy 51 `APERTO`.

## Aggiornamento 2026-12-11 — verifica sul sorgente

`CancelCommand{Reason, Source, Actor}` è il contratto canonico e
`CancelWithSource` persiste `cancel_reason` e `cancel_source` con
`COALESCE(NULLIF(...))`, quindi un retry non cancella il motivo già scritto.
Il branch locale aggiunge `CancelWithReason` come adapter sopra
`CancelWithSource`: un solo percorso di scrittura, motivo obbligatorio.
Residuo: prova live di un `CANCELLED` con motivo visibile in API.

## 1. Sintomo

Il Producer ha pollato per **52 minuti** un remote job già morto (1.428 poll).
La risposta era:

```json
{"status":"CANCELLED","error":""}
```

Nessun `cancel_reason`, nessuna indicazione se il cancel fosse:

- una deferral della lane longform (18 job);
- un worker shutdown (1 job);
- un asset preparation failure (2 job con `CANCELLED` vuoto);
- un cancel esplicito dell'operatore.

Inoltre un job è rimasto `RUNNING` con `NO_ERROR_CODE` e
`status=UNKNOWN_STAGE` (1 job), quindi la riconciliazione non aveva ancora
allineato lo stato del run.

## 2. Evidenza verificata

- `job_cancel.go` chiama `Writer.Cancel(ctx, jobID, "cancelled by job owner", -1)`
  ma la risposta di `GET /api/v1/jobs/{id}` espone solo `error_message`.
- `enqueue_persistence.go:578` mappa `CANCELLED` → `job_cancelled` senza
  motivo.
- DB: 28 `CANCELLED` nella wave, di cui 2 con errore remoto vuoto e 1 con
  `NO_ERROR_CODE`.
- I 18 `CANCELLED` da lane busy hanno un motivo utile nel campo `error`, ma
  non sono distinguibili da un cancel esterno.

## 3. Causa

1. Il modello `jobs` non ha campi per `cancel_reason`, `cancel_source`,
   `cancelled_by`, `cancelled_at`.
2. Il cancel remoto del worker non propaga il motivo; il Master lo tratta
   come stato terminale senza classificazione.
3. La riconciliazione tra `future_asset_plan` e job padre avviene in un tick
   successivo (o non avviene), quindi il Producer vede `RUNNING` finché non
   scade il polling.
4. Il Producer non ha una regola "terminal + reason" per fermarsi subito.

## 4. Procedura completa

### Passo 1 — Persistire il motivo

Migrazione `jobs`:

```sql
ALTER TABLE jobs ADD COLUMN cancel_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN cancel_source TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN cancelled_by TEXT NOT NULL DEFAULT '';
```

`cancel_source` ammesso: `owner`, `lane_busy`, `worker_shutdown`,
`asset_preparation`, `remote_cancelled`, `reconciler`.

`jobs.Writer` ha già `Cancel(ctx, id, reason string, revision int) error`.
Aggiungere un metodo **additivo**, senza rompere i chiamanti:

```go
type CancelCommand struct {
    Reason string
    Source string
    Actor  string
}

// CancelWithReason persiste reason/source/actor e delega la transizione
// allo stesso CAS di Cancel.
CancelWithReason(ctx context.Context, id string, cmd CancelCommand, revision int) error
```

`Cancel` resta come wrapper:

```go
func (w *SQLiteJobRepository) Cancel(ctx context.Context, id, reason string, revision int) error {
    return w.CancelWithReason(ctx, id, jobs.CancelCommand{
        Reason: reason, Source: "owner",
    }, revision)
}
```

Nessun chiamante può passare una stringa libera senza `Source`. In
`job_cancel.go` il cancel owner usa
`h.jobs.Writer.CancelWithReason(ctx, jobID, jobs.CancelCommand{Reason: "cancelled by job owner", Source: "owner"}, -1)`.

### Passo 2 — Classificare il cancel remoto

In `job_cancel.go` e nel reconciler:

- se `future_asset_plan` è terminale per un asset fallito →
  `cancel_source=asset_preparation`, `cancel_reason=ASSET_PREPARATION_FAILED`,
  con asset ID e SHA nel messaggio;
- se il worker ha chiuso la sessione → `cancel_source=worker_shutdown`,
  `reason=worker session closed`;
- se il job è stato deferito dalla lane → `cancel_source=lane_busy`,
  `reason=script longform lane busy: <job>`;
- se il cancel arriva dall'owner → `cancel_source=owner`,
  `reason` dal body (default `cancelled by job owner`).

Un `CANCELLED` senza motivo non è più ammesso: il writer rifiuta
`Reason == ""`.

### Passo 3 — Riconciliare nello stesso tick

Quando il reconciler marca `future_asset_plan` come
`cancelled`/`failed`/`terminal`:

1. aggiornare `jobs.status` nello stesso ciclo;
2. scrivere `completed_at` e `cancel_reason` nella stessa transazione;
3. emettere `job_events` con `event=job.cancelled` e i campi;
4. non aspettare il prossimo sweep.

Vincolo: la transizione deve essere CAS sullo stato corrente, per non
sovrascrivere un `SUCCEEDED` arrivato nel frattempo.

### Passo 4 — Esporre nel contratto M2M

`GET /api/v1/jobs/{id}` aggiunge:

```json
{
  "status": "CANCELLED",
  "cancel": {
    "reason": "ASSET_PREPARATION_FAILED",
    "source": "asset_preparation",
    "at": "2026-12-10T20:53:02Z",
    "asset_id": "04fc1e33…",
    "sha256": "04fc1e33…"
  }
}
```

Il Producer usa `cancel.source` per distinguere una deferral (può ritentare)
da un errore di asset (non ritentare lo stesso SHA).

### Passo 5 — Fermare il polling

In `scripts/submit-and-poll.sh` e nel client Go:

- su `FAILED`/`CANCELLED`, leggere `cancel.reason`;
- se `source=lane_busy`, attendere il job che occupa la lane e poi
  riaccodare **una** volta;
- se `source=asset_preparation`, fallire subito e allegare asset/SHA;
- non continuare a pollare un job terminale.

### Passo 6 — Test

1. Cancel owner → `cancel.source=owner`, reason presente.
2. Worker shutdown → `worker_shutdown`.
3. Asset plan fallito → `asset_preparation` con asset ID.
4. Lane busy → `lane_busy` con il job che occupa la lane.
5. Reconciler: piano terminale → job terminale nello stesso tick.
6. Producer: 0 poll dopo il terminale.

## 5. Verifica

```bash
cd VeloxEditiingg/DataServer
go test ./internal/handlers/server/pipeline/ -run Cancel -count=1
go test ./internal/store/ -run Lease -count=1
```

Live: un job cancellato dall'operatore deve restituire
`cancel.reason/source/at`; un job con asset fallito deve restituire
`ASSET_PREPARATION_FAILED` e l'asset ID.

## 6. Criteri di accettazione

- [ ] Nessun `CANCELLED` con reason vuota.
- [ ] `cancel.source` distingue almeno i 5 casi.
- [ ] `completed_at` valorizzato nello stesso tick della terminalizzazione.
- [ ] Il Producer smette di pollare appena vede il terminale.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- I campi nuovi sono additivi: un client vecchio ignora `cancel`.
- Non cambiare il significato di `error`: `cancel.reason` è la causa
  strutturata, `error` resta il messaggio operativo.
- La riconciliazione CAS non deve mai sovrascrivere un `SUCCEEDED`.
