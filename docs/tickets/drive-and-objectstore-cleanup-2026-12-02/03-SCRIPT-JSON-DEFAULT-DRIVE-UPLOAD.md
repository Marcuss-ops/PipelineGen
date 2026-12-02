# Ticket 03 — Disabilitare di default l'upload su Google Drive di `script.json`

**Data:** 2026-12-02  
**Priorità:** P1 — upload superfluo su Drive e scrittura in `data/cas` per ogni job  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job.  
**Impatto stimato:** Elimina **100% degli upload Drive di `script.json`** (26 upload nei soli 1–2 dic 2026), riduce rumore in Drive (`scripts_root_folder`), outbox e `data/cas`.

---

## 1. Problema ed Evidenza Reale

Analisi di `data/jobs/jobs.db.sqlite` (`outbox_events`, `2026-12-01` .. `2026-12-02`):

- **26 eventi** `finalize.drive_delivery.requested.v1` completati con `kind: "script"`, `filename: "script.json"` (~240 KB ciascuno).
- In tutti i job `script.generate` recenti ispezionati (Totti, Gratteri r4–r6), il payload non imposta `output.skip_script_json_drive_publication`, quindi `script.json` viene sistematicamente copiato in `data/cas` e caricato su Google Drive.
- Eppure il risultato completo dello script è **già salvato** sia nel DB PostgreSQL/SQLite (`job_results` consultabile via `/api/jobs/{id}/full`) sia nel filesystem del job: nessun consumer a valle legge `script.json` da Google Drive.

---

## 2. Causa Radice (verificata nel codice)

1. L'interruttore per saltare l'upload Drive di `script.json` **esiste già** end-to-end:
   - [`internal/kernel/script/output_spec.go:16-19`](../../../internal/kernel/script/output_spec.go#L16-L19) (`OutputSpec.SkipScriptJSONDrivePublication bool`)
   - [`internal/capabilities/scripts/contract/model.go:21-23`](../../../internal/capabilities/scripts/contract/model.go#L21-L23)
   - [`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go:48-50,85-90`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L48-L50)
   - [`internal/platform/jobs/local/broker_finalize.go:134-137`](../../../internal/platform/jobs/local/broker_finalize.go#L134-L137) (`drivePublicationDisabled(va)`)
2. Tuttavia il campo è un `bool` con zero-value `false` (**opt-out** anziché **opt-in**): ogni payload che non specifica `skip_script_json_drive_publication: true` continua a mandare `script.json` su Google Drive.

---

## 3. Piano di Risoluzione Dettagliato

1. **Invertire il default a "locale di default, Drive solo su richiesta esplicita":**
   - In [`internal/kernel/script/output_spec.go`](../../../internal/kernel/script/output_spec.go#L16-L19) e [`internal/capabilities/scripts/contract/model.go`](../../../internal/capabilities/scripts/contract/model.go#L21-L23):
     - Introdurre `PublishScriptJSONToDrive bool` (`json:"publish_script_json_to_drive,omitempty"`, default `false`), mantenendo `SkipScriptJSONDrivePublication *bool` per retrocompatibilità di deserializzazione dei vecchi payload.
     - Regola di risoluzione in [`internal/capabilities/scripts/builder.go:414`](../../../internal/capabilities/scripts/builder.go#L414):
       - Se `SkipScriptJSONDrivePublication != nil` → rispetta il valore esplicito del chiamante (retrocompatibilità);
       - Altrimenti pubblica su Drive **solo** se `PublishScriptJSONToDrive == true`.
2. **Aggiornare `artifacts_persistence.go`:**
   - In [`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go:85-90`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L85-L90), impostare `drive_publication: "disabled"` di default su `scriptArtifact` salvo richiesta esplicita di upload Drive.
3. **Aggiornare la documentazione payload:**
   - Aggiornare [`docs/operations/script-generate-payload-schema.md`](../../operations/script-generate-payload-schema.md) documentando che `script.json` resta locale di default (`delivery_status: "local_only"`) e va su Drive solo con `output.publish_script_json_to_drive: true`.

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/...` e `artifacts_persistence_test.go`):**
   - Payload senza flag Drive: `script.json` ha `ArtifactMetadata["drive_publication"] == "disabled"`; nessun evento `finalize.drive_delivery.requested.v1` emesso per `kind="script"`.
   - Payload legacy con `skip_script_json_drive_publication: false` oppure nuovo `publish_script_json_to_drive: true`: continua a pubblicare su Drive.
   - `/api/jobs/{id}/full` continua a restituire integralmente il JSON dello script e lo SHA-256 dell'artefatto locale.
2. **Verifica live:**
   - Un job `script.generate` standard genera **0 eventi** `finalize.drive_delivery.requested.v1` di tipo `script`.

---

## Esito implementazione (2026-12-02)

- Default local-only per `script.json`: `skip_script_json_drive_publication` è ora `*bool` (il legacy esplicito `false` continua a pubblicare) e il nuovo opt-in è `publish_script_json_to_drive` (`internal/kernel/script/output_spec.go`, `internal/capabilities/scripts/builder.go`).
- Risoluzione centralizzata in `resolveScriptJSONDrivePublication`; il pointer `job_results` continua a puntare al file locale e `/api/jobs/{id}/full` resta invariato.
- Documentazione payload aggiornata in `docs/operations/script-generate-payload-schema.md`.
- Test: `builder_drive_defaults_test.go` (verde).
- Residuo: verifica live (0 eventi outbox `kind=script` su un job standard).
