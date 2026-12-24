# ST-05 · Prewarm asset: in clip-only non deve scaldare il pool speculativo

**Stato:** PRONTO (codice + test offline) · chiusura live da certificare
**Priorità:** P1
**Area:** prewarm asset verso il Master (`remote_final_job_prewarm.go`)

[Indice wave](00-INDEX.md) · Correlati: [ST-02](ST-02-finalizzatore-locale-clip-only.md)

## Problema ed evidenza

Job v21 (`job_1798046380330001976_80c4cd52`), `media_mode=clip_only`, 46 clip esplicite:

- `prewarm_offered_assets: 21`, `prewarm_offered_bytes: 262.762.870`
- `prewarm_wasted_assets: 21`, `prewarm_wasted_bytes: 262.762.870`
- `prewarm_used_assets` implicito = 0

Cioè: il prewarm ha offerto al Master **solo** 21 clip del pool speculativo Drive, nessuna
delle 46 clip realmente usate dal piano, e il worker le ha scaricate tutte invano (262 MB).
Subito dopo, `segment_prep` ha comunque copiato 35 finestre e scaricato 437 MB.

## Causa strutturale (file per file)

`internal/app/modules/script/remote_final_job_prewarm.go`, `buildFinalJobPrewarmItems`:

1. **Step 1b (TP-13)** offriva le clip del `media_plan` solo con `SourceURI/URL` https:
   `if !strings.HasPrefix(source, "https://") { continue }`. Le clip del catalogo
   indicizzato hanno `DriveFileID` e nessun URL pubblico → **tutte scartate**. Lo step 2
   invece accettava già `DriveFileID`: la regola non era allineata.
2. **Step 3 (pool)** espandeva il folder del pool appena `FinalJobStockPoolFolder(req)`
   rispondeva, senza guardare `req.MediaMode`. In `clip_only` il builder
   (`final_job_payload_builder.go`: `poolSlot = stockPoolFolderID != "" && (scene.Stock.PoolSlot || media_mode == stock_only)`)
   non entra mai in `appendExpandedStockPoolScene`, quindi ogni byte scaricato è sprecato.

## Soluzione implementata

Sempre in `internal/app/modules/script/remote_final_job_prewarm.go`:

1. **Step 1b accetta `DriveFileID`** quando non c'è un URL https: stessa forma dello step 2
   (`item.DriveFileID = driveID`). Così il prewarm scalda **le clip reali** del piano e
   l'handoff le ritrova nella cache (risoluzione già memoizzata). Fallisce chiuso se mancano
   sia URL sia Drive id.
2. **`finalJobPrewarmPoolNeeded(req)`**: restituisce `false` quando
   `req.MediaMode == MediaModeClipOnly`; lo step 3 esce prima di listare il folder. Pool
   speculativo mantenuto per `stock_only`, `mixed` e vuoto (comportamento storico).

**Perché risolve strutturalmente:** il prewarm torna a offrire esattamente ciò che il
builder consumerà; per i piani clip-only elimina 262 MB di download e la lista folder/Drive
inutile, e sposta il beneficio del prewarm sulle clip vere.

## Test aggiunti

`internal/app/modules/script/remote_final_job_prewarm_test.go`:

- `TestFinalJobPrewarmPoolNeededSkipsClipOnly` (clip_only → false; stock_only/mixed/"" → true).

```bash
cd refactored
go test ./internal/app/modules/script -run 'Prewarm|CollectMediaPlan' -count=1 -timeout 180s
# ok github.com/Marcuss-ops/PipelineGen/internal/app/modules/script 1.647s
```

## Criteri di chiusura

- [x] Codice + test offline verdi.
- [x] `clip_only` non espande il pool; step 1b usa il Drive id come identità.
- [ ] Evidenza live: un nuovo job clip-only final mostra
      `prewarm_offered_assets ≈ clip del piano` e `prewarm_wasted_bytes` vicino a 0, con
      `prewarm_used_assets > 0`.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Canary clip-only del 23/12: prewarm richiesto ma rifiutato dal Master (`HTTP 400 source_uri_rejected`) per il bug del locator (vedi TP-13) — fix in attesa di deploy.
- La misura `prewarm_assets_used == prewarm_assets_requested` si potrà fare solo dopo il deploy del fix del locator.


## Verifica post-deploy — 2026-12-24 08:05 UTC

- Deploy del fix `a70b20d04` eseguito (server `6ad4d0278`, `/health` pulito) e canary `job_1798099075371201718_66d6ac98` `SUCCEEDED`.
- Il prewarm però fallisce ancora: `HTTP 400 {"error":"source_uri_rejected","index":0}`. Il fix preferisce ora `drive_file_id` quando presente, ma per i frammenti/asset objectstore il catalogo non espone un drive id e la `source_uri` firmata dell'objectstore viene rifiutata dal Master (allowlist `ValidateExternalURL` lato Master 51). Serve una correzione lato Master (repo VeloxEditiingg) o la pubblicazione su un dominio ammesso: ticket ancora aperto.


## Lato Master — diagnosi `source_uri_rejected` — 2026-12-24 (`VeloxEditiingg` commit `2c1f9aec` (in attesa di push/release))

- Il rifiuto nasce dall'allowlist SSRF del Master: l'objectstore pubblico di PipelineGen è un IP letterale (`77.93.152.122`) e con `VELOX_ALLOWED_EXTERNAL_DOMAINS` impostata un IP literal non matcha l'allowlist (`allowlist_miss`).
- La risposta `400 source_uri_rejected` ora include `reason`, `host` e `message` (senza echiare la URL firmata), così il deploy check/diagnosi dice esattamente cosa aggiungere in allowlist.
- Azione operativa sul Master 51: aggiungere l'host objectstore alla allowlist `VELOX_ALLOWED_EXTERNAL_DOMAINS` (oppure pubblicare l'objectstore su un dominio ammesso) e ridistribuire la release.

## Verifica post-deploy 2026-12-24 08:56 UTC (server `4a8555f99`)

Canary `job_1798102611562933506_efcec988` ancora `HTTP 400 source_uri_rejected` (`assets=2`, `refreshed=0`) nel log prewarm: il fix Producer è attivo ma la misura `prewarm_assets_used == prewarm_assets_requested` resta bloccata dall'allowlist del Master. Criterio live non ancora soddisfatto.
