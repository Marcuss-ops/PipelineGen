# 02 — `main` Producer non pubblicato: GitHub non vede gli SHA locali

**Data:** 2026-12-11
**Priorità:** P0
**Area:** `refactored` (repo `Marcuss-ops/PipelineGen`)
**Stato:** `APERTO` — richiede un push autorizzato

## 1. Sintomo

```text
$ git status -sb
## main...origin/main [ahead 19]
$ git rev-parse --short HEAD
c9a57c133     # al momento del report
```

Il commit `c9a57c133` non è raggiungibile su GitHub (`404`). Non è un problema
di permessi di lettura: il commit **non è mai stato pushato**. Dopo il lavoro di
questa sessione `main` è ancora più avanti (`ec003941c`).

## 2. Evidenza

```text
origin/main: ba7e4940c8
main:        c9a57c133 (prima), ec003941c (dopo il commit di consolidamento)
Velox:       integration/20261211, 0 behind / 8 ahead di origin/main
```

Il Producer live è `73329a0e0`, quindi non contiene nemmeno i fix del 2026-12-11.

## 3. Causa

1. Le sessioni hanno lavorato e committato in locale senza pubblicare.
2. Il push è un'azione esterna con effetti difficili da annullare: va autorizzata
   esplicitamente.
3. Il repository è grande; un push non verificato può includere file non voluti
   (le sei binarie da 86 MB sono state escluse con `.gitignore` in `ec003941c`).

## 4. Procedura completa

### Passo 1 — Verifica del contenuto da pubblicare

```bash
cd refactored
git fetch origin
git log --oneline origin/main..main
git diff --stat origin/main...main
git status --short
```

Controlli obbligatori:

- nessun file in `.env`, `secrets/`, `data/`, `ops/assets-store/`;
- nessun binario > 10 MB (`git ls-files -s | ...`);
- i ticket e i documenti citati esistono;
- `go build ./...` verde.

### Passo 2 — Push

```bash
git push origin main
```

Se il remote rifiuta per non-fast-forward:

```bash
git fetch origin
git log --oneline main..origin/main   # deve essere vuoto o motivato
git rebase origin/main                # mai reset --hard
```

### Passo 3 — Verifica

```bash
git rev-list --left-right --count origin/main...main
# atteso: 0    0
gh api repos/Marcuss-ops/PipelineGen/commits/$(git rev-parse HEAD) --jq .sha
```

### Passo 4 — Deploy

Solo dopo il push:

```bash
VELOX_REQUIRED_FIX=ec003941c scripts/deploy/pipelinegen_deploy.sh
curl -fsS localhost:8000/health | jq '{build,git_dirty}'
```

## 5. Criteri di accettazione

- [ ] `origin/main` contiene `ec003941c` (o successivo).
- [ ] `git rev-list --left-right --count origin/main...main` = `0 0`.
- [ ] Il commit è leggibile da GitHub.
- [ ] Il Producer live riporta lo stesso SHA su `/health`.
- [ ] La prova è incollata qui.

## 6. Rischi

- Push di un albero con file operativi pesanti: verificare il diff, non usare
  `--force`.
- Il push da solo non distribuisce: senza deploy il binario resta vecchio.
