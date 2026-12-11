# 12 — `GetFileMeta` seriale aggiunge ~40 s per job

**Data:** 2026-12-11
**Priorità:** P0 (regressione introdotta dal fix delle size stantie)
**Area:** `internal/app/modules/script/remote_final_job_resolve.go`
**Stato:** `CHIUSO-CODICE` in `ec003941c`; misura live `APERTA`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- Nuovo resolver catalogo-first in
  `internal/app/modules/script/remote_final_job_stock_size.go`:
  1. size certificata dal catalogo (batch, una query per job);
  2. fallback su `asset_locations` locale;
  3. `GetFileMeta` Drive **solo** se il catalogo non ha una size valida.
- Contatori in `RemoteFinalJobTiming`:
  `stock_size_catalog`, `stock_size_fallback`, `stock_size_drive_calls`,
  azzerati per job e stampati nell'evento di handoff.
- 5 test coprono hit catalogo, fallback, dedup e assenza totale.

Residuo: la misura `handoff_resolve_ms < 5 s` su un job reale richiede il
Producer distribuito e il DB (ticket `consolidation-20261211/07`). Il criterio
`stock_size_drive_calls=0` è verificabile nei log appena il binario è live.

## 1. Sintomo

Nell'handoff final job il Producer risolve ogni asset stock con una chiamata
Google Drive seriale `GetFileMeta`. Con 113 asset:

```text
final_job handoff resolve_ms=40083 unique_resolved=113 dedup_hits=0
```

Quaranta secondi di wall time prima del render, per un'informazione (la
size) che il catalogo dovrebbe già avere.

## 2. Evidenza verificata

- `remote_final_job_resolve.go:190-210`:

```go
size := saved.SizeBytes()
meta, metaErr := a.stock.GetFileMeta(ctx, id)
if metaErr == nil && meta != nil && meta.Size > 0 {
    size = meta.Size
}
```

La chiamata è **incondizionata**, dentro il loop per asset.
- Sessione: `handoff_resolve_ms=40083`, `unique_resolved=113`.
- Il commit `d177b02c1` l'ha introdotta per evitare size stantie dopo un
  upload in place; il problema è il costo, non la necessità.
- `reconcile-drive-identities` e l'ingest ora possono rendere la size del
  catalogo autorevole.

## 3. Causa

1. La dimensione corrente è stata risolta a runtime, per ogni file, invece
   di riconciliarla alla fonte.
2. Il loop è seriale: 113 round-trip Drive, ognuno con latenza di rete.
3. Non c'è cache per run né un limite di concorrenza.
4. La size salvata è considerata inaffidabile per definizione, quindi il
   fallback locale non viene mai usato.

## 4. Procedura completa

### Passo 1 — Rendere la size del catalogo autorevole

All'ingest e alla riconciliazione:

- scrivere `asset_locations.file_size_bytes` e `media_assets.metadata_json.size_bytes`
  nella stessa transazione dello SHA;
- aggiungere `size_source` (`drive_meta`, `ingest`, `reconciled`) e
  `size_verified_at`;
- se il file Drive viene aggiornato in place, la riconciliazione deve
  aggiornare la size e lo SHA insieme, non solo lo SHA.

### Passo 2 — Usare il catalogo nell'handoff

In `stockDriveReference`:

```go
size := saved.SizeBytes()
if size <= 0 {
    size = a.media.DriveLocationSize(ctx, id) // locale, no rete
}
if size <= 0 {
    // unico caso in cui serve Drive
    meta, err := a.stock.GetFileMeta(ctx, id)
    ...
}
```

Regola: `GetFileMeta` solo se la size è assente o se
`metadata.size_stale=true`. Non per ogni asset.

### Passo 3 — Se serve la verifica corrente, farla in parallelo

Se il contratto richiede la size corrente per tutti:

- pool di 8 worker (`errgroup`/`concurrent.Map`);
- timeout per chiamata 2 s, deadline totale 5 s;
- cache per run `map[driveID]size`;
- su 404: marcare l'asset come non risolvibile e fallire con l'ID, non
  ritentare 113 volte.

Schema:

```go
sizes, err := concurrent.Map(ctx, ids, 8, func(ctx context.Context, _ int, id string) (int64, error) {
    meta, err := a.stock.GetFileMeta(ctx, id)
    if err != nil { return 0, err }
    return meta.Size, nil
})
```

### Passo 4 — Test e misura

- 113 asset con size verificata → **0** chiamate Drive.
- 1 asset con size mancante → 1 chiamata.
- 113 asset con size stantia → 113 chiamate ma in parallelo, p95 < 5 s.
- Timeout di una chiamata → errore tipizzato con l'ID, non hang.

```bash
cd refactored
go test ./internal/app/modules/script/ -run 'StockDriveReference|Resolve' -count=1
```

Misura live: `handoff_resolve_ms` nel result del job; target < 5.000 ms su
113 asset.

### Passo 5 — Osservabilità

- Aggiungere `size_source` e `size_calls` al result dell'handoff.
- Allarme se `size_calls > 0` in un job con catalogo riconciliato.

## 5. Verifica

```bash
cd refactored
go test ./internal/app/modules/script/ -run TestStockDriveReference -count=1
go test ./internal/platform/postgres/media/ -run DriveLocationSize -count=1
```

Live: rieseguire un payload con 113 stock e leggere
`handoff_resolve_ms`; deve essere < 5 s e `size_calls=0`.

## 6. Criteri di accettazione

- [ ] Nessuna chiamata Drive per asset con size verificata.
- [ ] Le chiamate residue sono parallele e con timeout.
- [ ] `handoff_resolve_ms` < 5 s su 113 asset.
- [ ] La size è riconciliata con SHA nello stesso commit di ingest.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Tornare alla size del catalogo senza riconciliazione riapre il bug delle
  size stantie: il Passo 1 è obbligatorio.
- Non alzare la concorrenza oltre 8: Drive rate-limita e il guadagno si
  annulla.
- Una size 0 non è "unknown": è un errore tipizzato, non un fallback
  silenzioso.
