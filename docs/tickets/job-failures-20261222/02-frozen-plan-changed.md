# JF-02 · Violazione del piano congelata classificata come errore sconosciuto

**Stato:** RISOLTO · guardia typed e completamento tardivo controllato dal 22/12
**Priorità:** P0
**Area:** `internal/capabilities/scripts/runner_dag_join_binding.go`, `internal/capabilities/scripts/runner_retry.go`, `internal/capabilities/scripts/jobs/failure_class.go`
**Evidenza:** test `runner_dag_join_binding_test.go` (sette scenari), `runner_retry_error_code_test.go`, `failure_class_test.go`; nessun retry identico dopo `FROZEN_PLAN_CHANGED`.

[Indice della wave](00-INDEX.md) · Correlati: [ticket #146](../perf-forensic-20261218/README.md), [SG-11](../script-generate-20261220/11-errori-terminali.md), [SG-40](../script-generate-20261220/40-post-segment-idempotency-and-order.md)

## Problema ed evidenza verificata

Il job `job_1797892959468474833_e1d47d2d` (Argint 02, chiave
`argint-02-via-dezza-cinquecento-metri-20261221`, creato alle 22:42:39Z,
progresso 85%) è terminato in `RENDERING_VIDEO` con:

```text
audio/render DAG join: frozen plan changed: render receipt
"scene-intro\x00it\x00yt_OykoWBpNl8Y_122_136_v1\x002" changed from
"...\x00\x00yt_OykoWBpNl8Y_122_136_v1:it:overlay-v7:...:ass:..."
to
"...\x00fbb6250f30f4c017ccb84d679a4563979b713c110a6cebbc62ee4a65d452cd1e\x00"
(class=unknown stage=RENDERING_VIDEO code=ENQUEUE_FAILED)
```

Il controllo è deliberatamente fail-closed:
`errDAGJoinBinding` in `runner_dag_join_binding.go:16` impedisce di unire
audio compilato per la revisione N con render della revisione N-1. Non è un
guasto transient e lo stesso durable run non può ripararsi da solo.

Il problema è la classificazione a valle:

- `deriveErrorCode` non ha un caso per `errors.Is(err, errDAGJoinBinding)` e
  finisce nello switch testuale; `enqueue`/`render` producono `ENQUEUE_FAILED`.
- `classifyRunFailure` ha casi deterministici per plan compilation,
  `has no certified rendered clip`, `STOCK_BINDING_LOST`, ma non per
  `frozen plan changed`: restituisce `FailureUnknown`.
- Il job ha quindi consumato l'attempt 1/3 per un piano identico.

## Causa radice

La guardia corretta (ticket #146) non è collegata al contratto di
classificazione del runner. Un errore deterministico a bassa frequenza
rimane invisibile alle dashboard e ai retry bot.

## Soluzione passo per passo

1. Esportare un `Code()` typed sull'errore, per esempio
   `FROZEN_PLAN_CHANGED`, oppure aggiungere un controllo
   `errors.Is(err, errDAGJoinBinding)` all'inizio di `deriveErrorCode`.
2. Aggiungere in `jobs/failure_class.go` un caso esplicito che restituisca
   `FailureDeterministic` per il nuovo codice e per la sottostringa
   `frozen plan changed`, prima del caso generico `ENQUEUE_FAILED`.
3. Nel messaggio di errore mantenere la chiave della ricevuta e i due valori
   (già presenti), ma rimuovere dal log i dettagli che non servono al
   confronto. Non inserire URL firmati.
4. Se il processo può legittimamente aggiornare una ricevuta certificata
   durante il join, la correzione deve essere un nuova revisione esplicita
   del piano, non un retry dello stesso run.
5. Collegare la classe al watchdog: su `FROZEN_PLAN_CHANGED` fermare i figli
   ancora in volo e marcare il padre `FAILED`.

## Prove da aggiungere

- Unit test in `runner_retry_test.go`: errors.Is su `errDAGJoinBinding`
  restituisce `FROZEN_PLAN_CHANGED`, non `ENQUEUE_FAILED`.
- Unit test in `failure_class_test.go`: il messaggio del job reale restituisce
  `FailureDeterministic` e `attempts == 1`.
- Test di join con ricevuta modificata: nessun nuovo render inviato dopo la
  rilevazione.

```bash
go test ./internal/capabilities/scripts -run 'DAGJoin|Frozen' -count=1
go test ./internal/capabilities/scripts/jobs -run 'FailureClass' -count=1
```

## Implementazione del 22/12

1. `errDAGJoinBinding` è ora `dagJoinBindingError{}` typed, con
   `StableFailureCode() == "FROZEN_PLAN_CHANGED"`. `deriveErrorCode` lo
   intercetta tramite l'interfaccia `stableFailureCoder` prima delle
   euristiche testuali: il job reale non produce più `ENQUEUE_FAILED`.
2. `classifyRunFailure` riconosce il codice e l'anchor
   `frozen plan changed` come `FailureDeterministic`, con il caso specifico
   prima del ramo generico `ENQUEUE_FAILED`.
3. Il ciclo di vita della ricevuta è stato reso esplicito: una ricevuta con
   SHA e `RenderJobID` già certificati deve essere presente al freeze; se
   arriva dopo il freeze può completare **una sola volta** solo con gli
   stessi valori. Qualsiasi sostituzione di SHA, dell'impronta certificata o
   del `RenderJobID` resta un rifiuto fail-closed.
4. I sette scenari in `runner_dag_join_binding_test.go` coprono ricevuta
   identica, completamento prima/dopo il freeze, SHA cambiato, impronta
   certificata cambiata, `RenderJobID` sostituito e adozione seguita da
   mutazione tardiva. Quando la guardia scatta, l'audio/render join è già
   l'unico punto di sincronizzazione: non restano figli da chiudere e il
   run termina con il codice stabile.

```bash
go test ./internal/capabilities/scripts -run 'DAGJoin|Frozen' -count=1
go test ./internal/capabilities/scripts -run 'RetryErrorCode' -count=1
go test ./internal/capabilities/scripts/jobs -run 'MeasuredMessages' -count=1
```

## Criteri di chiusura

- [x] Codice stabile `FROZEN_PLAN_CHANGED` visibile nel polling e nel DB.
- [x] Classe `FailureDeterministic`, nessun retry identico.
- [x] I figli in volo vengono chiusi quando il join rileva la ricevuta cambiata.
- [x] Test di regressione verdi e revisione registrata nel ticket.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato dichiarato:** RISOLTO · guardia typed e completamento tardivo controllato dal 22/12. **Verdetto:** chiusura non completata secondo la regola della wave (serve anche prova su job reale).

**Manca per la chiusura:** Un job reale post-deploy con `FROZEN_PLAN_CHANGED` terminale, figli in volo chiusi, ricevuta e zero retry identici. Deploy ≥ `3dc96533b` non presente (`/health` a `77ee35eeb`).

**Evidenza disponibile:** test mirati verdi e codice nel commit `3dc96533b`; i job storici conservano ancora i vecchi codici. Riepilogo in `00-INDEX.md`.
