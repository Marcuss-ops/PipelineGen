# JF-03 · Annullamento del final job remoto propagato come errore sconosciuto

**Stato:** APERTO
**Priorità:** P1
**Area:** `internal/capabilities/scripts/jobs/failure_class.go`, polling del final job remoto, Master 51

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

## Criteri di chiusura

- [ ] `REMOTE_JOB_CANCELLED` compare come codice stabile in DB e polling.
- [ ] I tre job del 21/12 sono spiegati dal motivo remoto, non da un errore unknown.
- [ ] Nessun retry automatico ri-invia lo stesso `PREPARE` dopo un cancel dell'owner.
- [ ] Prova live sul Master 51 con motivo visibile, come richiesto dal ticket 06.
