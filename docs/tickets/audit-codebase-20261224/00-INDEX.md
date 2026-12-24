# Wave AC — Indice · 2026-12-24

**Stato:** 0/10 CHIUSI · 10/10 APERTI (audit strutturale appena eseguito)
**Obiettivo:** [GOAL.md](GOAL.md)

| ID | Ticket | Priorità | Stato | Evidenza principale |
|---|---|---|---|---|
| [AC-01](AC-01-outbox-delivery-latency.md) | Latenza consegna outbox: 46% del wall time dei job clip | P0 | APERTO | 191,4 min di `outbox_wait` su 15 job (628 segmenti) |
| [AC-02](AC-02-builder-hub-split.md) | `builder.go` hotspot n.1: 920 LOC, 144 CC, 69 commit/90gg | P0 | APERTO | viola `max_lines_per_file_strict`, 5 file toccati per ogni regola payload |
| [AC-03](AC-03-failure-class-rule-table.md) | `classifyRunFailure`: CC 56, catena `if has(...)` | P1 | APERTO | fonte storica dei falsi `terminal failure` |
| [AC-04](AC-04-index-request-envelope-ssot.md) | Doppio envelope `asset.index.requested` (postgres vs sqlite) | P1 | APERTO | **drift reale**: `embedding_version` e `target_index_version` diversi tra i due emettitori |
| [AC-05](AC-05-layering-platform-capabilities.md) | 115 inversioni `platform → capabilities` | P1 | APERTO | `platform/drive`, `rustexec`, `postgres/media`, `sqlite/*` importano il layer business |
| [AC-06](AC-06-file-size-gate.md) | 15 file oltre il gate di 800 LOC | P2 | APERTO | `archcheck` violato: 15× `max_lines_per_file_strict` |
| [AC-07](AC-07-pacchetti-orfani.md) | Package orfani e dead code | P2 | APERTO | 12 package raggiungibili solo da test o da nessuno |
| [AC-08](AC-08-context-background-audit.md) | 121 `context.Background()` e 81 `go func` senza recover | P2 | APERTO | percorsi con timeout/cancellazione assenti |
| [AC-09](AC-09-script-ops-duplicati.md) | Script ops duplicati (clone 156 blocchi) | P3 | APERTO | `verify_enrichment.go` copiato in due job |
| [AC-10](AC-10-folderhierarchy-thin-command.md) | `cmd/folderhierarchy` viola `thin_command` | P2 | APERTO | 435 LOC di logica nel `main` |

## Ordine di esecuzione consigliato

1. **AC-01** (guadagno immediato sul tempo, può partire da config + metrica)
2. **AC-04** (bug di business logic reale: drift envelope)
3. **AC-02** (hotspot n.1; sblocca il gate di dimensione)
4. **AC-03** → **AC-05** (una famiglia per volta) → **AC-10** → **AC-06** → **AC-07** → **AC-08** → **AC-09**

## Verifica complessiva wave

```bash
cd refactored
go build ./...
go vet ./internal/... ./cmd/...
go test ./... -count=1
go run ./cmd/archcheck --root . | jq '{passed, violations: (.violations|length)}'
```
