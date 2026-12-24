# JF-03 · Annullamento del final job remoto propagato come errore sconosciuto

**Stato:** PARZIALE · Producer allineato dal 22/12; prova live Master 51 ancora esterna
**Priorità:** P1
**Area:** `internal/capabilities/scripts/jobs/failure_class.go`, `internal/platform/remotejob/`, polling del final job remoto, Master 51
**Evidenza:** test `client_cancelled_poll_test.go`, `remote_final_job_test.go`, `failure_class_test.go`; run padre terminale senza rotazione di chiave.

[Indice della wave](00-INDEX.md) · Correlati: [06 · `CANCELLED` muto](../belen-stefano-postmortem-20261211/06-master-cancel-tipizzato.md), [SG-14 · consegna reale](../script-generate-20261220/14-consegna.md), [SG-30/SG-35 in SG-47](../script-generate-20261220/47-epilogo-local-code-and-recovery-playbook.md)

## Problema ed evidenza verificata

Tre job `script.generate` del 21/12 sono terminati in
`PUBLISHING_DOCUMENTS` con:

```text
remote final job job_<id> ended CANCELLED: cancelled by job owner
(class=unknown stage=PUBLISHING_DOCUMENTS code=PUBLISHING_DOCUMENTS_FAILED)
```

| Job | Creato | Progresso | Remote job |
|---|---|---:|---|
| `job_1797861505264229985_cb101136` | 13:58:25Z | 85 | `job_d4f34bddfa020fc6` |
| `job_1797867807424997105_350cf54b` | 15:43:27Z | 85 | `job_84ddce54e7a699d1` |
| `job_1797871913392702501_549d5538` | 16:51:53Z | 70 | `job_3c0bb74541229036` |

Il Master fornisce già un motivo testuale (`cancelled by job owner`), ma il
Producer lo avvolge in `PUBLISHING_DOCUMENTS_FAILED`:
`classifyRunFailure` (`jobs/failure_class.go`, caso
`PUBLISHING_DOCUMENTS_FAILED`) riconosce `job_not_found`, vincoli di layout e
capability drift, ma non il cancel esplicito. Il risultato è `FailureUnknown`
e un tentativo 1/3 che non può cambiare l'esito di un job annullato
dall'owner.

Il ticket [06 del postmortem Belen/Stefano](../belen-stefano-postmortem-20261211/06-master-cancel-tipizzato.md)
ha già introdotto `CancelCommand{Reason, Source, Actor}` e
`CancelWithSource`, ma la sua prova live sul deploy del Master 51 resta
aperta: questi tre casi mostrano che la classificazione lato Producer non è
ancora allineata.

## Causa radice

Manca una mappatura tra `cancel_reason`/`cancel_source` remoto e la classe
del run locale. Il cancel dell'owner è terminale per definizione: né un
nuovo polling né un retry dello stesso idempotency key possono riavviarlo.

## Soluzione passo per passo

1. Estendere la risposta del polling remoto per esporre `cancel_reason`,
   `cancel_source`, `cancelled_by` e `cancelled_at` oltre a `error_message`.
2. In `failure_class.go`, prima dei casi generici di
   `PUBLISHING_DOCUMENTS_FAILED`, riconoscere
   `cancelled by job owner` e restituire una classe terminale dedicata
   (per esempio `FailureRemoteCancelled`) oppure `FailureDeterministic`
   con codice stabile `REMOTE_JOB_CANCELLED`.
3. Derivare `REMOTE_JOB_CANCELLED` in `runner_retry.go` tramite errore typed,
   non euristica sulla stringa, mantenendo il testo originale solo a scopo
   diagnostico.
4. Fermare i figli in volo e impedire il retry automatico. Il recupero deve
   essere una nuova intenzione con idempotency key nuova, solo dopo aver
   verificato che non esiste un output finale del remote job annullato.
5. Registrare nel job padre l'ID remoto e il motivo, così il polling
   dell'operatore distingue cancel dell'owner da lane_busy, worker_shutdown
   e asset_preparation.

## Prove da aggiungere

- `failure_class_test.go`: messaggio esatto dei tre job →
  `FailureDeterministic`, non `FailureUnknown`.
- Test di polling con `status=CANCELLED` e `cancel_reason` popolato: il job
  padre diventa terminale senza inviare un nuovo `PREPARE`.
- Test di riconciliazione: due poll successivi con lo stesso remote job non
  generano due transizioni terminali.

```bash
go test ./internal/capabilities/scripts/jobs -run 'FailureClass|Cancel' -count=1
```

## Implementazione del 22/12

1. Il wire del polling remoto (`remotejob.Result`, `jobEnvelope`) espone
   `cancel_reason`, `cancel_source`, `cancelled_by` e `cancelled_at` oltre a
   `error_message`. `remotejob.ErrRemoteJobCancelled` e `CanceledJobError`
   conservano quei campi e `OwnerMachine`.
2. `PollRender` mappa `CANCELED`/`CANCELLED` all'errore typed;
   `finalJobWaitError` lo converte in `scriptgen.ErrRemoteJobCancelled`.
   `StableFailureCode() == "REMOTE_JOB_CANCELLED"` viaggia intatto fino a
   `deriveErrorCode` e `classifyRunFailure` (`FailureRemoteCancelled`, non
   retryable).
3. Politica di terminazione lato Producer: cancel dell'owner è terminale;
   `ErrFinalJobPending` resta un deferral; `ErrFinalJobStaleReceipt` è
   l'unico caso che ruota l'identità remota; `PUBLISHING_DOCUMENTS_FAILED`
   generico non assorbe più il cancel esplicito.
4. `runner_lifecycle.go` archivia una ricevuta `CANCELLED` e non fa rotare
   il run in una nuova identità `PREPARE`. Due poll successivi con lo stesso
   remote job produce un'unica transizione terminale.
5. `TestOwnerCancelledFinalJobIsTerminalWithoutKeyRotation` e
   `TestFinalJobWaitErrorMapsOwnerCancellationTerminal` coprono i tre job del
   21/12 e la nuova chiave del ledger.

```bash
go test ./internal/platform/remotejob -run 'Cancelled' -count=1
go test ./internal/app/modules/script -run 'FinalJobWaitError' -count=1
go test ./internal/capabilities/scripts -run 'OwnerCancelled' -count=1
go test ./internal/capabilities/scripts/jobs -run 'MeasuredMessages' -count=1
```

## Procedura di prova live — Master 51 (preparata, non eseguita)

La prova richiede un job **nuovo e usa e getta**: non rilanciare i tre job del
21/12 e non toccare il job `script.generate` ancora `RUNNING`. Eseguire sul
Master 51 con credenziali operative, senza stampare token.

1. Preparare un payload `script.generate` minimale con `final_job=true` e una
   idempotency key nuova (`jf03-master51-<data>-<revisione>`), seguendo
   `docs/operations/script-generate-payload-schema.md`.
2. Sottomettere il job e attendere lo stato `PUBLISHING_DOCUMENTS` (è la fase
   in cui il Producer pollinga il final job remoto).
3. Annullare **il job remoto** con motivazione esplicita
   (`cancelled by job owner`, sorgente `jobs.cancel`, attore dell'operatore).
4. Verificare il job padre:

```bash
refactored/scripts/with-velox-auth bash -c '
API="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
JOB_ID="<job di prova>"
curl -sS "$API/api/jobs/$JOB_ID/full" > /tmp/jf03-full.json
curl -sS "$API/api/jobs/$JOB_ID/events" > /tmp/jf03-events.json
python3 -c "
import json
full=json.load(open('/tmp/jf03-full.json'))
events=json.load(open('/tmp/jf03-events.json'))
rows=events if isinstance(events,list) else events.get('items', events.get('events', []))
assert full.get('status')=='CANCELLED', full.get('status')
assert full.get('error_code')=='REMOTE_JOB_CANCELLED', full.get('error_code')
terminal=[e for e in rows if e.get('to_status')=='CANCELLED' or e.get('status')=='CANCELLED']
assert len(terminal)==1, terminal
assert 'cancelled by job owner' in json.dumps(full)
print('JF-03 live proof OK:', full['id'], full['error_code'], len(terminal))
"
'
```

5. Allegare `/tmp/jf03-full.json` e `/tmp/jf03-events.json` (redatti, senza
   token o URL firmati) alla cartella del job di prova e aggiornare questo ticket
   con data, job ID e output del comando. Solo allora spostare JF-03 da
   `PARZIALE` a `RISOLTO`.

**Stato corrente:** procedura pronta; la prova live non è stata eseguita in
questa sessione perché richiede il deploy Master 51.

## Criteri di chiusura

- [x] `REMOTE_JOB_CANCELLED` compare come codice stabile in DB e polling.
- [x] I tre job del 21/12 sono spiegati dal motivo remoto, non da un errore unknown.
- [x] Nessun retry automatico ri-invia lo stesso `PREPARE` dopo un cancel dell'owner.
- [ ] Prova live sul Master 51 con motivo visibile, come richiesto dal ticket 06.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato dichiarato:** PARZIALE · Producer allineato dal 22/12; prova live Master 51 ancora esterna. **Verdetto:** chiusura non completata secondo la regola della wave (serve anche prova su job reale).

**Manca per la chiusura:** Prova live sul Master 51: `REMOTE_JOB_CANCELLED` con motivo remoto visibile e nessun risubmit automatico di `PREPARE`; job ID e trace. Deploy ≥ `3dc96533b` non presente (`/health` a `77ee35eeb`).

**Evidenza disponibile:** test mirati verdi e codice nel commit `3dc96533b`; i job storici conservano ancora i vecchi codici. Riepilogo in `00-INDEX.md`.

## Lato Master — 2026-12-24 (`VeloxEditiingg` commit `00c7802e`, rilasciato in v1.4.101 (`66b063d5`))

- Il polling M2M espone ora anche `cancelled_by` (da `cancel_source`) e `cancelled_at` (colonna `jobs.cancelled_at` aggiunta alla proiezione `jobColumns`).
- Test aggiornato in `enqueue_persistence_failure_test.go` sul job annullato.
- Resta la prova live sul Master 51.
