# 02 — binding stock con `asset_id` e `folder_id` insieme = riferimento ambiguo

Stato: **CHIUSO** (2026-12-13; il contratto era corretto, il messaggio ora indica il rimedio)
Osservato: 2026-12-13 16:39 UTC
Rotta: `POST /api/script/preflight` (payload
`payloads/sauce-walka-massive-raid-20261213.generate.json`)

## Sintomo

Il preflight risponde `ok=false` con 13 errori uguali, uno per epilogo:

```
stock <item>/epilogue-01/ambiguous: riferimento ambiguo: il binding dichiara
più sorgenti (asset:planner:3030316537663739:3,
folder:1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb) ma il piano ne accetta una sola
```

## Perché è successo

L'operatore ha chiesto di usare la stessa cartella di clip come stock. Il
builder ha scritto nel binding sia l'asset concreto (`asset_id`, per garantire
che il Master apra un file indicizzato) sia la cartella di provenienza
(`folder_id` + `folder_link`, come documentazione). Il contratto vuole **una
sola** identità per binding.

## Causa nel codice

`internal/kernel/script/stock_references.go:55-64` raccoglie tutte le
dichiarazioni presenti (`asset:`, `folder:`, `drive_file:`) e
`settle()` (righe 105-116) con due o più dichiarazioni restituisce
`StockReferenceKindAmbiguous`, senza scegliere un vincitore. Il rifiuto è
voluto dalla regola di identità del media: una struct non può portare un
indirizzo di contenuto accanto a una posizione.

## Impatto

- Il payload viene rifiutato al preflight, quindi nessun lavoro pagato va perso:
  il comportamento è corretto e sicuro.
- Il costo è di chiarezza: `folder_id` sembra una provenienza innocua e invece
  invalida il binding; il messaggio dice "una sola" ma non indica quale togliere.
- Chi vuole documentare la cartella non ha un campo dove metterla.

## Criteri di accettazione

1. Il messaggio nomina la dichiarazione che vince (l'asset, quando c'è) e quella
   da rimuovere.
2. Un campo di sola provenienza (`folder_id` senza `asset_id`) resta un pool:
   comportamento attuale, da non cambiare.
3. Test: binding con `asset_id` + `folder_id` → `STOCK_BINDING_AMBIGUOUS` con
   testo che nomina entrambe le chiavi e il rimedio.

## Fix proposto

- Migliorare il messaggio in `handler_preflight.go`/`stock_references.go`: dire
  "rimuovi `folder_id`/`folder_link` quando usi `asset_id`".
- Se serve la tracciabilità della cartella, aggiungere un campo separato e non
  vincolante (per esempio `provenance_folder_id`) che il resolver ignora.

## Evidenza

- Preflight del 2026-12-13 16:39Z: 13 errori `ambiguous`, `ok=false`.
- Dopo la rimozione di `folder_id`/`folder_link`: gli stessi 13 binding
  risolvono `resolved=true`, `certified=true`, `duration_us=5000000`.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

Il contratto è giusto: un binding nomina una sola sorgente. Manca solo il rimedio
nel messaggio. Il rifiuto nasce in `internal/kernel/script/stock_references.go`
(`stockReferenceFromBinding` righe 105-125, `settle` righe 131-145: con due o più
dichiarazioni `Kind = StockReferenceKindAmbiguous`) e diventa testo in
`internal/capabilities/script/handler_preflight_stock.go:395-397`.

### Passi

1. `stock_references.go`: aggiungere a `StockReference` un campo
   `Recommended string`, la dichiarazione che vince. In `settle()`:

   ```go
   default:
       r.Kind = StockReferenceKindAmbiguous
       r.Recommended = recommendDeclaration(r.Declared)
   ```

   `recommendDeclaration` preferisce `asset:`, poi `drive_file:`, poi `folder:`:
   l'asset è già indicizzato e il Master può aprirlo.

2. `handler_preflight_stock.go:396`: il messaggio dice cosa tenere e cosa togliere.

   ```
   riferimento ambiguo: il binding dichiara più sorgenti (asset:…, folder:…).
   Tieni asset:… e rimuovi folder_id/folder_link: una sola identità per binding.
   ```

3. Facoltativo, per la tracciabilità: campo `provenance_folder_id` in
   `StockBindingInput` (`internal/kernel/script/stock_binding_input.go`), ignorato
   dal resolver e documentato in
   `docs/operations/script-generate-payload-schema.md` come sola provenienza.

4. Test: nuovo `internal/kernel/script/stock_references_test.go` (binding con
   `asset_id` + `folder_id` → `Kind == ambiguous`, `Recommended == "asset:<id>"`)
   e un caso in `internal/capabilities/script/handler_preflight_stock_test.go` che
   controlla che il testo nomini `folder_id`.

### Verifica

```bash
cd refactored
go test ./internal/kernel/script/ ./internal/capabilities/script/ \
        -run 'StockReference|PreflightStock' -count=1
```

### Criterio di chiusura

Il preflight di un binding con `asset_id` + `folder_id` risponde `ok=false` e il
messaggio nomina entrambe le chiavi **e** quella da rimuovere.

### Esito (2026-12-13)

`StockReference` ha il campo `Recommended` (asset, poi drive_file, poi folder) e
`ambiguousReferenceProblem` in `handler_preflight_stock.go` produce: "…Tieni
asset:… e rimuovi folder_id: una sola identità per binding". Test:
`TestStockReferenceAmbiguousRecommendsAsset`,
`TestStockReferenceSingleSourceHasNoRecommendation`,
`TestAmbiguousStockBindingNamesTheRemedy`. Il campo facoltativo
`provenance_folder_id` non è stato aggiunto.
