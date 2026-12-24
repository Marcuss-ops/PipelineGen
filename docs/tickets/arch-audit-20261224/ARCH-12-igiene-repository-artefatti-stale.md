# ARCH-12 · Igiene repository: directory stale untracked e 6 GB di artefatti nel worktree

**Stato:** IMPLEMENTATO
**Priorità:** P2
**Area:** igiene repo, build, sicurezza dell'ambiente di lavoro
**Impatto stimato:** elimina fonti di confusione nelle ricerche (grep/find su codice morto) e riduce il rischio di committare per errore

## Evidenza misurata

Directory presenti nel worktree ma **non tracciate e non ignorate**:

| Percorso | Contenuto | Verifica |
|---|---|---|
| `refactored/` | `refactored/ops/` (3 livelli, snapshot di una sessione) | `git check-ignore refactored` → NOT ignored |
| `@VELOX_HOME@/` | `.local/` (home simulata dal tool velox) | ignored (regola `.gitignore`), ma resta nel worktree |
| `tmp_ovl06_query/` | `main.go` 865 byte (esperimento 3 dic) | NOT ignored |
| `tmp_asset_read/` | directory creata da un test | NOT ignored |
| `tmp/` | directory di lavoro | NOT ignored |

Peso directory (non tracciate, in gran parte già ignorate):

| Directory | Dimensione |
|---|---:|
| `data/` | 6,0 GB (jobs.db.sqlite, media, cache) |
| `bin/` | 934 MB (binari compilati) |
| `ops/` | 393 MB (di cui 9.237 file tracciati: i report/job) |
| `scratch/` | 375 MB |
| `docs/` | 288 MB |
| `out/` | 2,2 MB |

Tracciato totale: 20 MB (quindi il repo git è sano; è il worktree a essere
"sporcato" da 7 GB di artefatti).

`AGENTS.md` dichiara che i file `codex-session-*.md` (decine di MB nella root)
sono trascrizioni e non vanno usati come sorgente: sono già fuori scope ma
presenti nella root del progetto esterno.

## Causa radice

- Comandi che scrivono nella directory corrente senza un `-out` esplicito
  (`tmp/`, `tmp_ovl06_query/`, `refactored/`).
- Un `refactored/` annidato creato da uno script che ricostruiva il path
  relativo partendo da `refactored/`.
- `.gitignore` copre `data/`, `bin/`, `scratch/`, `out/`, `logs/`,
  `@VELOX_HOME@` ma non `tmp/`, `tmp_*`, `refactored/`.

## Soluzione file-per-file

### 1. Rimuovere le directory stale non tracciate

```bash
# controllare prima che non contengano nulla di unico
ls -la refactored/ops tmp_ovl06_query tmp_asset_read
cat tmp_ovl06_query/main.go        # è un esperimento, non un entrypoint

rm -rf refactored @VELOX_HOME@ tmp_ovl06_query tmp_asset_read
```

`tmp/` va ispezionata e svuotata (o cancellata).

### 2. Aggiornare `.gitignore`

```gitignore
# scratch locali e output di test (ARCH-12)
/tmp/
/tmp_*/
/refactored/
/@VELOX_HOME@/
```

`data/`, `bin/`, `scratch/`, `out/`, `logs/` sono già ignorati: non toccarli.

### 3. Test/script che creano `tmp_*` nella root del repo

Cercare i responsabili:

```bash
grep -rn 'tmp_ovl06_query\|tmp_asset_read' scripts internal cmd --include='*.go' --include='*.sh'
```

Ognuno deve scrivere sotto `os.MkdirTemp` (Go) o `mktemp -d` (shell) e
cancellare con `defer os.RemoveAll`. Se esiste un helper comune
(`internal/platform/filesystem`), usarlo.

### 4. Verifica che `ops/` non contenga artefatti pesanti tracciati

`ops/` ha 9.237 file tracciati. Controllare quali sono grossi:

```bash
git ls-files -z ops | xargs -0 ls -lS | head -20
```

Se ci sono media/DB tracciati dentro `ops/`, spostarli in `data/` (ignorato) o
in Drive e lasciare nel ticket solo il report markdown.

### 5. Guardia CI

Aggiungere un controllo in `scripts/ci/check-artifacts.sh` (esiste già ed è
richiamato da `make verify-artifacts`) che fallisca se compaiono nella root
directory non ignorate che corrispondono a pattern `tmp_*` o `refactored`:

```bash
# scripts/ci/check-artifacts.sh — append
for d in tmp_* refactored; do
  [ -e "$d" ] && ! git check-ignore -q "$d" && {
    echo "❌ untracked non-ignored artifact directory: $d" >&2; exit 1;
  }
done
```

## Criterio di chiusura

```bash
git status --porcelain            # pulito (nessun file untracked non ignorato)
ls -d tmp_* refactored 2>/dev/null  # nessuno
bash scripts/ci/check-artifacts.sh  # verde
```

Nessun cambiamento al codice di produzione: ticket di sola pulizia.
