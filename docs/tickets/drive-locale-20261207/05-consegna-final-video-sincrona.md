# 05 — Il `final_video` blocca il job su Drive anche quando non serve

**Data:** 2026-12-07
**Priorità:** P2 (18–38 s sul wall percepito; richiede una decisione di
prodotto, non solo un flag)
**Area:** delivery `final_video`, `DELIVERING`, outbox Drive
**Impatto:** r17b e `012a213c`: ~18 s; video grandi fino a ~38 s. Il job
resta `DELIVERING` finché Drive non conferma.
**Stato:** IMPLEMENTATO in `c4fe57a93` (2026-12-07) — verifica live pendente.
**Decisione:** opzione 2 del ticket, campo payload
`items[].output.delivery.drive: required|optional|none` (default `required`),
con `optional` servito dall'outbox del Producer già esistente
(`finalize.drive_delivery.requested.v1`), non da una nuova infrastruttura.

## Sintomo

Il job `script.generate` non passa a `SUCCEEDED` finché l'MP4 finale non è
su Google Drive. Per una run di test o per un video che viene pubblicato
direttamente su YouTube/InstaEdit, quella copia non ha un lettore: il file
esiste già sul Master 51 e può essere scaricato con
`GET /api/v1/jobs/{id}/artifact` quando serve davvero.

A questo si somma il doppio hop del ticket
[08 dell'audit Lean](../audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md):
Worker 57 → Master 51 (~10–20 s) e poi Master 51 → Drive (~18–38 s).

## Causa

La consegna Drive è nel path sincrono del job: `DELIVERING` attende
l'esito dell'upload prima di marcare il terminale. Non esiste una modalità
«consegna su richiesta» distinta dalla modalità «consegna obbligatoria», e
il contratto del Master non espone al Producer un artifact URL già pronto
per il download diretto.

## Fix scelto

Il payload dichiara il contratto di consegna per item
(`items[].output.delivery.drive`), e il resto della pipeline lo onora in un
solo punto per responsabilità:

| Valore | `SUCCEEDED` significa | Chi carica |
|---|---|---|
| `required` (default, o assente) | l'MP4 è su Drive; il job resta `DELIVERING` finché Drive conferma | il Master, dentro il job (comportamento attuale) |
| `optional` | l'MP4 esiste; la copia è in coda | l'outbox del Producer, dopo il run, con retry |
| `none` | l'MP4 esiste e nessuna copia è stata chiesta | nessuno |

- Con `optional`/`none` il piano di delivery non riceve **nessun**
  `DestinationID` per il composite: è l'assenza della destinazione — non un
  flag nel payload del Master — che rende `SUCCEEDED` indipendente da Drive.
  Con `optional` l'artefatto resta `drive_publication: deferred`, quindi
  l'outbox già esistente lo carica e ritenta; con `none` è `disabled`.
- `none` vince su `render.drive_folder_id` (quella cartella instrada gli
  altri artefatti del run, non resuscita la copia del composite) e viene
  **rifiutato** insieme a `publish_final_video_to_drive: true`: lo stesso
  payload non può chiedere e vietare lo stesso upload.
- Un `delivery.drive` sconosciuto è rifiutato all'ingresso (`422`) e non
  degrada in silenzio a uno dei tre modi.
- La provenienza resta: `artifact_metadata.delivery_status` continua a
  riportare il vocabolario del provider (`SUCCEEDED`, `PENDING`, …), mentre
  `artifact_metadata.drive_delivery` riporta lo stato normalizzato
  `delivered | pending | failed | not_required`.

## Criteri di accettazione

| # | Criterio | Dove è coperto |
|---|---|---|
| 1 | una run con `delivery.drive: none` non ha alcuna destinazione Drive: niente attesa, MP4 scaricabile dal Master | `TestFinalJobDeliveryPlanHonoursTheDeliveryContract` (nessuna entry nel piano per `none`/`optional`), `TestRemoteFinalVideoNoneNeverPublishesEvenWithAFolder`, `TestRemoteFinalVideoOptionalWithoutARequestStaysLocal` |
| 2 | una run con consegna richiesta mantiene il comportamento attuale e il `delivery_status` terminale | `TestRemoteFinalVideoRequiredKeepsTheHistoricalDeferral`, `TestAttachFinalJobDriveDeliveryPlanPinsPerJobFolder` (invariato), `TestRemoteFinalVideoDirectDeliveryIsDelivered` |
| 3 | il result distingue `delivered`, `pending` e `failed` senza ambiguità | `TestRemoteFinalVideoDirectDeliveryIsDelivered` (`delivered`), `TestRemoteFinalVideoOptionalQueuesTheCopy` (`pending`), `TestRemoteFinalVideoNoneNeverPublishesEvenWithAFolder` (`not_required`); `failed` è mappato da `driveDeliveryState` quando il provider rifiuta |
| 4 | nessun file di staging resta su disco dopo l'esito | invariato: `none` non stagiona nulla (nessuna entry nel piano, `drive_publication: disabled`); `optional` passa dal broker/outbox già coperto da `TestBroker_DeferredDrivePublication_EmitsIntentWithoutLocation` e `TestFinalizeDrivePublicationDeferrable` in `internal/platform/jobs/local` |
| 5 | `delivery.drive` non documentato/ignoto fallisce invece di scegliere | `TestParseDriveDeliveryModeRejectsUnknown`, `TestEnvelopeRejectsUnknownDriveDeliveryMode`, `TestEnvelopeRejectsNoneWithExplicitPublishFlag` |

**Evidenza (commit `c4fe57a93`):**

```bash
go test ./internal/kernel/script/ -run 'DriveDelivery' -count=1
# ok  github.com/Marcuss-ops/PipelineGen/internal/kernel/script

go test ./internal/capabilities/scripts/adapters/processor/artifacts/ -run 'FinalVideo' -count=1
# ok  .../adapters/processor/artifacts

go test ./internal/app/modules/script/ -run 'DeliveryPlan' -count=1
# ok  .../internal/app/modules/script
```

## Dove è stato toccato

| File | Cosa |
|---|---|
| `internal/kernel/script/delivery_spec.go` | vocabolario `required/optional/none`, parse fail-closed, `DrivesThroughMaster()` |
| `internal/kernel/script/output_spec.go` | `output.delivery` nell'`OutputSpec` |
| `internal/kernel/script/generation_validation.go` | rifiuto del valore ignoto e della contraddizione con `publish_final_video_to_drive` |
| `internal/capabilities/scripts/contract/model.go`, `builder.go` | il contratto arriva al runtime (zero value = `required`) |
| `internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go` | pubblicazione `none`→`disabled`, `optional`→`deferred`, `drive_delivery` normalizzato |
| `internal/capabilities/finalization/types_drive_delivery.go` | chiave `drive_delivery` e i quattro stati |
| `internal/app/modules/script/remote_final_job_config.go` | `finalJobDriveDeliveryRequested` onora il contratto: solo `required` consegna tramite il Master |
| `docs/operations/script-generate-payload-schema.md` | tabella dei tre valori, default e regole di rifiuto |

## Residuo (fuori dal repository)

1. **Run live**: una run con `delivery.drive: none` che arriva a `SUCCEEDED`
   senza nessun `drive_publish` e con l'MP4 scaricabile dal Master, e una con
   `required` che esibisce il `delivery_status` terminale. È la prova che
   manca per passare a `RISOLTO` secondo la regola di chiusura.
2. Il doppio hop del ticket 08 non è coperto: `optional` riporta comunque il
   composite sul Producer prima dell'upload dell'outbox.

## Note

Questo ticket non copre il doppio hop in sé (ticket 08) né lo spostamento
dello stock condiviso su S3 (GH #37): sono interventi complementari.
