# TP-13 · Prewarm mirato e cartella stock come errore, non warning

**Stato:** PRONTO (codice+test; live byte=0 da misurare)
**Priorità:** P2
**Area:** `internal/app/modules/script/remote_final_job_prewarm.go`, `internal/app/modules/script/remote_final_job_stock_snapshot.go`, `internal/capabilities/script/handler_preflight_stock.go`
**Evidenza:** 23/12: **771 MB** di asset offerti in prewarm e non usati dal piano finale nei 12 job riusciti; payload Whack con la cartella “Corrado Malanga” hanno prodotto 19 warning `la cartella non appartiene al prodotto` per job, con preflight verde.

[Indice della wave](00-INDEX.md) · Correlati: [TP-02](TP-02-stock-bounds-registrazione-preflight.md), [TP-11](TP-11-profilo-editoriale-payload.md), [SG-06](../script-generate-20261220/06-stock.md)

## Problema

Il prewarm costruiva il manifest dal catalogo della cartella/pool, non dagli asset che il piano userà effettivamente: si trasferivano centinaia di MB che nessuno avrebbe toccato. In parallelo, il controllo di appartenenza della cartella stock al progetto era un warning: un pool di un altro prodotto passava il preflight e "sporcava" il payload.

## Dove intervenire

- [`remote_final_job_prewarm.go`](../../../internal/app/modules/script/remote_final_job_prewarm.go)
- [`remote_final_job_stock_snapshot.go`](../../../internal/app/modules/script/remote_final_job_stock_snapshot.go)
- [`handler_preflight_stock.go`](../../../internal/capabilities/script/handler_preflight_stock.go)

## Soluzione passo per passo

1. **Manifest di prewarm = asset del piano.** Estrarre dal piano finale l'insieme esatto degli `asset_id` referenziati (visual, audio, fixed, BGM/SFX) e prewarmare solo quelli, deduplicati. Nessun "scorri la cartella".
2. **Misura del risparmio.** Metriche `prewarm_assets_requested`, `prewarm_assets_used`, `prewarm_bytes`; nel report di job la differenza deve essere 0 per gli asset non referenziati dal piano.
3. **Appartenenza cartella stock come errore.** Se un payload usa una cartella pool non legata al progetto (relazione di catalogo, non solo nome), il preflight deve emettere errore bloccante `STOCK_FOLDER_FOREIGN` con l'ID cartella e il progetto atteso, non un warning.
4. **Mantenere i warning informativi.** Un warning può restare solo per elementi già autorizzati (es. stessa cartella tramite alias); mai su pool di un altro prodotto.
5. **Cache e riuso.** Se gli asset del piano sono già caldi sul worker (CAS), il prewarm non li richiede di nuovo; log esplicito dei riusi.
6. **Fixture di regressione.** Payload Whack con cartella Malanga → preflight rosso; payload con 35 clip Whack → prewarm = esattamente quegli asset e nessun byte extra.

## Test da aggiungere

- Prewarm con piano che referenzia 5 asset su una cartella da 50 → 5 richiesti, 0 extra.
- Cartella pool di altro progetto → errore bloccante.
- Alias della stessa cartella → accettato.
- Asset già in cache → nessun nuovo download.

```bash
cd refactored
go test ./internal/app/modules/script ./internal/capabilities/script -run 'Prewarm|StockPool|StockFolder' -count=1
```

## Criteri di chiusura

- [ ] Byte di prewarm non usati = 0 nei job riusciti.
- [ ] Cartella stock estranea = errore di preflight.
- [ ] Evidenza live: report di un job con `prewarm_assets_used == prewarm_assets_requested`.

## Non fare

- Non creare copie o nuove sottocartelle Drive per far passare il pool.
- Non trasformare in errore i warning legittimi di alias.

## Stato operativo — 2026-12-23

- Prewarm ora offre per identità le clip esplicite del `media_plan` (`collectMediaPlanClipIDs`: intro, post-segmenti, assignment, sources) invece di basarsi solo sul pool speculativo; test in `remote_final_job_prewarm_test.go`.
- Cartella stock estranea al progetto = errore bloccante `STOCK_FOLDER_FOREIGN` (`handler_preflight_stock.go`), test aggiornato `TestScriptPreflightRejectsStockFolderFromAnotherProject`.
- Resta: misura live `PrewarmOfferedAssets == PrewarmUsedAssets` su un job riuscito.

**Evidenza live 2026-12-24 (server `d4daf1113`):** preflight dei payload Whack (`…-v21`, `whack100_arrested_v23`) → `ok:true`, nessun errore `STOCK_FOLDER_FOREIGN`. Resta la misura `prewarm_assets_used == prewarm_assets_requested` su un job riuscito.

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Log 23/12 notturno: prewarm verso il Master fallito con `HTTP 400 {"error":"source_uri_rejected"}` su tutti i job; `buildFinalJobPrewarmItems` preferiva `source_uri` anche quando il catalogo aveva `drive_file_id`.
- Fix applicato in `internal/app/modules/script/remote_final_job_prewarm.go` (preferenza `drive_file_id` in step 1 e 1b) + test `TestBuildFinalJobPrewarmItemsPrefersDriveIDOverSourceURI`; in attesa di deploy e nuovo job con `prewarm_assets_used == prewarm_assets_requested`.


## Verifica post-deploy — 2026-12-24 08:05 UTC

- Fix `a70b20d04` deployato su `6ad4d0278`, canary `job_1798099075371201718_66d6ac98` riuscito.
- Prewarm ancora rifiutato dal Master: `HTTP 400 source_uri_rejected`, perché per gli asset objectstore/senza drive id invia la signed `source_uri` (host non in allowlist del Master 51). Criterio live `used == requested` non ancora soddisfatto; serve intervento lato Master.


## Lato Master — 2026-12-24 (`VeloxEditiingg` commit `2c1f9aec` (in attesa di push/release))

- Aggiunti `reason` e `host` alla risposta `400 source_uri_rejected`; la causa del canary 24/12 è `allowlist_miss` verso l'IP objectstore `77.93.152.122`.
- Azione live Master 51: allowlist dell'host objectstore in `VELOX_ALLOWED_EXTERNAL_DOMAINS` e redeploy.
