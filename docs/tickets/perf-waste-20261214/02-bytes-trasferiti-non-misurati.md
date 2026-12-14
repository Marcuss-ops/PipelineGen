# 02 — I byte dei trasferimenti per clip non vengono registrati

**Data:** 2026-12-14
**Priorità:** P2 (nessun blocco; rende invisibile il traffico ripetuto)
**Area:** `internal/capabilities/scripts/renderqueue/render_queue_completion.go`
**Stato:** FATTO (2026-12-14)
**Evidenza (misura prima, 2026-12-14):**

```
sqlite3 data/observability/api_requests.db.sqlite "
select operation, count(*) n, round(sum(bytes)/1048576.0,0) mb
from run_operation_observations
where created_at>='2026-12-12' and operation in ('upload','download','objectstore_upload','drive_publish')
group by operation;"
objectstore_upload  791   0 MB
upload              1763  1943 MB
drive_publish       1774  1944 MB
download            188   585 MB
```

791 upload verso l'object store, **zero byte registrati**. Le operazioni
`upload`/`drive_publish` scritte da altri percorsi invece i byte li hanno: il
modello funziona, è questo produttore che li omette.

## Sintomo

`WasteSummary.BytesTransferred` somma i byte di
`upload`, `download`, `objectstore_upload`, `drive_publish`
(`internal/capabilities/scripts/performance/waste.go:79`). Se
`objectstore_upload` ha `bytes=0`, il traffico per clip è invisibile e non si può
misurare il costo di un doppio upload.

## Causa

Nello stesso ciclo di `recordRenderingGenPhases` (ticket 01)
l'`OperationInfo` non riceve il campo `Bytes`, anche se `artifact.SizeBytes` è
disponibile nella stessa funzione. Le fasi interessate sono:

- `kernobs.OperationObjectStoreUpload` ← `artifact.UploadMS`
- `kernobs.OperationDrivePublish` ← `artifact.DrivePublishMS`

## Nota importante sulla lettura dei dati

Dal 13 dicembre 16:13 non ci sono righe `download` nuove. **Non è un difetto**:
quando il final job riusa un artefatto già certificato non scarica nulla. Il
download viene registrato con i byte quando avviene davvero
(`internal/app/modules/script/remote_final_job_artifact.go:262`, campo `Bytes:
size`). Questo ticket riguarda solo le due fasi del worker dentro
`recordRenderingGenPhases`.

## Come risolverlo

### Passo 1 — Portare la dimensione nel fatto

Sempre in `render_queue_completion.go`, dopo il fix del ticket 01, valorizzare
`OutputSizeBytes` solo per le fasi di trasferimento:

```go
for _, phase := range phases {
    if phase.durationMS <= 0 {
        continue
    }
    size := int64(0)
    switch phase.operation {
    case kernobs.OperationObjectStoreUpload, kernobs.OperationDrivePublish:
        // L'artefatto che il worker ha appena caricato/pubblicato è questo:
        // la sua dimensione è l'unica misura onesta del traffico.
        size = artifact.SizeBytes
    }
    record(phase.operation, phase.durationMS, size)
}
```

`record` (definito nel ticket 01) passa `size` a `MeasuredOperation.OutputSizeBytes`.

### Passo 2 — Propagare nel read model

Verificare che `OutputSizeBytes` finisca nella colonna `bytes` della tabella
`run_operation_observations`. Se non ci finisce, il difetto è nella proiezione:
`internal/platform/sqlite/performance/operations.go:66` scrive
`output_size_bytes`, mentre `waste.go` legge `op.Bytes` da
`OperationReport`. Controllare il mapping `OperationReport → OperationInfo.Bytes`
nel recorder e, se assente, aggiungerlo in un punto solo (il recorder), non nei
consumatori.

### Passo 3 — Sommare una sola volta

`upload` e `drive_publish` descrivono lo stesso file verso due destinazioni. Non
deduplicare: sono due trasferimenti reali e il ticket vuole vederli separati.
Aggiungere invece nel report testuale la distinzione
(`objectstore` vs `drive`) se serve leggibilità.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `renderqueue/render_queue_completion_test.go` | artifact con `SizeBytes=4 MiB` | l'operazione `objectstore_upload` ha `OutputSizeBytes=4 MiB`; `render` e `plan` hanno `0` |
| idem | artifact senza upload (cache hit) | nessuna operazione di trasferimento registrata |
| `performance/waste_test.go` | due righe `objectstore_upload` da 4 MiB | `BytesTransferred == 8 MiB` |

## Verifica

```bash
go test ./internal/capabilities/scripts/renderqueue/... ./internal/capabilities/scripts/performance/...
```

Dopo un job reale:

```bash
sqlite3 data/observability/api_requests.db.sqlite "
select operation, count(*), round(sum(bytes)/1048576.0,1) mb
from run_operation_observations
where operation in ('objectstore_upload','drive_publish') and created_at>=date('now','-1 day')
group by operation;"
```

Esito atteso: `mb` maggiore di 0 e coerente con la somma delle dimensioni dei
clip resi (45 clip × 4–25 MB).

## Criterio di chiusura

- [x] Le operazioni `objectstore_upload` e `drive_publish` registrano byte misurati; i batch sommano i segmenti.
- [x] I byte non noti non vengono inventati come zero.
- [x] Il test verifica `output_size_bytes` e la somma batch-aware.
- [ ] Confronto con un job nuovo dopo il deploy.

## Rischi

- Un artifact multi-segmento (`BatchSegments`) ha una dimensione per segmento:
  in quel caso sommare i segmenti e non usare `SizeBytes` del batch. Verificare
  `len(artifact.BatchSegments) > 0` prima di scegliere.

## Esito (2026-12-14)

**File modificati**

- `internal/capabilities/scripts/renderqueue/render_queue_completion.go`:
  `objectstore_upload` e `drive_publish` registrano `OutputSizeBytes`; per un
  artefatto batch il totale è la somma dei segmenti (`artifactOutputBytes`),
  perché il mirror non porta una dimensione propria. Un upload che il worker
  non ha misurato resta non registrato, non uno zero finto.

**Test**

- `TestRecordRenderingGenPhasesCarriesRenderIdentity` asserisce
  `output_size_bytes = 4 MiB` sull'upload.

**Verifica**

```bash
go test ./internal/capabilities/scripts/renderqueue/ -count=1   # ok
```

**Criteri**

- [x] `objectstore_upload` e `drive_publish` espongono i byte.
- [ ] Confronto con i byte reali di un job nuovo (misura dopo).
