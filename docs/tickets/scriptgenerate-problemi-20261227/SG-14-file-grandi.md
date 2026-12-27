# SG-14 — Spezzare preflight.go e handler_preflight_stock.go

**Stato:** FATTO
**Priorità:** P3
**Area:** `script.preflight` / manutenibilità
**Evidenza:** split preflight_report.go, preflight_assets.go, generation_handler_failure.go, generation_handler_disk.go (all <600 lines)

## Problema
`handler_preflight_stock.go` ha 796 righe, `handler_preflight.go` 702, `generation_handler.go` 747. Sono file che concentrano più responsabilità e rendono difficile il code review e il testing mirato.

Evidenza: `wc -l` del 2026-12-27.

## Soluzione strutturale
Split per regola, non per tipo di codice. Ogni file deve avere una responsabilità e un test dedicato.

### File: `handler_preflight_stock.go`
- `handler_preflight_stock_resolve.go`: risoluzione reference e chiamata reader.
- `handler_preflight_stock_pool.go`: `checkStockPool`, verdetto pool.
- `handler_preflight_stock_summary.go`: `collectStockSummary` e warning.
- `handler_preflight_stock_render.go`: formattazione errori/warning.

### File: `handler_preflight.go`
- `preflight_report.go`: struct `preflightReport` e helper di append.
- `preflight_collectors.go`: orchestrazione.
- `preflight_assets.go`: asset e sottotitoli.
- `preflight_delivery.go`: publishing/Drive folder/handoff.

### File: `generation_handler.go`
- `generation_handler.go`: entrypoint e lane.
- `generation_handler_failure.go`: classificazione fallimenti e retry.
- `generation_handler_disk.go`: disk gate.

### Vincoli
- Nessun cambiamento di comportamento.
- Eseguire `gofmt` e `go test ./...` dopo ogni split.
- Aggiornare gli import e i test; non creare pacchetti nuovi se non necessario.

### Test di chiusura
- Build e test verdi.
- `wc -l` sotto 600 righe per i file toccati.
- Nessuna funzione esportata cambiata di firma.
