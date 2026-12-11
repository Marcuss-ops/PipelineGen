# 06 — Delivery Drive per richiesta

**Stato:** RISOLTO nel codice; resta il test outbox live
**Priorità:** P1

## Problema

La modalità di delivery era solo di deployment
(`VELOX_CLIP_RENDER_DELIVERY_MODE=object_store|drive|both`). Un chiamante non
poteva chiedere "consegna su Drive" o "solo object store" per una singola
richiesta, e in `object_store` una sottocartella Drive veniva rifiutata anche
quando l'outbox era disponibile.

## Soluzione

`destination.drive`:

| Valore | Comportamento |
|---|---|
| `none` | solo object store; nessun intent Drive |
| `optional` / assente | usa la modalità del deployment; se è `object_store`, nessuna consegna Drive |
| `required` | pretende un intent Drive committato; un deployment senza Drive rifiuta la richiesta al bordo |

La richiesta è validata **prima** dell'enqueue:

- `required` + deployment senza `DestinationFolderResolver` → `400`;
- `subfolder_name` + `none` → `400` (contraddizione);
- `subfolder_name` in `object_store` resta `400` finché il resolver non è
  cablato.

Il publisher (`adapters/cliprender_publisher.go`) applica la policy:

- `none` forza `publishObjectStore`;
- `required` fallisce se `p.drive == nil` o la modalità è `object_store`;
- `optional`/assente usa la modalità esistente.

## Nessun rerender

La delivery è già asincrona: l'artifact certificato viene committato con un
intent outbox (`clip.render.drive_delivery.requested.v1`). Se l'upload Drive
fallisce, l'outbox ritenta lo **stesso** artifact. Il render non viene
rieseguito, coerentemente con il requisito "retry delivery, zero rerender".

La cache hit con nuova destinazione usa `RenderFingerprint` (senza folder) e
ripubblica l'artifact esistente, senza GPU (`worker_phases.go`, path
`deliver reused render`).

## File

- `internal/capabilities/cliprender/request_specs.go` (`DestinationSpec.Drive`)
- `internal/capabilities/cliprender/request_validate.go`
- `internal/capabilities/cliprender/handler.go` (`validateDestination`)
- `internal/capabilities/cliprender/ports.go` (`RenderPublishInput.DrivePolicy`)
- `internal/capabilities/cliprender/adapters/cliprender_publisher.go`
- `internal/capabilities/cliprender/worker_phases.go` / `worker_completion.go`

## Verifica

```bash
go test ./internal/capabilities/cliprender/... -count=1
go build ./...
```

## Residui (come chiuderli)

1. **Test policy nel publisher**: costruire un publisher con `drive=nil` e
   modalità `object_store`; `Publish` con `DrivePolicy=required` deve fallire
   con il messaggio dedicato. Con `optional` deve usare l'object store.
2. **Test outbox end-to-end**: con un finto `delivery.Publisher`, pubblicare un
   artifact, simulare un errore upload, verificare che il job resti
   `delivery_status=pending` e che un retry dell'outbox non crei un nuovo job
   `clip.render`.
3. **`required` sincrono**: oggi `required` garantisce l'**intent**, non
   l'upload completato (l'upload è asincrono per progetto). Se il prodotto
   richiede "file su Drive prima della risposta", serve un'attesa esplicita
   sull'outbox nel worker: costosa e da progettare a parte. Documentare la
   semantica attuale nel contratto pubblico.
4. **Sidecar + `none`**: `publishObjectStore` rifiuta ancora i sidecar ASS.
   Aggiungere il locator object-store del sidecar oppure rifiutare
   `subtitles.mode=sidecar` + `destination.drive=none` al bordo con un errore
   chiaro.
