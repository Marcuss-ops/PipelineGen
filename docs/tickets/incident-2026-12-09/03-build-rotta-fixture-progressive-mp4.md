# 03 — Build rotta in ogni worktree pulito: la fixture `progressive.mp4` è ignorata da `.gitignore`

**Data:** 2026-12-09
**Priorità:** P0 (nessun clone pulito compila; spinge a bypassare gli hook)
**Area:** `refactored/.gitignore`, `internal/platform/media/toolchain/`, CI
**Stato:** RISOLTO NEL WORKING TREE — fixture `progressive.mp4` versionata e gate `verify-clean-build` su `git write-tree`.
**Evidenza:** in un worktree pulito `go build ./...` e `go vet ./...` falliscono
con `pattern testdata/progressive.mp4: no matching files found`; l'agente ha
copiato il file a mano e committato con `core.hooksPath=/dev/null`.

---

## 1. Causa

```go
// refactored/internal/platform/media/toolchain/toolchain.go:25
//go:embed testdata/progressive.mp4
var progressiveFixture []byte
```

`refactored/.gitignore:472` ignora globalmente `*.mp4`; non esiste
un'eccezione per la fixture. Il file esiste solo nel working tree (e in nessun
clone), quindi `//go:embed` non trova nulla e il package non compila.

Il difetto è doppio:

1. **Build:** un clone pulito non compila.
2. **Processo:** l'errore ha spinto l'agente a bypassare gli hook Git, che è
   la causa di #13.

---

## 2. Stato attuale

Nel working tree, già in stage:

- `refactored/.gitignore` aggiunge l'eccezione dopo `*.mp4`:

```gitignore
*.mp4
# ...except the toolchain probe fixture. internal/platform/media/toolchain
# embeds it with //go:embed, so ignoring it broke `go build ./...` in every
# clean worktree/clone (2026-12-09: `pattern testdata/progressive.mp4: no
# matching files found`). It is a 1.7 KB, 1-frame H.264 file with no content.
!internal/platform/media/toolchain/testdata/progressive.mp4
```

- `refactored/internal/platform/media/toolchain/testdata/progressive.mp4` è
  aggiunto in stage (1.709 byte, blob `80617b1…`).

Manca solo il commit e un gate che impedisca la regressione.

---

## 3. Soluzione completa, passo per passo

### Passo 1 — Verificare l'eccezione prima di committare

```bash
cd refactored
git check-ignore -v internal/platform/media/toolchain/testdata/progressive.mp4
# atteso: nessun output (il file NON è ignorato) oppure una riga con "!"
git ls-files -s internal/platform/media/toolchain/testdata/progressive.mp4
# atteso: mode 100644 e blob hash
git diff --cached --stat
```

Se `git check-ignore` restituisce ancora la regola `*.mp4`, l'ordine delle
regole è sbagliato: l'eccezione deve venire **dopo** la regola che ignora.

### Passo 2 — Committare fixture e regola insieme

```bash
cd refactored
git add .gitignore internal/platform/media/toolchain/testdata/progressive.mp4
git commit -m "fix(toolchain): track the embedded progressive fixture"
```

Non usare `--no-verify`: l'hook `verify-main` è parte del contratto.

### Passo 3 — Provare la build da un albero che contiene solo i file tracciati

`git worktree` include i file non tracciati del checkout (se presenti), quindi
non basta. Il test autorevole è `git archive`:

```bash
set -Eeuo pipefail
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git -C refactored archive --format=tar HEAD | tar -x -C "$tmp"
cd "$tmp/refactored"
go build ./...
go vet ./...
go test ./internal/platform/media/toolchain -count=1
```

Questo è esattamente "un clone pulito" senza dipendere dalla rete.

### Passo 4 — Gate CI permanente

Aggiungere `refactored/scripts/ci/verify-clean-build.sh`:

```bash
#!/usr/bin/env bash
set -Eeuo pipefail
root="$(git rev-parse --show-toplevel)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git -C "$root" archive --format=tar HEAD | tar -x -C "$tmp"
cd "$tmp/refactored"
go build ./...
go vet ./...
```

e richiamarlo da `make verify-main` (o dal workflow CI) **prima** della build
normale. Un file necessario ma ignorato fa fallire il gate con il nome del
pattern, non a metà deploy.

### Passo 5 — Prevenire il caso generale

Aggiungere una regola verificabile: ogni `//go:embed` deve puntare a un file
tracciato. Script minimo (da eseguire nel gate):

```bash
# per ogni //go:embed, verifica che il pattern risolva su file tracciati
rg -n --no-heading '//go:embed ' --glob '*.go' | while IFS=: read -r file line pattern; do
  dir="$(dirname "$file")"
  pat="${pattern#*//go:embed }"
  while read -r match; do
    git ls-files --error-unmatch "$dir/$match" >/dev/null 2>&1 ||
      { echo "untracked embed: $file -> $match" >&2; exit 1; }
  done < <(cd "$dir" && compgen -G "$pat" || true)
done
```

Se il repository preferisce zero binari, l'alternativa è incorporare i byte in
un `.go` (`var progressiveFixture = []byte{...}`) e cancellare la fixture: in
quel caso il ticket si chiude con la stessa prova di build pulita. La fixture
da 1,7 KB non giustifica l'eccezione al divieto di binari, ma è la via più
semplice e già scritta.

---

## 4. Criteri di accettazione

- [ ] `git archive HEAD` + `go build ./...` verde.
- [ ] `git check-ignore` non ignora la fixture.
- [ ] Il gate CI `verify-clean-build.sh` è attivo e fallisce se la fixture
      viene rimossa.
- [ ] Nessun commit con `core.hooksPath=/dev/null` nel log del task.
- [ ] `.gitignore` continua a escludere render e media generati (nessuna
      eccezione larga tipo `!**/*.mp4`).

## 5. Rischi e rollback

- **Rischio:** l'eccezione riapre l'ingresso a MP4 nel repository.
  **Mitigazione:** l'eccezione è un path esatto, non un glob.
- **Rollback:** rimuovere l'eccezione e la fixture, sostituendo l'embed con
  byte inline; il test di build pulita resta il gate.
