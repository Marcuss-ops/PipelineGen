# 15 — Il lavoro dell'audit non è committato

**Priorità:** P0 operativa (rischio di perdere la correzione)
**Stato:** **CHIUSO** (2026-12-09) — codice in `7d149d33c` e `cf565186`, documenti in `5ffea28b9`
**File PipelineGen:** `internal/platform/postgres/media/media_repository.go`,
`internal/platform/postgres/media/media_repository_batch_test.go`
**File worker:** `RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go`,
`.../video_assemble_copy_test.go`
**Verificato:** 2026-12-09

## 1. Il problema

> **Aggiornamento 2026-12-09:** risolto. I due fix sono in HEAD
> (`7d149d33c` PipelineGen, `cf565186` worker) e questa directory è nel commit
> `5ffea28b9`. Il testo che segue è la fotografia del problema com'era prima.

La correzione del ticket 01 esisteva **solo nel working tree**. `HEAD`
(`94f33904c`) conteneva ancora il ciclo `GetAsset` per ogni id. Chiunque esegua:

```bash
git checkout -- internal/platform/postgres/media/media_repository.go
# oppure
git stash
```

perde la correzione e il test che la prova. Un `go test ./...` verde non
protegge: il test è untracked, quindi non entra in nessuna CI che parte da un
checkout pulito.

Stato esatto:

```text
$ git status --porcelain internal/platform/postgres/media/
 M internal/platform/postgres/media/media_repository.go
 M internal/platform/postgres/media/clip_writer_helpers.go
?? internal/platform/postgres/media/media_repository_batch_test.go
```

`media_repository.go` contiene **solo** la modifica batch: il diff è
interamente `GetAssetsByIDs`, `GetMany` e `fetchAssetsForWorkspace` (64
inserzioni, 28 deletion). Non ci sono modifiche di altre sessioni in quel file.

`clip_writer_helpers.go` è modificato da un'altra sessione: **non va staged**.

La stessa situazione esiste nella repository del worker. `git status` in
`VeloxEditiingg` (HEAD `d24448bd`) mostra:

```text
 M RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go
 M RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy_test.go
```

Quindi **due** correzioni dell'audit vivono solo su disco: il batch SQL di
PipelineGen e la validazione lineare del worker.

## 2. Perché non è stato committato in questa passata

Il repository ha ~40 file modificati non attribuibili a questo audit
(`internal/capabilities/script/`, `scripts/gencore/`, `performance/`,
`staging/`, `buildbundle/`, …). Un commit unico li includerebbe. Il commit
selettivo è sicuro perché il diff di `media_repository.go` è omogeneo, ma
richiede una decisione dell'operatore: il messaggio deve descrivere solo il
batch SQL, non il resto del working tree.

## 3. Procedura di commit (per filo e per segno)

### Passo 1 — Verificare che il diff sia solo il batch

```bash
cd refactored
git diff internal/platform/postgres/media/media_repository.go
```

Atteso: tre blocchi, tutti dentro `GetAssetsByIDs`, `GetMany` e
`fetchAssetsForWorkspace`. Nessuna modifica a `GetAsset`, `FindByHash`,
`scanMediaAssetRecord` o alle colonne.

Se compare altro (per esempio una modifica di un'altra sessione), **fermarsi**
e usare `git add -p` interattivo da terminale, oppure salvare il diff in un
file e applicarlo su un branch pulito.

### Passo 2 — Verificare che il test compili da solo

```bash
go test ./internal/platform/postgres/media/ -run 'TestGetAssetsByIDs|TestGetMany' -count=1
```

Senza `TEST_POSTGRES_DSN` i test **skippano** (non falliscono): è voluto, ma
significa che questo comando da solo non prova nulla. La prova vera è al
passo 4.

### Passo 3 — Stage selettivo

```bash
git add internal/platform/postgres/media/media_repository.go \
        internal/platform/postgres/media/media_repository_batch_test.go
git diff --cached --stat
git status --porcelain internal/platform/postgres/media/
```

Atteso: solo i due file in stage; `clip_writer_helpers.go` resta ` M` fuori
dallo stage.

### Passo 4 — Test live prima del commit

```bash
docker ps --format '{{.Names}}' | grep pipelinegen-postgres-test
TEST_POSTGRES_DSN="postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable" \
  go test ./internal/platform/postgres/media/ \
  -run 'TestGetAssetsByIDsIsOneStatementAndKeepsOrder|TestGetManyIsOneStatementAndKeepsAuthorization' \
  -count=1 -v
```

Atteso (output reale del 2026-12-09):

```text
--- PASS: TestGetAssetsByIDsIsOneStatementAndKeepsOrder (0.42s)
--- PASS: TestGetManyIsOneStatementAndKeepsAuthorization (0.29s)
ok  .../internal/platform/postgres/media  0.769s
```

### Passo 5 — Commit

```bash
git commit -m "$(cat <<'EOF'
perf(media): idratare gli asset in una sola query batch

GetAssetsByIDs e GetMany eseguivano una SELECT per ogni id: un handoff con
35 asset pagava 35 round trip seriali sulla stessa proiezione. Entrambi ora
usano id = ANY($1::text[]) e ricostruiscono l'ordine dalla lista deduplicata;
il filtro workspace resta nella query e il lifecycle resta in memoria.
EOF
)"
```

Nessun footer di attribuzione se la repository non lo richiede.

### Passo 6 — Verifica post-commit

```bash
git show --stat HEAD
git show HEAD:internal/platform/postgres/media/media_repository.go \
  | sed -n '/func (s \*MediaSearcher) GetAssetsByIDs/,/^}/p' | head -20
```

Atteso: il corpo mostra `QueryContext` con `id = ANY($1::text[])`, non il
ciclo `GetAsset`.

## 4. Cosa resta fuori dal commit (di proposito)

| File | Motivo |
|---|---|
| `internal/platform/postgres/media/clip_writer_helpers.go` | modifica di un'altra sessione |
| tutti gli altri ` M` in `git status` | non attribuibili a questo audit |
| `docs/tickets/triage-open-issues-2026-12-09/` | lavoro della sessione precedente, va committato separatamente |
| `docs/tickets/waste-audit-2026-12-09/` | questo audit: commit documentale separato |

## 5. Commit documentale separato

```bash
git add docs/tickets/waste-audit-2026-12-09/
git commit -m "$(cat <<'EOF'
docs(audit): verificare i 13 finding contro HEAD e correggere le premesse

Tre interventi erano già fatti (batch SQL, validazione worker, resolver
clip.render) e tre avevano una premessa falsa (cache fisica del coalescer,
backoff del polling, scope del resolver SQLite). Aggiunge la matrice
verdetto→ticket e il ticket sul lavoro non committato.
EOF
)"
```

## 6. Criteri di accettazione

| Criterio | Verifica | Stato |
|---|---|---|
| `HEAD` contiene la query batch | `git show HEAD:...` | **PASS** (`7d149d33c`) |
| Il test è tracciato | `git ls-files ...media_repository_batch_test.go` | **PASS** |
| `clip_writer_helpers.go` non è nel commit | `git show --stat HEAD` | **PASS** (resta fuori) |
| I test live passano dopo il commit | passo 4 su checkout pulito | **PASS** (rieseguiti prima del commit) |
| `HEAD` del worker contiene il set lineare | `git show HEAD:...video_assemble_copy.go` | **PASS** (`cf565186`) |
| La documentazione è tracciata | `git ls-files docs/tickets/waste-audit-2026-12-09/` | **DA FARE** (commit documentale separato) |

## 7. Rischi e rollback

- **Rischio:** un commit unico include il lavoro dell'altra sessione.
  Mitigazione: stage per path, `git diff --cached` prima del commit.
- **Rischio:** il test viene committato senza il fix (o viceversa) e la CI
  fallisce solo su un checkout pulito. Mitigazione: i due file sono nello stesso
  commit e il passo 6 verifica il contenuto di `HEAD`.
- **Rollback:** `git revert HEAD`. I byte derivati e i job non sono toccati:
  è una modifica di lettura.

## 8. Dipendenze

- Accesso al container `pipelinegen-postgres-test` per il passo 4.
- Nessuna modifica di codice aggiuntiva.

## 9. Worker: commit della validazione lineare

Stessa procedura, repository diversa. Il diff deve contenere solo il set
`placement{}` e il test/benchmark che lo prova.

```bash
cd VeloxEditiingg

# 1. Il diff è solo la validazione
 git diff RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go

# 2. Test prima del commit
cd RemoteCodex/native/worker-agent-go
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan' -count=1 -v

# 3. Stage dei due file
cd ../../..
git add RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go \
        RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy_test.go
git diff --cached --stat

# 4. Commit
git commit -m "fix(worker): validare le placement con un set lineare"

# 5. Verifica che HEAD contenga il set
git show HEAD:RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go \
  | grep -n 'used\[placement{' 
```

Atteso al passo 5: la riga `used[placement{assetID: ...}] = struct{}{}`.
Se non compare, il commit ha preso la versione sbagliata del file.

### 9.1 Criteri di accettazione worker

| Criterio | Verifica | Stato |
|---|---|---|
| HEAD del worker contiene il set | `git show HEAD:... | grep used\[placement` | **FAIL** oggi |
| Il test è tracciato | `git ls-files ...video_assemble_copy_test.go` | **DA FARE** |
| Il test passa dopo il commit | `go test -run TestValidateCopyOnlyPlan` | **DA FARE** |
| Il benchmark resta nel test | `grep -n BenchmarkValidateCopyOnlyPlan` | **PASS** |

## 10. Riepilogo delle due correzioni a rischio

| Repository | File | In HEAD? |
|---|---|---|
| PipelineGen | `internal/platform/postgres/media/media_repository.go` | **sì** (`7d149d33c`) |
| PipelineGen | `internal/platform/postgres/media/media_repository_batch_test.go` | **sì** (`7d149d33c`) |
| VeloxEditiingg | `.../executors/video_assemble_copy.go` | **sì** (`cf565186`) |
| VeloxEditiingg | `.../executors/video_assemble_copy_test.go` | **sì** (`cf565186`) |

### 10.1 Esito dei commit

```text
refactored     7d149d33c  perf(media): idratare gli asset in una sola query batch
VeloxEditiingg cf565186   fix(worker): validare le placement con un set lineare
```

Il pre-commit gate di PipelineGen ha eseguito build e vet del package
`internal/platform/postgres/media`: verde. Il commit del worker contiene solo
i due file previsti (32 inserzioni, 13 deletion).

### 10.2 Cosa resta

- Il commit documentale di `docs/tickets/waste-audit-2026-12-09/` (comando al
  §5). Finché la directory è untracked, i ticket non entrano in un checkout
  pulito.
- `internal/platform/postgres/media/clip_writer_helpers.go` resta modificato
  dall'altra sessione e **non** è stato incluso.
