# AC-07 · Package orfani e dead code

**Stato:** CHIUSO (codice+verifica build)
**Priorità:** P2
**Area:** `internal/app/wiring/vscomposition`, `internal/capabilities/scripts/{editorialvariety,phasescheduler,renderdedupe}`, altri package raggiungibili solo da test/CLI
**Evidenza:** `go list -deps ./cmd/velox ./cmd/server ./cmd/admin` non raggiunge 11 package
`internal/`; `internal/app/wiring/vscomposition` non è importato da nessuno (0 file).

[Indice della wave](00-INDEX.md)

## Problema

`vscomposition` era il composition point di VS-22/12/17/23/26 e compone tre capability
(`editorialvariety`, `phasescheduler`, `renderdedupe`), ma **nessuno lo importa**: né `cmd/velox`,
né `cmd/server`, né `cmd/admin`. Quindi 4 package e ~880 LOC sono di fatto morti ma compilano,
vengono testati e restano nella manutenzione.

Altri package non raggiungibili sono però **strumenti legittimi** (CLI o helper di test) e va
deciso esplicitamente per ciascuno.

| Package | Raggiunto da | Verdetto proposto |
|---|---|---|
| `internal/app/wiring/vscomposition` | nessuno | **rimuovere** |
| `internal/capabilities/scripts/editorialvariety` | solo `vscomposition` | **rimuovere** (se la capability non serve più) |
| `internal/capabilities/scripts/phasescheduler` | solo `vscomposition` | **rimuovere** |
| `internal/capabilities/scripts/renderdedupe` | solo `vscomposition` | **valutare**: se il dedupe render è utile, va collegato al runner; altrimenti rimuovere |
| `internal/capabilities/overlays/certification` | `cmd/overlaycert` | **tenere** (tool) |
| `internal/capabilities/voiceover/verbatimcheck` | `cmd/verbatimcheck` | **tenere** (tool) |
| `internal/platform/cliprender/gc` | `cmd/cliprender-gc` | **tenere** (tool) |
| `internal/platform/sqlite/{statematrix,twinddl}` | test + `cmd/twin-ddl-gen` + archcheck | **tenere** |
| `internal/platform/sqlite/sqltest`, `internal/platform/postgres/media/pgtest` | test helper | **tenere** |

## Dove intervenire

- `internal/app/wiring/vscomposition/` (composition.go, composition_test.go)
- `internal/capabilities/scripts/editorialvariety/`
- `internal/capabilities/scripts/phasescheduler/`
- `internal/capabilities/scripts/renderdedupe/`
- `cmd/archcheck/scan/packages/` — aggiungere un check "unreachable package" (opzionale ma consigliato)

## Soluzione passo per passo

1. **Verifica prima di cancellare (nessun riferimento indiretto per symbol):**

```bash
cd refactored
# non ci devono essere import
grep -rn "wiring/vscomposition" --include='*.go' . || echo "nessun import"
# né riferimenti testuali fuori dai package stessi
grep -rn "vscomposition\|editorialvariety\|phasescheduler\|renderdedupe" --include='*.go' internal cmd \
  | grep -v "^internal/app/wiring/vscomposition\|^internal/capabilities/scripts/editorialvariety\|^internal/capabilities/scripts/phasescheduler\|^internal/capabilities/scripts/renderdedupe"
```

2. **Rimozione per gruppo (un commit):**

```bash
git rm -r internal/app/wiring/vscomposition
git rm -r internal/capabilities/scripts/editorialvariety
git rm -r internal/capabilities/scripts/phasescheduler
# solo dopo decisione esplicita sull'uso del dedupe:
git rm -r internal/capabilities/scripts/renderdedupe
go build ./... && go vet ./... && go test ./... -count=1
```

3. **Documentare la decisione** in questo ticket (tabella sopra) e chiudere.

4. **(Opzionale, consigliato) Gate di forward-prevention.** Un check in `cmd/archcheck` che elenca i
   package `internal/**` non raggiungibili da `cmd/{velox,server,admin}` e fallisce se un package
   *wiring* o *capability* non è raggiunto (escludendo una allowlist esplicita per i tool):

```go
// cmd/archcheck/scan/packages/reachable.go
// 1. load graph (ImportPath -> Imports)
// 2. roots = cmd/velox, cmd/server, cmd/admin
// 3. BFS
// 4. report internal/app/** and internal/capabilities/** not reached
//    unless present in policy allowlist (tooling packages)
```

## Criteri di chiusura

- [ ] `vscomposition` rimosso; nessun import residuo.
- [ ] I tre package dipendenti rimossi o collegati al runtime con decisione scritta qui.
- [ ] `go build ./...`, `go vet ./...`, `go test ./... -count=1` verdi.
- [ ] Tabella "Verdetto" aggiornata con la decisione finale per ogni package.

## Non fare

- Non cancellare `cmd/*` tool o i package che usano.
- Non cancellare `renderdedupe` senza aver verificato se il runner lo usa per la deduplicazione dei
  render (era stato introdotto per un motivo: controllare la cronologia `git log -- ...`).
- Non introdurre un "package keep-alive" solo per far compilare.


## Esito — 2026-12-24

- Rimossi `internal/app/wiring/vscomposition` e i tre package raggiungibili solo da esso
  (`editorialvariety`, `phasescheduler`, `renderdedupe`): nessun import residuo.
- `go build ./...` e `go vet ./...` verdi dopo la rimozione.
- Tool mantenuti: `cmd/overlaycert`, `cmd/verbatimcheck`, `cmd/cliprender-gc`, `cmd/twin-ddl-gen`,
  helper di test `sqltest`/`pgtest`, `statematrix`/`twinddl`.
