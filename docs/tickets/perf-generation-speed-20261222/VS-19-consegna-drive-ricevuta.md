# VS-19 · Consegna Drive con ricevuta persistente

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/finalization/types_drive_delivery.go`, `types_result_manifest.go`, `types_lease.go`, `internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go`, `internal/capabilities/scripts/finaljob/final_job_objectstore.go`
**Evidenza:** oggi upload Drive, verifica e aggiornamento manifest sono manuali; il watcher fa cancel del job remoto dopo l'upload e il manifest `GOAL-MANIFEST.json` viene aggiornato a mano (`updated_at: 2026-12-22T13:21:40Z`).

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-18](VS-18-piano-finale-strutturato.md), [VS-24](VS-24-manifest-revisioni-automatiche.md)

## Problema ed evidenza verificata

Il repository già distingue gli stati Drive nei metadata (`artifacts_persistence.go:540`): `published`, `deferred`, `master_pending`, `delivered`, `failed`, `not_required`. Quello che manca è una ricevuta finale persistente che colleghi:

- piano firmato (VS-18);
- file Drive (ID, link, folder);
- SHA locale e remoto;
- esito verifica;
- run ID e revisione.

Senza questa ricevuta, l'operatore deve aprire journal, cartelle e manifest per capire se un video è consegnato.

## Soluzione passo per passo

1. **Definire `DeliveryReceipt`** nei tipi `finalization/` con campi obbligatori:
   `run_id`, `revision`, `plan_sha256`, `output_sha256`, `output_size`, `drive_file_id`, `drive_link`, `drive_folder_id`, `verified_remote` (bool), `verified_at`, `status`, `error_code`.
   Non includere token o credenziali.
2. **Scrivere la ricevuta solo dopo verifica remota**: `verified_remote=true` richiede il rilettura del file caricato (size + hash o checksum del provider). Se il provider non restituisce hash, registrare `verification_method=provider_size_and_metadata` e non dichiarare equivalenza byte per byte.
3. **Idempotenza per SHA**: prima dell'upload, cercare una ricevuta con lo stesso `output_sha256` e stessa policy di destinazione. Se esiste, riutilizzare il `drive_file_id` e aggiornare solo il riferimento al nuovo run. Evita i 403,5 MB di clip identiche ricaricate a ogni run.
4. **Usare `types_lease.go` per la proprietà della pubblicazione**: la lease chiave è `(plan_sha256, output_sha256, destination_folder)`. Un secondo tentativo con la stessa chiave diventa no-op con ricevuta esistente, non un secondo upload.
5. **Persistire in due punti**: DB dei job (tabella ricevute, con indice su `run_id`) e file `DELIVERY-RECEIPT.json` nella cartella del batch, generato automaticamente. Il manifest VS-24 consuma la ricevuta, non la riscrive.
6. ** Collegare lo stato del job**: `SUCCEEDED` solo se `DeliveryReceipt.status=DELIVERED` e `verified_remote=true`. Se l'upload riesce ma la verifica fallisce, stato `DELIVERY_FAILED` con ricevuta: non chiudere il job.
7. **Gestire il cancel remoto**: con `mode=local`, il final job remoto non deve pubblicare; il reconciler chiude il job solo dopo la ricevuta. Non fare più `curl /api/jobs/<id>/cancel` a mano dal watcher.
8. **Replay su Sauce 01**: la ricevuta ricostruita deve contenere gli stessi ID Drive del manifest (185 segmenti finali) e lo SHA del MP4 assemblato; la differenza è che viene prodotta dal sistema, non a mano.
9. **Aggiungere un controllo anti-duplicazione Drive**: conteggio file con lo stesso SHA nella cartella destination ≤1 per run. Se >1, segnalare e non ripulire automaticamente senza conferma.

## Test da aggiungere

- `drive_delivery_receipt_test.go`: verifica remota fallita → `DELIVERY_FAILED`, job non `SUCCEEDED`.
- `drive_upload_idempotent_test.go`: due consegne stesso SHA → un upload, due ricevute collegate allo stesso file ID.
- `lease_test.go`: due finalizzatori concorrenti → uno solo pubblica.
- `manifest_feed_test.go`: la ricevuta genera la riga `delivered` attesa dal manifest.

```bash
cd refactored
go test ./internal/capabilities/finalization -run 'Drive|Receipt|Lease' -count=1
go test ./internal/capabilities/scripts/adapters/processor/artifacts -run 'DriveDelivery' -count=1
```

## Criteri di chiusura

- [ ] Ricevuta persistita per un job reale con `verified_remote=true`.
- [ ] Nessun upload doppio per lo stesso SHA.
- [ ] Job `SUCCEEDED` solo con ricevuta `DELIVERED`.
- [ ] Manifest generato dalla ricevuta, non a mano.
- [ ] Nessun cancel manuale nel percorso locale.

## Non fare

- Non dichiarare `verified_remote=true` basandosi solo sul 200 HTTP dell'upload.
- Non salvare token Drive nelle ricevute o nei file del batch.
- Non eliminare file Drive duplicati storici senza verifica e conferma.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `DeliveryReceipt` idempotente, verifica remota obbligatoria e riutilizzo solo di ricevute certificate in `delivery_receipt.go`.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** Pubblicazione Drive reale con file ID, link e metodo di verifica nella ricevuta; ritentativo non crea una seconda copia.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Pubblicazione Drive reale con file ID, link e metodo di verifica nella ricevuta; ritentativo non crea una seconda copia.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
