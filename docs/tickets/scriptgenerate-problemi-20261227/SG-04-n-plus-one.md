# SG-04 — Eliminare N+1 su asset e sottotitoli

**Stato:** FATTO
**Priorità:** P1
**Area:** `script.preflight` / media catalog
**Evidenza:** AssetPreflightBatchReader/ClipSubtitleBatchProber in preflight_report.go; preflight_assets.go; preflight_batch_test.go

## Problema
`collectPreflightAssets` risolve ogni `ClipRequirement` con una chiamata al reader; `collectPreflightSubtitles` ripete probe per ogni clip, finestra e lingua. I costi crescono linearmente e il preflight diventa lento su payload con molti clip.

Evidenza: `handler_preflight_split.go:123`, `collectPreflightSubtitles` nello stesso file.

## Soluzione strutturale
Aggiungere un'interfaccia batch al lettore asset e usare una query indicizzata; per i sottotitoli aggregare le richieste per `clip_id` e deduplicare lingue/finestre.

### File: `internal/capabilities/script/handler_preflight.go` (interfacce)
```go
type AssetPreflightBatchReader interface {
    PreflightAssetFactsBatch(ctx context.Context, ids []string) (map[string]AssetPreflightFact, error)
}
type ClipSubtitleBatchProber interface {
    ProbeClipSubtitleWindows(ctx context.Context, reqs []SubtitleProbeRequest) (map[string]error, error)
}
```

### File: `internal/capabilities/script/handler_preflight_split.go`
1. Raccogliere tutti i `ClipID` unici in `ids`.
2. Se il reader implementa il batch, chiamare una sola volta; altrimenti fallback sul loop attuale (compatibilità).
3. Costruire un indice `map[string]AssetPreflightFact` e popolare i check senza query dentro il loop.
4. Per i sottotitoli, costruire `[]SubtitleProbeRequest{ClipID, Language, StartMS, EndMS}` deduplicata e chiamare il batch.

### File: `internal/app/wiring/...` / adapter
Implementare il metodo batch sul `pgmedia.OperatorInventoryReader` con:
```sql
SELECT ... FROM media_assets a
LEFT JOIN media_embeddings e ON ...
WHERE a.id = ANY($1)
```
e una singola query per i `text_tracks` (o `unnest`).

### Test di chiusura
- Fake reader che conta le chiamate: con 50 clip il batch esegue 1 chiamata.
- Ordine dei check e messaggi di errore invariati.
- Benchmark preflight prima/dopo su payload con 20+ clip.
