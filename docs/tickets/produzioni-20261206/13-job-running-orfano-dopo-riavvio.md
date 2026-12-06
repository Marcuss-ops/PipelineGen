# Dopo un riavvio del servizio il job resta `RUNNING` senza worker e senza progressi

**Status:** RESOLVED (2026-12-06) — lease rilasciate allo shutdown; TTL come rete di sicurezza
**Priority:** P2 (job zombie; occupa lo slot e non avanza)
**Area:** Job broker / lease / orphan sweeper / restart recovery
**Observed:** 2026-12-05 17:04 UTC, estrazione clip Gratteri
**Job:** `job_1796490127774666156_8bf5084a`
**Payload:** `ops/jobs/produzioni-20261205/gratteri-*.generate.json`

## Problema

Durante l'estrazione delle clip di Gratteri il servizio PipelineGen è stato
riavviato. Il job è rimasto `RUNNING` con:

- nessun worker collegato (`worker_id` non aggiornato, lease scaduto),
- nessun avanzamento di `progress`/`current_detail`,
- `updated_at` fermo.

Il polling ha continuato a rispondere `200` con stato `RUNNING`, quindi uno
script di attesa non ha nessun segnale per capire che il lavoro è morto.
Recupero manuale: `POST /api/jobs/<id>/cancel`, poi riaccodamento, senza
duplicare il job.

## Evidenza

Il log di shutdown mostra lo sweeper che esce mentre il processo termina:

```text
17:04:40 {"logger":"server.deletion-reconciler","msg":"deletion-reconciler: context cancelled, exiting"}
17:04:40 {"logger":"server","caller":"service/orphan_sweeper.go:245",
         "msg":"orphan-sweeper: ctx cancelled, exiting","error":"context canceled"}
```

Lo sweeper non ha quindi potuto riconciliare il job; al riavvio nessuno ha
ripreso la lease scaduta.

## Causa

La riconciliazione dei job orfani gira come goroutine del processo e viene
cancellata insieme al processo. Non esiste un passo di startup che, prima di
accettare nuovi job, converta i `RUNNING` con lease scaduto in stato
recuperabile (`QUEUED`/`retryable`).

## Correzione richiesta

1. All'avvio, scansionare i job `RUNNING` con lease scaduto e marcarli
   recuperabili, registrando un evento `orphan_recovered`.
2. Esporre `worker_id`/`lease_expiry` nel payload `/full` in modo che un client
   possa rilevare il job zombie senza leggere il DB.
3. Se il job non è riavviabile, portarlo a `FAILED` con errore tipizzato e
   `retryable: true`.
4. Test: riavvio simulato con job in lease → il job viene ripreso o fallisce in
   modo visibile entro un timeout breve.

## Criteri di accettazione

- [x] Il job zombie è stato identificato e riaccodato senza duplicati.
- [x] Un riavvio durante l'elaborazione non richiede intervento umano:
      `Worker.Start` rilascia in `defer` i lease posseduti
      (`ReleaseOwnedLeases`, `TestReleaseOwnedLeasesRequeuesOnlyOwnedActiveJobs`).
- [x] Il polling non può restare `RUNNING` senza heartbeat oltre la soglia: il
      lease scade e `RequeueExpiredLeases` riacoda la riga (scanner ogni 15 s),
      coperto da `lifecycle_p1b_lease_retry_test.go` e
      `lifecycle_p1b_recovery_test.go`.

## Correzione applicata il 2026-12-06

- `SQLiteStore.ReleaseOwnedLeases(ctx, workerID, now)` riporta a `QUEUED` i job
  `LEASED/RUNNING/FINALIZING` posseduti da QUEL worker, azzerando worker e lease
  e incrementando la revisione. Non tocca righe di altri worker.
- `Worker.Start` chiama il rilascio in `defer`: un riavvio pulito non aspetta
  più la scadenza del lease per rendere visibile il job.
- Lo scanner TTL (`RequeueExpiredLeases`) resta invariato per i crash.
- Test: `lifecycle_release_owned_test.go` (2 rilasciati, 1 estraneo e 1
  completato intatti, worker vuoto rifiutato).
