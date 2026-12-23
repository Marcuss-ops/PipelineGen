# TP-05 · Ripubblicazione per SHA senza rifare il final job

**Stato:** PRONTO (codice+test; live da certificare)
**Priorità:** P1
**Area:** `internal/app/modules/script/remote_final_job.go`, `internal/platform/remotejob/client.go`, superficie HTTP/CLI del Producer
**Evidenza:** 23/12 il final job `job_a761f691c0f05c7b` aveva assemblato l'MP4 (716.504.952 byte, SHA-256 `0e4495b3…`) ma la delivery era `BLOCKED_AUTH` per token Drive scaduti. Per riparare la consegna si è dovuto far ripartire il percorso col job padre fino a un nuovo final job `job_7c39baeb0544c9ee`, che ha ripubblicato lo stesso SHA. Con `BLOCKED_AUTH` il rischio è pagare un secondo render per un problema di credenziali.

[Indice della wave](00-INDEX.md) · Correlati: [TP-01](TP-01-preflight-probe-rotta-capability-remota.md), [SG-14](../script-generate-20261220/14-consegna.md)

## Problema

La delivery era accoppiata al ciclo di vita del final job: un fallimento di autorizzazione Drive rendeva il job terminale `FAILED` e l'unico modo per ripubblicare era riattaccare il percorso completo (con la possibilità di rieseguire rendering). Non esisteva un'operazione "ripubblica l'artefatto con questo SHA senza toccare PREPARE/FINALIZE/render".

## Dove intervenire

- [`remote_final_job.go`](../../../internal/app/modules/script/remote_final_job.go) — `RestartDeliveryBySHA`
- [`remote_final_job_delivery_restart_test.go`](../../../internal/app/modules/script/remote_final_job_delivery_restart_test.go)
- comando/endpoint del Producer (stesso punto in cui nasce `AttachFinalJobForDelivery`)

## Soluzione passo per passo

1. **Operazione separata e idempotente.** `RestartDeliveryBySHA(ctx, jobID, expectedSHA, req)` fa: `Poll(jobID)` → verifica `SHA256 == expectedSHA` → `AttachFinalJobForDelivery`. Non chiama mai `StartFinalJob`/PREPARE/FINALIZE. Il fix nel working tree è già così.
2. **Guardia SHA obbligatoria.** Se lo SHA del job non coincide con quello atteso, rifiutare con messaggio esplicito (`delivery restart refused: … does not match …`). Serve a non attaccare la ricevuta di delivery al render sbagliato. SHA vuoto o job ID vuoto = errore di validazione.
3. **Accettare un poll terminale con SHA presente.** Un final job `FAILED` (es. `BLOCKED_AUTH`) restituisce comunque la ricevuta con SHA; il fix nel working tree lo tratta come utilizzabile (`if strings.EqualFold(...) { pollErr = nil }`). Un errore di trasporto senza SHA resta bloccante.
4. **Esporre l'operazione.** Aggiungere un endpoint Producer (o comando CLI ufficiale) `POST /api/final-jobs/{id}/delivery/restart` con body `{expected_sha256, drive_folder_id?}` che chiama `RestartDeliveryBySHA`. Deve essere autenticato, registrato nel journal del job e idempotente: due chiamate con lo stesso SHA non devono creare due upload Drive.
5. **Non cambiare lo stato del job padre in modo falso.** La ricevuta di delivery aggiornata deve riflettersi sul job (esito, `drive_file_id`, timestamp) senza riscrivere la cronologia del render. Se la delivery riesce, il job può passare a `SUCCEEDED` con `final_video_delivered=true`.
6. **Precondizione credenziali.** Prima di riattaccare, verificare lo stato auth Drive e restituire `BLOCKED_AUTH` con il link di riautorizzazione se ancora scaduto, senza consumare tentativi.
7. **Test E2E su job terminale bloccato.** Con un job `FAILED` per `BLOCKED_AUTH` e SHA noto: dopo auth valida, la ripubblicazione produce lo stesso `drive_file_id`/SHA e zero nuove chiamate a PREPARE/FINALIZE (verificabile con un fake Master che fallisce il test se riceve quelle rotte).

## Test da aggiungere

- SHA combacia + delivery ok → `AttachFinalJobForDelivery` chiamato una volta, nessuna rotta PREPARE/FINALIZE.
- SHA diverso → rifiuto, nessuna chiamata di delivery.
- Poll in errore di trasporto senza SHA → errore, nessuna delivery.
- Doppia chiamata idempotente → un solo upload Drive.
- Endpoint/CLI: 422 su SHA mancante, 409 su mismatch.

```bash
cd refactored
go test ./internal/app/modules/script -run 'DeliveryRestart|RestartDelivery|AttachFinalJob' -count=1
```

## Criteri di chiusura

- [ ] Un `BLOCKED_AUTH` si risolve con una sola chiamata di delivery restart, senza nuovo final job.
- [ ] Nessuna chiamata PREPARE/FINALIZE durante il restart (verificato da test).
- [ ] Guardia SHA attiva e testata.
- [ ] Evidenza live: job reale bloccato per auth → restart → stesso SHA su Drive, `final_video_delivered=true`.

## Non fare

- Non riusare `StartFinalJob` per un restart di delivery.
- Non saltare la verifica SHA per "fare presto".

## Stato operativo — 2026-12-23

- `RestartDeliveryBySHA` verifica lo SHA e riattacca solo la delivery (nessun PREPARE/FINALIZE); test in `remote_final_job_delivery_restart_test.go`.
- Esposto l'endpoint `POST /api/script/final-jobs/:id/delivery/restart` (`final_job_delivery_restart.go`), cablato in `wire_script.go` e registrato in `handler_flow.go`; test handler (`final_job_delivery_restart_test.go`) e SSOT aggiornata (`architecture/ownership/modules.yaml` + `.generated.yaml`, `handler_test.go`).
- Resta: deploy e prova live di restart di un job BLOCKED_AUTH con lo stesso SHA su Drive.

**Commit:** `84c1516ea` + `6e7115900` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
