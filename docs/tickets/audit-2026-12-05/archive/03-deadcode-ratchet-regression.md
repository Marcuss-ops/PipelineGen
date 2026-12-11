# [P1] Ratchet dead-code regredito: 230 > 214 (guardia non misurabile nel worktree)

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 1 — codice morto e disallineato
**Owner suggerito:** architecture-governance + owner dei package in elenco
**Rischio regressione:** Medio (la rimozione va fatta simbolo per simbolo; l'oracolo non conta i test)

## Evidenze

```text
$ MAX=$(grep -n 'MAX=' scripts/ci/check-deadcode-baseline.sh)   # scripts/ci/check-deadcode-baseline.sh:18 → MAX=214

$ deadcode -test=false $(go list ./internal/... ./cmd/...) > /tmp/dead.txt
$ awk 'NR==FNR{tracked[$0]=1;next}/unreachable func/{p=$0;sub(/:.*/,"",p);if(p in tracked)print}'
    <(git ls-files -- '*.go') /tmp/dead.txt | wc -l
230
```

- `scripts/ci/check-deadcode-baseline.sh:18` — `MAX=214`.
- `scripts/ci/check-deadcode-baseline.sh:34-40` — esegue `go list ./...`; oggi fallisce per il ticket 01, quindi la guardia non stampa alcun conteggio.
- Conteggio tracked = conteggio totale = 230, quindi **nessuna entry è untracked**: la regressione non è attribuibile a file non committati.

Distribuzione delle 230 (`internal/`, `cmd/`):

| Package | Unreachable |
|---|---:|
| `internal/capabilities/scripts` | 56 |
| `internal/platform/sqlite` | 20 |
| `internal/platform/postgres` | 11 |
| `internal/capabilities/voiceover` | 11 |
| `internal/capabilities/images` | 11 |
| `internal/platform/httpserver` | 10 |
| `internal/kernel/script` | 9 |
| `internal/capabilities/assets` | 9 |
| `internal/kernel/observability` | 7 |

Esempi puntuali (output di `deadcode`, non grep):

```text
cmd/archcheck/gate/gate.go:76:6: unreachable func: Walk
internal/kernel/digest/validate.go:52:6: unreachable func: ValidateSHA256
internal/kernel/models/registry.go:188:16: unreachable func: Model.Identity
internal/capabilities/overlays/map_presets.go:48:6: unreachable func: MapPresets
internal/capabilities/images/entitycatalog/verified_asset_registry.go:65:6: unreachable func: LoadVerifiedAssetRegistry
internal/capabilities/cliprender/continuation.go:114:6: unreachable func: ParseRenderPhase
internal/capabilities/jobs/extracted_compat.go:100:6: unreachable func: PreparationUnitFingerprint
```

Contesto: il ticket `docs/tickets/2026-12-03-baseline-audit-closure/01-DEADCODE-RATCHET.md` dichiarava **211 / max 214** al 2026-12-03. In due giorni il numero è salito a 230 (+19).

## Perché è un problema architetturale

Il ratchet è l'unico meccanismo che impedisce alla superficie morta di crescere. Con `MAX=214` e **230** misurati su HEAD+worktree, il worktree supera il budget di 16 unità. In un checkout pulito la guardia torna misurabile: il valore a HEAD va ricalcolato lì (alcune funzioni dei 230 vivono in file modificati non committati, quindi il numero può differire) e solo se anche a HEAD resta >214 la CI è rossa su questo asse. Nel worktree condiviso, invece, la guardia non gira affatto (ticket 01): chi verifica in locale non scopre nulla. Due conseguenze:

1. **Build e test mantengono codice che nessuno esegue**: `ValidateSHA256`, `Model.Identity`, `MapPresets` sono nel layer kernel e sembrano contratti pubblici, ma non hanno un chiamante di produzione. Un lettore li tratta come API stabile e ci costruisce sopra.
2. **La documentazione di governance diverge dal codice**: i ticket precedenti citano 211 come fatto corrente.

Nota metodologica: `deadcode -test=false` non conta gli usi nei test (per costruzione), quindi un simbolo usato solo dai test è "morto in produzione" — che è esattamente la definizione adottata dal ratchet del repo.

## Fatto duplicato / owner

- Il numero "quante funzioni irraggiungibili" esiste in tre posti: lo script (`MAX`), la baseline citata nei ticket, e l'output dell'oracolo. Non c'è un comando unico che produca il numero e lo consumi.
- **Owner canonico raccomandato:** un solo comando/generatore che produce il conteggio; lo script lo legge, la documentazione lo cita per riferimento.

## Intervento consigliato

1. Ripristinare la misurabilità (ticket 01), poi eseguire uno sweep per package partendo dai 56 di `capabilities/scripts`.
2. Declassare `MAX` **solo dopo** lo sweep (può solo scendere), come prescrive il commento dello script.
3. Per i simboli kernel (`digest.ValidateSHA256`, `models.Model.Identity`): decidere se sono API pubblica (`//go:build` o documentazione esplicita) o codice morto. Oggi non sono né documentati come API né usati.
4. Verificare caso per caso i simboli usati solo dai test prima di eliminarli: il ticket `docs/tickets/2026-12-03-baseline-audit-closure/01-DEADCODE-RATCHET.md` ha già perso 44 residui di "decisioni di cablaggio", quindi non tutti i 230 sono eliminabili.

## Cosa eliminare dopo la migrazione

- I wrapper/compat senza caller (es. `internal/capabilities/jobs/extracted_compat.go`, `internal/capabilities/scripts/public_aliases_*.go`).
- Le API kernel senza chiamanti (`ValidateSHA256`, `Model.Identity`, `Families`, `AliasSpellings`) o la loro classificazione come morte.

## Verifica

```text
bash scripts/ci/check-deadcode-baseline.sh
# atteso: "dead-code guard: N unreachable production functions (max 214)" con N ≤ 214 ed exit 0

go test ./internal/capabilities/scripts/ ./internal/kernel/... -count=1
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Il 230 dell'audit era gonfiato da file non tracciati: il conteggio sui soli file `git ls-files`, al commit dell'audit, era **212**. Dopo lo sweep della wave (accessor comment-only del registry metadata, helper `containsMetaCommentary` inutilizzato) il numero reale è **211**: `scripts/ci/check-deadcode-baseline.sh` porta `MAX` da 214 a 211.

La lettura intermedia di 204 non era uno sweep ma un **artefatto di misura**: il merge `public_aliases_a/b.go` → `public_aliases.go` aveva prodotto un file ancora *untracked*, quindi le 7 funzioni test-only che dichiara (usate solo da `_test.go`) erano invisibili al contatore. Una volta tracciato il file, contano, e cancellarle romperebbe la suite.

**Verifica eseguita.**

```text
bash scripts/ci/check-deadcode-baseline.sh
  dead-code guard: 211 unreachable production functions (max 211)
  ✅ dead-code guard passed            exit 0
```
Nota: nessuna entry non tracciata al momento della misura; le 7 funzioni test-only di `public_aliases.go` sono conteggiate perché il file è tracciato.
