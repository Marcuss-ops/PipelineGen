# TP-02 · Stock bounds e registrazione asset già nel preflight

**Stato:** PRONTO (codice+test; live da certificare)
**Priorità:** P0
**Area:** `internal/capabilities/script/handler_preflight_stock.go`, `internal/kernel/script/clip_window.go`, `internal/capabilities/script/handler_preflight.go`, `internal/app/wiring/scriptpreflight/stock_gate.go`
**Evidenza:** 27 fallimenti a `PUBLISHING_DOCUMENTS` (1.350 minuti) con cause anticipabili: `source_range_out_of_bounds` (4,791666 s richiesti su asset certificato da 4,041667 s), `ASSET_NOT_REGISTERED` (6 job), `ffprobe timeout`. Il preflight pubblicava tutte le durate degli asset e accettava comunque finestre impossibili.

[Indice della wave](00-INDEX.md) · Correlati: [TP-07](TP-07-finestre-clip-microclip.md), [TP-13](TP-13-prewarm-mirato-cartella-stock.md), [SG-02](../script-generate-20261220/02-finestre-audio-video.md), [SG-06](../script-generate-20261220/06-stock.md), [SG-07](../script-generate-20261220/07-asset-remoti.md)

## Problema

Il preflight verificava l'appartenenza al pool ma non che la finestra chiesta `(start_ms, duration_ms)` stesse dentro la durata **misurata** dell'asset, né che l'asset fosse registrato e pronto nell'assembly. La stessa regola di finestra era duplicata in tre punti (preflight, editorial slot, final job builder) con interpretazioni diverse. Risultato: il payload passava il preflight verde e il final job rifiutava dopo coda e render.

Inoltre il working tree del 23/12 ha cambiato la semantica di `ResolveClipPlaybackWindow`: ora **clampa** la finestra alla durata certificata invece di rifiutare (vedi [TP-07](TP-07-finestre-clip-microclip.md)). Il preflight deve quindi riportare il clamp come warning con la durata effettiva, non lasciare che il final job lo scopra dopo.

## Dove intervenire

- [`handler_preflight_stock.go`](../../../internal/capabilities/script/handler_preflight_stock.go) — `assetWindowPreflightCheck`, `validateRequestedFramesAgainstCatalog`
- [`clip_window.go`](../../../internal/kernel/script/clip_window.go) — unica regola `ResolveClipPlaybackWindow`
- [`handler_preflight.go`](../../../internal/capabilities/script/handler_preflight.go) — campi `RequestedDurationMS`, `AvailableVideoDurationMS`, `AvailableFrames`, `FPSNum/FPSDen`
- [`stock_gate.go`](../../../internal/app/wiring/scriptpreflight/stock_gate.go) — wiring del gate
- [`handler_preflight_stock_test.go`](../../../internal/capabilities/script/handler_preflight_stock_test.go), [`stock_source_window_test.go`](../../../internal/capabilities/script/stock_source_window_test.go)

## Soluzione passo per passo

1. **Una sola regola di finestra.** Tutti i chiamanti (preflight stock, preflight editoriale, final job builder, audio fixed window) devono usare `scriptpkg.ResolveClipPlaybackWindow(start, duration, catalog)`; nessun `if` locale su `end > catalog`. Il working tree lo applica in `handler_preflight_stock.go` e `handler_preflight_editorial.go`.
2. **Misurare audio e video separatamente.** Per i clip con traccia audio la finestra deve stare dentro `min(video_stream, audio_stream)`, non solo dentro il container. Un clip 4,041667 s certificato non può accettare 4,791666 s in nessuno dei due stream. Se i due stream differiscono oltre tolleranza, il preflight deve segnalare l'asset, non scegliere il maggiore.
3. **Bounds e frame.** `validateRequestedFramesAgainstCatalog` deve rifiutare `start_ms/duration_ms` negativi e `start_ms >= catalog` (errore strutturale); per il resto applica il clamp e pubblica `CLIP_WINDOW_CLAMPED` con dichiarato vs certificato. Il report deve contenere `requested_duration_ms`, `available_video_duration_ms`, `available_frames`, fps, `certificate_status`.
4. **Registrazione e prontezza dell'asset come errore bloccante.** Per ogni `asset_id` referenziato (stock, intro, post_segments, overlay, bgm/sfx) il preflight deve verificare che esista nel catalogo media e che sia `assembly-ready` (registrato sul worker, non solo presente in Drive). `ASSET_NOT_REGISTERED` deve uscire dal preflight con l'ID e il segmento, non dal final job.
5. **Niente fallback silenziosi.** Se la durata certificata manca (`known=false`) il preflight non deve saltare il controllo: deve emettere `ASSET_DURATION_UNVERIFIED` bloccante, perché il final job non avrà modo di indovinarla. I test che oggi saltavano l'asset non misurato vanno aggiornati.
6. **Timeout ffprobe come warning operativo, non come fallimento a valle.** Se il probe locale dell'asset va in timeout, il preflight deve dire quale asset e perché, con codice `ASSET_PROBE_TIMEOUT`, e non lasciare partire il job (il worker riproverà e fallirà a `PUBLISHING_DOCUMENTS`, che è il caso peggiore).
7. **Replay dei 27 fallimenti.** Estrarre dai job falliti i payload che hanno prodotto `source_range_out_of_bounds` e `ASSET_NOT_REGISTERED` e verificarli con `VELOX_PREFLIGHT_ONLY=1`: tutti devono essere rifiutati in preflight con il codice giusto.

## Test da aggiungere

- Finestra `4,791666 s` su catalogo `4,041667 s` → clamp a `4,041667 s` + warning `CLIP_WINDOW_CLAMPED`, nessun errore se il resto è valido.
- `start_ms >= catalog` → errore strutturale.
- Stream audio più corto del video → rifiuto con l'asset e i due valori.
- Asset assente dal catalogo → `ASSET_NOT_REGISTERED` in preflight.
- Stato certificazione `catalog_only` vs `physical_sha_verified` riportato nel report.

```bash
cd refactored
go test ./internal/capabilities/script ./internal/kernel/script ./internal/app/wiring/scriptpreflight -count=1
```

## Criteri di chiusura

- [ ] Zero job rifiutati a `PUBLISHING_DOCUMENTS` per `source_range_out_of_bounds` o `ASSET_NOT_REGISTERED`.
- [ ] Una sola implementazione di risoluzione finestra usata da preflight e final job.
- [ ] Il report di preflight mostra la finestra effettiva e la provenienza della durata.
- [ ] Replay dei 27 fallimenti: tutti bloccati prima del submit.
- [ ] Evidenza live: preflight negativo con asset di 4,04 s e finestra 4,79 s; e un job valido che supera il preflight con la durata clampata.

## Non fare

- Non reintrodurre il rifiuto per finestra più lunga della clip: la regola del 23/12 è clampare (TP-07).
- Non duplicare il calcolo delle durate nel preflight: usare le misure del gate asset.

## Stato operativo — 2026-12-23

- `CLIP_WINDOW_CLAMPED` e clamp alla durata certificata in `handler_preflight_stock.go`; `STOCK_SOURCE_RANGE_OUT_OF_BOUNDS` per stock binding e pool (asset più corto).
- Codici typed aggiunti: `ASSET_NOT_REGISTERED`, `ASSET_DURATION_UNVERIFIED`, `ASSET_PROBE_TIMEOUT`/`ASSET_PROBE_FAILED` con test dedicati (`stock_source_window_test.go`).
- Resta: stream audio separato non modellato in `AssetPreflightFact` (nessun campo `audio_stream_duration_ms` nel catalogo) e replay live dei 27 fallimenti dopo il deploy.

**Evidenza live 2026-12-24 (server `d4daf1113`):** preflight reale con `whack100_...-finaljob-v21` → `ok:true` (finestre e durate clampate nel report); negativo `…-v18` → `ok:false` con codice stabile `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`. Resta il replay dei 27 fallimenti storici e il caso asset 4,04 s / finestra 4,79 s, che richiedono un payload dedicato.

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
