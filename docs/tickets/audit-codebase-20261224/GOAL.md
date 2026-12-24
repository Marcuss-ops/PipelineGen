# GOAL — Wave AC (audit codebase 2026-12-24)

**Obiettivo:** chiudere i 10 problemi strutturali misurati dall'audit del 2026-12-24 su
`refactored/` (PipelineGen): latenza outbox, hotspot di complessità, duplicazione di
business logic tra i due piani di persistenza, inversioni di layering, file oltre il gate
di dimensione, package orfani, `context.Background()`, script duplicati, comando non thin.

**Metodo:** ogni ticket è auto-contenuto, cita file e righe reali, e descrive la modifica
a livello di codice con test e criteri di chiusura verificabili. Nessun ticket si chiude
senza evidenza (`go test`, `archcheck`, o dato live).

**Numeri di partenza (misurati il 2026-12-24):**

| Metrica | Valore |
|---|---:|
| File Go (no test) | 6.408 |
| LOC Go | 1.151.688 |
| Package `internal/` | 432 |
| `go build ./...` (cache calda) | 22,1 s |
| Funzioni CC ≥ 40 | 66 (3 ≥ 60) |
| File > 800 LOC (violazioni `archcheck`) | 15 |
| Violazioni di layering `platform → capabilities` | 115 |
| Blocchi duplicati ≥ 8 righe | 2.718 |
| `outbox_wait` sui 15 job clip del 24/12 | 191,4 min su ~420 min (46%) |
