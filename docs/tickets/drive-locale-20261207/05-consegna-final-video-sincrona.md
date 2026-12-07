# 05 — Il `final_video` blocca il job su Drive anche quando non serve

**Data:** 2026-12-07
**Priorità:** P2 (18–38 s sul wall percepito; richiede una decisione di
prodotto, non solo un flag)
**Area:** delivery `final_video`, `DELIVERING`, consegna diretta Master
**Impatto:** r17b e `012a213c`: ~18 s; video grandi fino a ~38 s. Il job
resta `DELIVERING` finché Drive non conferma. In più, sul ramo `optional`
il composito faceva Master → Producer → Drive (ticket 08): 200–450 MB
scaricati e ricaricati per una copia di cui il run non ha bisogno.
**Stato:** IMPLEMENTATO in `c4fe57a93` (modalità) e nel commit di questa
modifica (hop rimosso da `optional`); verifica live pendente.
**Decisione:** opzione 2 del ticket, campo payload
`items[].output.delivery.drive: required|optional|none` (default `required`).
La copia è sempre del Master quando il payload la chiede: l'host di render
possiede già i byte finali, quindi un solo upload li porta su Drive.
`optional` cambia **l'attesa**, non chi carica.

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

La prima implementazione di `optional` ha aggiunto la modalità ma ha
lasciato fuori il piano di delivery: senza `DestinationID` il Master non
carica nulla, quindi il Producer scaricava il composito e lo ricaricava
lui tramite l'outbox. Il risparmio d'attesa si pagava con due trasferimenti
dell'intero file per una copia che il run non legge — esattamente il doppio
hop che questa modifica rimuove.

## Fix scelto

Il payload dichiara il contratto di consegna per item
(`items[].output.delivery.drive`), e il resto della pipeline lo onora in un
solo punto per responsabilità:

| Valore | `SUCCEEDED` significa | Chi carica | Attesa |
|---|---|---|---|
| `required` (default, o assente) | l'MP4 è su Drive; il job resta `DELIVERING` finché Drive conferma | il Master, dentro il job | sì (18–38 s) |
| `optional` | l'MP4 esiste; il Master sta caricando la copia dal suo piano | il Master, dallo stesso `delivery_plan` | no |
| `none` | l'MP4 esiste e nessuna copia è stata chiesta | nessuno | no |

- **`required` e `optional` consegnano al Master.** Il `delivery_plan` porta
  il `DestinationID` Drive (più `folder_id`/`subfolder_name`/`filename`
  del job) in entrambi i casi: i byte finali lasciano l'host di render una
  volta sola. Con `none` il piano non riceve nessuna destinazione per il
  composite: `render.drive_folder_id` continua a instradare gli altri
  artefatti del run.
- **`optional` non aspetta la copia.** Il Producer interroga il Master con
  `PollRender`/`AttachRender`, che considera terminale lo stato `SUCCEEDED`
  anche se il delivery Drive è ancora `RUNNING`. Il run si chiude sul
  composito renderizzato e riporta la copia come pendente. Un run che
  pubblica anche su un canale (`publishing_targets`) continua ad aspettare
  il piano di delivery, perché quel post è parte del risultato richiesto:
  l'attesa che `optional` toglie è quella della copia Drive.
- **`optional` non scarica.** Il Producer non materializza più il
  composito: l'artefatto registra l'identità certificata del Master
  (`remote_job_id`, `sha256`, `size_bytes`, `drive_folder_id`) con
  `drive_publication: master_pending` e `drive_delivery: pending|failed`,
  senza path locale. Il broker riconosce questa forma e la registra senza
  staging né upload (`masterPendingStagedArtifact`).
- **Fallback onesto.** Se la deployment non ha
  `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` il Master non ha dove consegnare:
  `optional` torna al vecchio percorso (download + outbox), perché perdere
  la copia in silenzio sarebbe peggio del doppio hop.
- `none` + `publish_final_video_to_drive: true` è **rifiutato**: lo stesso
  payload non può chiedere e vietare lo stesso upload. Un `delivery.drive`
  sconosciuto è rifiutato all'ingresso (`422`).
- La provenienza resta: `artifact_metadata.delivery_status` continua a
  riportare il vocabolario del provider (`SUCCEEDED`, `RUNNING`, …),
  mentre `artifact_metadata.drive_delivery` riporta lo stato normalizzato
  `delivered | pending | failed | not_required`.

## Criteri di accettazione

| # | Criterio | Dove è coperto |
|---|---|---|
| 1 | una run con `delivery.drive: none` non ha alcuna destinazione Drive: niente attesa, MP4 scaricabile dal Master | `TestFinalJobDeliveryPlanHonoursTheDeliveryContract` (nessuna entry per `none`), `TestRemoteFinalVideoNoneNeverPublishesEvenWithAFolder`, `TestRemoteFinalVideoOptionalWithoutARequestStaysLocal` |
| 2 | una run con consegna richiesta mantiene il comportamento attuale e il `delivery_status` terminale | `TestRemoteFinalVideoRequiredKeepsTheHistoricalDeferral`, `TestAttachFinalJobDriveDeliveryPlanPinsPerJobFolder` (invariato), `TestRemoteFinalVideoDirectDeliveryIsDelivered` |
| 3 | il result distingue `delivered`, `pending` e `failed` senza ambiguità | `TestRemoteFinalVideoDirectDeliveryIsDelivered` (`delivered`), `TestRemoteFinalVideoOptionalQueuesTheCopy` e `TestRemoteFinalVideoOptionalLeavesTheCopyWithTheMaster` (`pending`), idem con `delivery_status: FAILED` (`failed`) |
| 4 | `optional` non riporta il composito sul Producer | `TestFinalJobMasterOwnsCompositeDeliveryOnlyForOptional`, `TestRemoteFinalVideoOptionalLeavesTheCopyWithTheMaster` (nessun path, nessun upload locale), `TestBroker_CompleteWithArtifacts_AcceptsMasterPendingArtifactWithoutLocalPath` (0 publish, nessuna location sintetica) |
| 5 | `optional` non attende la copia Drive (ma attende un canale richiesto) | `TestDriveDeliveryOwnershipPinsWhoUploadsAndWhoWaits`, `TestPollRenderDoesNotWaitForTheDelivery`, `TestAttachFinalJobWaitsOnlyForWhatTheRunAskedFor` |
| 6 | `delivery.drive` sconosciuto fallisce invece di scegliere | `TestParseDriveDeliveryModeRejectsUnknown`, `TestEnvelopeRejectsUnknownDriveDeliveryMode`, `TestEnvelopeRejectsNoneWithExplicitPublishFlag` |

**Evidenza (commit `c4fe57a93` + questo commit):**

```bash
go test ./internal/kernel/script/ -run 'DriveDelivery' -count=1
# ok  github.com/Marcuss-ops/PipelineGen/internal/kernel/script

go test ./internal/app/modules/script/ -run 'FinalJob|Delivery' -count=1
# ok  .../internal/app/modules/script

go test ./internal/platform/remotejob/ -run 'PollRender|Delivery|Poll' -count=1
# ok  .../internal/platform/remotejob

go test ./internal/capabilities/scripts/adapters/processor/artifacts/ -run 'FinalVideo' -count=1
# ok  .../adapters/processor/artifacts

go test ./internal/platform/jobs/local/ -count=1
# ok  .../internal/platform/jobs/local

go vet ./...
# nessun output
```

## Dove è stato toccato

| File | Cosa |
|---|---|
| `internal/kernel/script/delivery_spec.go` | vocabolario `required/optional/none`, parse fail-closed, `DeliversThroughMaster()` (chi carica) e `WaitsForDriveDelivery()` (chi aspetta) |
| `internal/kernel/script/output_spec.go` | `output.delivery` nell'`OutputSpec` |
| `internal/kernel/script/generation_validation.go` | rifiuto del valore ignoto e della contraddizione con `publish_final_video_to_drive` |
| `internal/capabilities/scripts/contract/model.go`, `builder.go` | il contratto arriva al runtime (zero value = `required`) |
| `internal/platform/remotejob/client.go` | `PollRender`/`AttachRender`: terminale sul render, senza attendere il delivery; `Poll`/`Attach` invariati |
| `internal/app/modules/script/remote_final_job.go` | `attachFinalJob` sceglie l'attesa dal contratto; `materializeFinalReceipt` non scarica sotto `optional`; `AttachFinalJobForDelivery` per il resume |
| `internal/app/modules/script/remote_final_job_config.go` | `finalJobDriveDeliveryRequested` (required+optional), `finalJobDriveDestinationID`, `finalJobMasterOwnsCompositeDelivery` |
| `internal/capabilities/scripts/finaljob/final_job.go` | `FinalJobDeliveryAttacher` (resume con contratto, additivo) |
| `internal/capabilities/scripts/final_job_source.go` | il resume passa `req.Delivery` quando il submitter lo supporta |
| `internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go` | ramo `master_pending`: nessun path, nessun intento locale; `drive_delivery` normalizzato |
| `internal/capabilities/finalization/types_drive_delivery.go` | `DrivePublicationMasterPending` + stati normalizzati |
| `internal/platform/jobs/local/broker_finalize.go` | `masterPendingStagedArtifact`: registra la copia in consegna senza staging, upload o location locale |
| `docs/operations/script-generate-payload-schema.md` | tabella dei tre valori, chi carica/chi aspetta, fallback e `master_pending` |

## Residuo (fuori dal repository)

1. **Run live**: una run con `delivery.drive: optional` che arriva a
   `SUCCEEDED` con `artifact_download_ms = 0`, nessun evento
   `finalize.drive_delivery` per il video e la copia su Drive caricata dal
   Master; e una con `required` che esibisce il `delivery_status`
   terminale. È la prova che manca per passare a `RISOLTO` secondo la
   regola di chiusura.
2. La copia di una run `optional` viene riportata come `pending` nel
   risultato del Producer anche dopo che il Master ha finito: il Producer
   non interroga più il Master a run chiuso. L'identità definitiva resta
   leggibile sul job del Master (`drive_file_id` nella receipt).
3. Il doppio hop del ticket 08 resta per il solo ramo di fallback (nessuna
   `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` configurata), e per `required`
   quando la deployment non consegna dal Master.

## Note

Questo ticket non copre il doppio hop del *render* in sé (ticket 08: Worker →
Master → Drive) né lo spostamento dello stock condiviso su S3 (GH #37): sono
interventi complementari.
