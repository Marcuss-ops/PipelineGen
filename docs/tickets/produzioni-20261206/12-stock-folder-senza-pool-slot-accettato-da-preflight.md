# Binding stock con `folder_id` ma senza `stock_pool_slot`: preflight verde, final job lo rifiuta

**Status:** RESOLVED — il preflight inferisce il pool dai binding di sola cartella
**Priority:** P2 (il job arriva al render e viene rifiutato)
**Area:** Final job / stock binding / preflight
**Observed:** 2026-12-05, run `produzioni-20261205` (serie Contorno)
**Job verificato:** `job_1796502984170735680_e9021084`
**Payload:** `ops/jobs/produzioni-20261205/` (serie «Contorno 1989»)

## Problema

L'epilogo puntava alla cartella Drive stock De Gennaro
(`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`) con tre binding di questo tipo:

```json
{
  "index": 30,
  "scene_id": "scene-30",
  "segment_id": "epilogo-riflessione-01",
  "source": "drive",
  "folder_id": "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI",
  "fallback": false
}
```

Il preflight ha accettato il payload. Al momento del final job la binding è
stata trattata come **clip concreta**: la cartella non è un asset risolvibile e
il job è stato rifiutato. Il job ha poi superato la costruzione del final job
solo dopo aver aggiunto `"stock_pool_slot": true` alle tre binding (verifica su
`job_1796502984170735680_e9021084`, 33/33 scene, `stock_pool_slot: true`
presente nel payload normalizzato).

## Causa

`folder_id` da solo è ambiguo: può significare "cartella da cui scegliere"
(pool, lato Master) oppure "sorgente concreta". La semantic viene decisa solo
dal flag `stock_pool_slot`. Il preflight non lo richiede e non lo inferisce, e
il commento del kernel è esplicito:

```go
// not a concrete visual and cannot be handed to the render worker.
PoolSlot bool `json:"stock_pool_slot,omitempty"`
```

Il `omitempty` fa sì che il campo assente sia indistinguibile da `false`.

## Impatto

- Render rifiutato dopo la preparazione, con la binding apparentemente corretta.
- Le sei scene di epilogo restano scoperte se l'errore non viene notato.

## Correzione richiesta

1. Se una binding ha `folder_id`/`folder_link` e nessun `asset_id`, trattarla
   come pool (`stock_pool_slot: true`) oppure rifiutarla in preflight.
2. Meglio: usare un tipo esplicito (`kind: pool | clip`) invece di un booleano
   con `omitempty`.
3. Test di preflight: binding con sola cartella senza flag → errore tipizzato
   che nomina la scena.

## Criteri di accettazione

- [x] Con `stock_pool_slot: true` il final job viene costruito e il pool passa.
- [x] Nessun payload con cartella stock senza flag supera il preflight:
      `StockBindingInput.IsPool()` inferisce il pool dalla sola cartella e il
      preflight applica lo stesso predicato del final job.
- [x] Il campo assente non può essere interpretato come clip concreta: il
      binding senza `asset_id` non viene mai risolto come clip singola
      (`stock_binding_input_test.go`).

## Collegati

`03-stock-pool-preflight-verde-master-fallisce.md` (il pool casuale sceglie un
file non indicizzato) e `de_gennaro_contorno_20261204/50-stock-pool-file-non-indicizzato.md`.

## Correzione applicata

`StockBindingInput.IsPool()` inferisce `stock_pool_slot` quando il binding ha
solo la cartella; `stock_references.go` e `workunits/scene_bindings.go` usano lo
stesso predicato, quindi preflight e final job non possono divergere. Test in
`stock_binding_input_test.go`.

Verifica runtime (2026-12-06): `finalJobStockPoolFolder` usava solo il flag
esplicito e mandava il binding folder-only sul ramo asset concreto, dove il
Master lo rifiutava per assenza di file. Ora usa `IsPool()` e il pool arriva al
piano stock; il bridge del Master resta il residuo del ticket 03.

Ulteriore correzione dalla stessa run: una scena verbatim con binding stock
prendeva la finestra stock (4 s) come durata, troncando 34 s di narrazione.
`stockSceneNarrationMS` fa vincere la narrazione e lascia la finestra come
per-placement (`TestApplyDurableStockBindingsKeepsVerbatimNarrationOverStockWindow`).
