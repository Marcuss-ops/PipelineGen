# 22 — Build rotta nel worktree condiviso: `CachedSidecarArtifact` indefinito in `cliprender`

**Data:** 2026-12-11
**Priorità:** **P0 operativo** (blocca `verify-main`, `go test` e ogni push finché il WIP non viene completato o rimosso)
**Repo:** `PipelineGen` (`refactored/`)
**File coinvolti:**
- `internal/kernel/media/render_cache.go` (WIP: aggiunge `Sidecars` e `CachedSidecarArtifact`)
- `internal/capabilities/cliprender/worker_completion.go:323`
- `internal/capabilities/cliprender/worker_phases.go:407`
- `internal/capabilities/cliprender/render_reuse_test.go:183`

**Stato:** **`RISOLTO`** il 2026-12-11 — il tipo kernel e l'alias sono in `HEAD`, build e test verdi.

---

## 1. Sintomo

`go test`/`go build` del package `cliprender` e di ogni package che lo importa
(fra cui `internal/platform/media/rustexec`) fallisce con:

```
internal/capabilities/cliprender/worker_completion.go:323:21: undefined: CachedSidecarArtifact
internal/capabilities/cliprender/worker_phases.go:407:32: undefined: CachedSidecarArtifact
FAIL github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec [build failed]
```

Il test mirato del ticket 19 (`go test ./internal/platform/media/rustexec/`)
non può quindi girare nel worktree condiviso, anche se il codice del ticket 19
è corretto.

## 2. Causa

Il worktree contiene un refactor **non committato** che sposta l'identità dei
sidecar nel kernel:

- `internal/kernel/media/render_cache.go` è modificato e definisce
  `type CachedSidecarArtifact struct` nel package `media`;
- `internal/capabilities/cliprender/*.go` usa il simbolo **senza qualifica**
  (`CachedSidecarArtifact{...}`), ma il package `cliprender` non importa
  `internal/kernel/media` con un alias e non ha un type alias locale.

Il compilatore Go non unifica i tipi per nome: `media.CachedSidecarArtifact`
e `cliprender.CachedSidecarArtifact` sono identificatori diversi. Il refactor
è quindi a metà: manca il ponte (import qualificato o alias) oppure manca il
commit che lo introduce.

## 3. Procedura di risoluzione completa

### Opzione A (raccomandata): usare il tipo del kernel in modo qualificato

1. In `internal/capabilities/cliprender/worker_completion.go` e
   `worker_phases.go`, aggiungere l'import:
   ```go
   kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
   ```
2. Sostituire ogni uso non qualificato:
   ```go
   // prima
   rec.Sidecars = []CachedSidecarArtifact{{...}}
   // dopo
   rec.Sidecars = []kernelmedia.CachedSidecarArtifact{{...}}
   ```
   e analogamente in `worker_phases.go` e nel test
   `render_reuse_test.go`.
3. Se il campo `Sidecars` è già `[]kernelmedia.CachedSidecarArtifact` nella
   struct del kernel, non serve alcun cast: basta il tipo qualificato.

### Opzione B: alias locale nel package cliprender

Se il refactor vuole mantenere il nome corto nel capability layer:

1. Creare `internal/capabilities/cliprender/render_cache_types.go`:
   ```go
   package cliprender

   import kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"

   // CachedSidecarArtifact is the kernel-owned sidecar identity. The alias
   // keeps the capability code readable without forking the type.
   type CachedSidecarArtifact = kernelmedia.CachedSidecarArtifact
   ```
2. Verificare che non esistano altri alias duplicati.

### Passo finale (obbligatorio in entrambe le opzioni)

1. `gofmt -w` sui file toccati.
2. Eseguire:
   ```bash
   cd refactored
   go build ./internal/capabilities/cliprender/ ./internal/platform/media/rustexec/
   go test -count=1 ./internal/capabilities/cliprender/ ./internal/platform/media/rustexec/
   ```
3. Solo dopo, `make verify-main` e push. Il worktree deve essere pulito:
   `scripts/ci/check-clean-tree.sh` fallisce chiuso su un tree sporco.

## 4. Cosa NON fare

- **NON** aggiungere un `//nolint` o un `unsafe` per aggirare l'errore: è un
  errore di tipo, non un falso positivo.
- **NON** committare il WIP a metà solo per far passare il gate: il commit
  deve contenere il refactor completo (tipo + tutti i chiamanti + test).
- **NON** cancellare `render_reuse_test.go` o il campo `Sidecars`: fanno parte
  del contratto di riuso dei sidecar.

## 5. Verifica di accettazione

- [x] `go build ./internal/capabilities/cliprender/` esce 0.
- [x] `go build ./internal/platform/media/rustexec/` esce 0.
- [x] `go test -race ./internal/capabilities/cliprender/` verde.
- [x] `go test -race ./internal/platform/media/rustexec/` verde.
- [ ] `make verify-main` verde su un worktree pulito (non eseguibile: il worktree contiene WIP di altre sessioni; i gate che questo ticket bloccava sono verdi).
- [x] Il commit che chiude questo ticket contiene il tipo del kernel, tutti i
      chiamanti qualificati (o l'alias) e il test aggiornato.

## 6. Impatto e workaround immediato

- **Impatto:** qualsiasi package che importa `cliprender` non compila; il gate
  pre-push è rosso; i test dei ticket 19 e 02/03 non possono girare nello
  stesso worktree.
- **Workaround usato il 2026-12-11:** verifica del ticket 19 in un worktree
  pulito su `origin/main` + solo il file Go modificato, senza toccare il WIP
  dell'altro agente. Il worktree temporaneo va rimosso con
  `git worktree remove --force`.
- **Rollback:** se il refactor non è pronto, ripristinare i tre file
  `cliprender` e `render_cache.go` da `origin/main` (`git checkout -- <path>`)
  e riaprire il lavoro in un branch dedicato.

---

## 7. Esito (2026-12-11)

Il refactor è entrato in `HEAD`: `internal/capabilities/cliprender/render_cache.go:69-70`
definisce `type CachedSidecarArtifact = kernelmedia.CachedSidecarArtifact`, quindi tutti
i chiamanti non qualificati (`worker_completion.go`, `worker_phases.go`, `render_reuse_test.go`)
compilano senza duplicare il tipo. Il ponte è stato introdotto da `7cb9effc3`
(`perf(wave4): reuse certified subtitle bundles and delivery identity`).

Prove eseguite:

```bash
cd refactored
go build ./internal/capabilities/cliprender/ ./internal/platform/media/rustexec/
# exit 0
go test -race -count=1 ./internal/capabilities/cliprender/
# ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender  9.664s
go test -race -count=1 ./internal/platform/media/rustexec/
# ok  github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec  55.034s
```

`make verify-main` resta non eseguibile nel worktree condiviso perché contiene WIP di
altre sessioni; i due gate che questo ticket bloccava (build e test dei package che
importano `cliprender`) sono verdi.
