# P0-01 · Ricevuta PREPARE autorevole nel client PipelineGen

**Stato:** APERTO · **Priorità:** P0 · **Repository:** `PipelineGen` (`refactored/`). Il lato Master 51 è fuori dall'ambito di questo workspace e non viene qui modificato.

## Evidenza nel codice locale

Il Master restituisce, nella risposta di `POST /api/v1/jobs/pre`, una ricevuta con `prepare_id`, `prepared_at`, `expires_at` ed `envelope_sha256`. Il client locale non la conserva.

| File · funzione | Comportamento verificato |
|---|---|
| `internal/platform/remotejob/client.go:154` · `jobEnvelope` | La struct ha `id`, `job_id`, `status`, `dispatch_status`, `finalization_status`, `runtime_assets_pending`, `created_at`, `started_at`, `completed_at`. **Non ha** `prepare_id`, `prepared_at`, `expires_at`, `envelope_sha256`: `encoding/json` ignora quelle chiavi. |
| `internal/platform/remotejob/client.go:51` · `Result` | Espone `JobID`, `Status`, `DispatchStatus`, `WorkerID`, artifact/delivery/timing. **Non ha** i quattro campi della ricevuta. |
| `internal/platform/remotejob/client.go:284` · `PrepareJob` | Decodifica in `jobEnvelope`, estrae solo `job_id`/`id` e `status`, e restituisce `Result{JobID, Status}`. Tutti gli altri campi della risposta vengono scartati. |
| `internal/platform/remotejob/client_wire.go:8` · `unwrap` / `withOuterTiming` | Propagano i campi di timing e delivery dall'envelope esterno al job annidato, ma non conoscono i campi della ricevuta. |
| `internal/platform/remotejob/client_wire.go:135` · `resultFrom` | Costruisce `Result` da `jobEnvelope`: non può restituire ciò che `Result` non dichiara. |
| `internal/app/modules/script/remote_prepare_receipt.go:15` | `remotePrepareTTL = 10 * time.Minute`; `remotePrepareReceipt` memorizza solo `JobID`, `Digest`, `PreparedAt`. |
| `internal/app/modules/script/remote_prepare_receipt.go:55` · `validateRemotePrepareReceipt` | Usa `now.Sub(receipt.PreparedAt) > remotePrepareTTL` come unico criterio di scadenza. |
| `internal/app/modules/script/remote_final_job.go:515-536` | Calcola `finalizeDigest` **localmente**, valida con l'orologio locale, registra la ricevuta in memoria e poi la persiste con `checkpointPrepare`. |
| `internal/capabilities/scripts/finaljob/prepare_checkpoint.go:27` · `ValidateDurablePrepareReceipt` | Riapplica un massimo di `10*time.Minute` scritto nel codice. |
| `internal/capabilities/scripts/contract/final_job.go:8` · `RemoteFinalJobResult` | Ha `PreparedJobID`, `PreparedDigest`, `PreparedAt`; non ha `PreparedID`, `ExpiresAt`, `EnvelopeSHA256`. |

**Disallineamento concreto:** PipelineGen considera una preparazione vecchia dopo 10 minuti; il Master mantiene la ricevuta fino a 45 minuti di inattività. Un job ancora valido sul Master viene quindi trattato come stale lato Producer, con rotazione dell'identità e rischio di secondo assembly. È la stessa famiglia di guasto di R41 (`PUBLISHING_DOCUMENTS`, `runtime assets were not finalized before the prepare TTL expired`).

## Piano di modifica, file per file

### 1. `internal/platform/remotejob/client.go` — modellare la ricevuta

In `jobEnvelope` aggiungere i campi con i tag del protocollo:

```go
PrepareID     string `json:"prepare_id"`
PreparedAt    string `json:"prepared_at"`
ExpiresAt     string `json:"expires_at"`
EnvelopeSHA256 string `json:"envelope_sha256"`
```

In `Result` aggiungere la proiezione tipizzata:

```go
PrepareID      string
PreparedAt     time.Time
ExpiresAt      time.Time
EnvelopeSHA256 string
```

In `PrepareJob`, subito dopo aver risolto `jobID`:

- ottenere `state := unwrap(prepared)` (già presente);
- comporre `Result` con `PrepareID: firstNonEmpty(state.PrepareID, jobID)`, `PreparedAt: parseMasterTime(state.PreparedAt)`, `ExpiresAt: parseMasterTime(state.ExpiresAt)`, `EnvelopeSHA256: strings.TrimSpace(state.EnvelopeSHA256)`;
- conservare il comportamento attuale se i campi mancano: Master più vecchi devono continuare a funzionare con `time.Time{}` e digest vuoto.

`Prepare(ctx, pre)` resta invariato: è la proiezione id-only e non deve iniziare a propagare la ricevuta.

### 2. `internal/platform/remotejob/client_wire.go` — propagare nei job annidati

`unwrap` può restituire un `jobEnvelope` annidato che non ripete i campi della ricevuta. Estendere `withOuterTiming` con la stessa regola già usata per `created_at`/`started_at`:

```go
if inner.PrepareID == "" { inner.PrepareID = outer.PrepareID }
if inner.PreparedAt == "" { inner.PreparedAt = outer.PreparedAt }
if inner.ExpiresAt == "" { inner.ExpiresAt = outer.ExpiresAt }
if inner.EnvelopeSHA256 == "" { inner.EnvelopeSHA256 = outer.EnvelopeSHA256 }
```

In `resultFrom` aggiungere i quattro campi al `Result` restituito, usando `parseMasterTime` (già definita qui) per non introdurre un secondo parser.

**Perché serve:** senza questa estensione un Master che impacchetta la risposta in `job` o `result` farebbe arrivare la ricevuta solo al livello HTTP e la perderebbe prima del Producer.

### 3. `internal/app/modules/script/remote_prepare_receipt.go` — TTL autorevole

Sostituire la struct in memoria con:

```go
type remotePrepareReceipt struct {
    PrepareID      string
    JobID          string
    Digest         string
    PreparedAt     time.Time
    ExpiresAt      time.Time
    EnvelopeSHA256 string
}
```

`recordRemotePrepareReceipt` riceve la `remotejob.Result` completa (o i cinque valori) e conserva anche l'identità `prepare_id`.

`validateRemotePrepareReceipt(runID, jobID, digest, now)` diventa:

1. se il Master ha inviato `envelope_sha256` e il digest locale differisce → `ErrFinalJobStaleReceipt` con messaggio esplicito (`master envelope sha mismatch`) e **nessuna rotazione cieca**;
2. se `expires_at` è presente → scadenza = `receipt.ExpiresAt`; altrimenti fallback `receipt.PreparedAt.Add(remotePrepareTTL)` per compatibilità con Master meno recenti;
3. se `now.After(scadenza)` → `ErrFinalJobStaleReceipt` con la scadenza usata nella stringa;
4. il confronto `PreparedAt` in futuro resta, con tolleranza di un minuto già presente nel checkpoint.

Mantenere `remotePrepareTTL` come **fallback documentato**, non come verità.

### 4. `internal/app/modules/script/remote_final_job.go` — usare la ricevuta nel handoff

Nel punto in cui oggi si calcola `finalizeDigest` (circa `:515`):

- se `prepared.EnvelopeSHA256` è valorizzato, usare quel valore come digest autorevole e verificare che il digest calcolato lo confermi; se non conferma, bloccare con errore permanente;
- passare `prepared.PrepareID`, `prepared.PreparedAt`, `prepared.ExpiresAt` a `recordRemotePrepareReceipt`;
- valorizzare il durable receipt con gli stessi valori prima di `checkpointPrepare`;
- la scadenza usata per decidere rotazione in `reconcileStalePrepare` (`:683`) deve essere `prepared.ExpiresAt`, non `time.Now().Add(10m)`.

**Riconciliazione prima di una nuova identità:** in `reconcileStalePrepare`, prima di `rotateTerminalPrepareKeys`, chiamare `Poll` con il `jobID` della ricevuta e applicare la matrice esistente (`prepareReconcileSucceeded`, `Pending`, `Attach`, `Uncertain`). Solo `Uncertain` con stato terminale confermato può procedere alla rotazione. Questo è il punto che garantisce "una sola esecuzione dell'assembly": non si crea un secondo `prepare_id` finché esiste un job remoto attivo.

`checkpointPrepare` deve restare **prima** di `Finalize`: è già così (`:536` → `:543`). Non spostarlo.

### 5. `internal/capabilities/scripts/contract/final_job.go` — persistere i nuovi fatti

Aggiungere a `RemoteFinalJobResult`:

```go
PreparedID       string `json:"prepared_id,omitempty"`
PreparedExpiresAt string `json:"prepared_expires_at,omitempty"`
EnvelopeSHA256   string `json:"envelope_sha256,omitempty"`
```

`PreparedAt` rimane il timestamp RFC3339Nano già usato. I nuovi campi sono opzionali per leggere ricevute storiche.

### 6. `internal/capabilities/scripts/finaljob/prepare_checkpoint.go` — validazione coerente

`ValidateDurablePrepareReceipt` oggi applica `10*time.Minute`. Aggiungere un parametro o un campo `ExpiresAt` nel receipt e usare:

```go
deadline := receipt.PreparedAt.Add(10 * time.Minute)
if explicit := parse(receipt.PreparedExpiresAt); !explicit.IsZero() {
    deadline = explicit
}
if now.After(deadline) { return ErrPrepareReceiptAged }
```

Mantenere `ErrPrepareReceiptMalformed` per timestamp invalidi e `ErrPrepareCheckpointRequired` per un FINALIZE senza checkpoint persistito.

### 7. Test da aggiungere

| File | Test nuovo | Assertion minima |
|---|---|---|
| `internal/platform/remotejob/client_idempotency_test.go` | `TestPrepareJobKeepsAuthoritativeReceipt` | Un httptest che risponde con i quattro campi produce un `Result` con gli stessi valori, `PrepareID != JobID`, `ExpiresAt` parsato. |
| `internal/platform/remotejob/client_wire_test.go` (nuovo) | `TestUnwrapPreservesPrepareReceipt` | Ricevuta solo nell'envelope esterno sopravvive a `unwrap` → `resultFrom`. |
| `internal/app/modules/script/remote_prepare_receipt_test.go` | `TestAuthoritativeExpiryWinsOverLocalTTL` | `PreparedAt` vecchio di 12 min ma `ExpiresAt` nel futuro ⇒ **nessuno** `ErrFinalJobStaleReceipt`; con `ExpiresAt` passato ⇒ errore. |
| `internal/app/modules/script/remote_prepare_receipt_test.go` | `TestMasterEnvelopeSHAConflictFailsClosed` | Digest locale diverso da `envelope_sha256` ⇒ errore permanente, zero FINALIZE. |
| `internal/app/modules/script/remote_final_job_idempotency_rotation_test.go` | `TestNoRotationWhileRemoteJobIsLive` | Stale locale + `Poll` → `RUNNING` ⇒ nessuna rotazione della chiave, un solo PREPARE. |
| `internal/capabilities/scripts/finaljob/prepare_checkpoint_test.go` | `TestDurableReceiptUsesMasterExpiry` | Ricevuta persistita con scadenza autorevole valida oltre 10 min ⇒ accettata. |

Comandi di verifica: `go test ./internal/platform/remotejob ./internal/app/modules/script ./internal/capabilities/scripts/finaljob -count=1`, poi `make verify-main`.

## Dimostrazione fattuale prima/dopo

| Scenario | Oggi | Dopo la modifica |
|---|---|---|
| Master risponde `expires_at = now+35m`, Producer a `now+12m` | `validateRemotePrepareReceipt` rifiuta: `older than 10m` | Accetta: la scadenza è quella del Master |
| `envelope_sha256` diverso dal digest calcolato | Campo ignorato; FINALIZE procede | Blocco immediato con errore permanente |
| Response PREPARE persa, retry con stessa chiave | Stessa identità, ricevuta locale ricreata | Stessa identità + ricevuta autorevole riconciliata, un solo job |
| Crash dopo PREPARE prima di FINALIZE | Il processo successivo non sa che scadenza usare | `PreparedID`/`ExpiresAt` persistiti; il checkpoint decide |
| Sweeper concorrente durante FINALIZE | Classificato come errore generico | `StaleJobError` + riconciliazione, senza nuovo assembly |

## Criteri di chiusura

- [ ] I quattro campi viaggiano da HTTP → `Result` → ricevuta in memoria → checkpoint durabile.
- [ ] La scadenza del Master sostituisce i 10 minuti locali quando presente.
- [ ] Nessuna rotazione di `prepare_id` finché `Poll` non dimostra uno stato terminale.
- [ ] Test sopra elencati verdi sul checkout distribuito.
- [ ] Un job completo R43 raggiunge `SUCCEEDED` con un solo assembly e checksum verificato.

**Fuori ambito:** il Master deve effettivamente inviare i quattro campi e deve rispettare la propria scadenza. Questo ticket rende il client capace di consumarli; non certifica il server 51.
