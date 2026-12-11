# 13 — 20 worktree aperti e VeloxEditiingg ahead 6 / behind 52

**Data:** 2026-12-11
**Priorità:** P0 (build da alberi diversi e fix persi)
**Area:** `refactored` (git worktree), `VeloxEditiingg` (Master 51 / Worker 57)
**Stato:** `CHIUSO-CODICE` (branch `integration/20261211`); push e deploy
`APERTI`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- Worktree del Producer ridotti a **3** (attivo, `refactored-r3-clean`,
  `refactored-clean-workerdeploy`); snapshot ignorati nelle ricerche.
- Velox: backup dei file sporchi in `/var/tmp/velox-wip-20261211.patch`, branch
  `integration/20261211` con i 6 commit locali + merge di `origin/main`
  (52 commit, 14 file, 19 conflitti).
- Conflitti risolti privilegiando i fix upstream verificati; conservati
  l'adapter `CancelWithReason` e la classificazione dei pool versionati.
- Build 0, test dei package Master/Worker verdi, `ratchet-sql.sh` OK.
- Branch **0 behind / 9 ahead** di `origin/main` (non ancora pushato). Una
  sessione concorrente ha lasciato due file modificati e verdi (fail-fast e
  `cancelled_at`): vanno revisionati prima del push (ticket 01).

Residuo: push del branch, deploy 51/57 e canary 3/3. Procedura in
`consolidation-20261211/08`.

## 1. Sintomo

- `git worktree list` riporta **20** worktree, molti in `.cache/verify-*` e
  `refactored-build-*`, alcuni `prunable`.
- `VeloxEditiingg` è **ahead 6, behind 52** rispetto a `origin/main`
  (`0b1a0356`) e ha un file modificato non committato
  (`RemoteCodex/native/worker-agent-go/internal/publisher/manifest_ffprobe.go`).
- Il Producer live è ancora `73329a0e0`, quindi i fix del 2026-12-11 non
  sono distribuiti.
- I 6 commit perf locali (`d24448bd…f52a42b5`) non sono rebasati su
  `origin/main` e non sono deployati su 51/57.

## 2. Evidenza verificata

```text
refactored: 20 worktree (main c9a57c133 + 19 detached/prunable)
VeloxEditiingg: ## main...origin/main [ahead 6, behind 52]
VeloxEditiingg dirty: RemoteCodex/.../manifest_ffprobe.go
Producer /health: 73329a0e0 (2026-12-10T20:58:05Z)
```

## 3. Causa

1. Ogni verifica crea un worktree e non lo rimuove.
2. Le build vengono fatte in worktree detached, poi installate a mano.
3. Il checkout VeloxEditiingg è fermo a un ramo locale con 6 commit perf,
   mentre `origin/main` ha 52 commit (inclusi prewarm e cache SHA).
4. Un rebase fatto senza lock può sovrascrivere il lavoro di un'altra
   sessione (ticket 09).

## 4. Procedura completa

### Passo 1 — Inventario e prune

```bash
cd refactored
git worktree list --porcelain
git worktree prune --dry-run
```

Per ogni worktree:

- se `prunable` → `git worktree prune`;
- se `.cache/verify-*` o build tree vecchio → verificare che nessun processo
  lo usi (`lsof +D <path>`, `ps`), poi `git worktree remove <path>`;
- se contiene modifiche non committate → salvarle in un patch
  (`git diff > /var/tmp/<name>.patch`) prima di rimuovere.

Target: **≤ 3** worktree (main, un deploy, una verifica).

### Passo 2 — Script di igiene

Creare `scripts/git/worktree-prune.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail
git worktree prune
for wt in $(git worktree list --porcelain | awk '/^worktree /{print $2}'); do
  case "$wt" in
    */.cache/verify-*|*/refactored-build-*) git worktree remove --force "$wt" ;;
  esac
done
git worktree list
```

Eseguirlo in CI settimanale e prima di ogni deploy.

### Passo 3 — Allineare VeloxEditiingg

```bash
cd VeloxEditiingg
git status --short
git stash push -m "wip manifest_ffprobe $(date -u +%FT%TZ)" -- \
  RemoteCodex/native/worker-agent-go/internal/publisher/manifest_ffprobe.go
git fetch origin
git log --oneline --left-right --graph main...origin/main | head -40
git rebase origin/main
```

Regole:

- **non** fare `git reset --hard` sul lavoro locale;
- risolvere i conflitti mantenendo i 6 commit perf e i 52 di origin;
- se il rebase è troppo rischioso, creare un branch `integration/20261211`,
  fare merge e test, poi fast-forward su `main`;
- il file `manifest_ffprobe.go` va deciso: se il fix è già in origin, droppare
  lo stash; altrimenti committarlo con test.

### Passo 4 — Test e build

```bash
cd VeloxEditiingg
go build ./...
go test ./DataServer/... ./RemoteCodex/... -count=1
```

Poi build riproducibile per SHA e deploy con il lock del ticket 09:

```bash
scripts/deploy/pipelinegen_deploy.sh --target master51 --sha <sha>
scripts/deploy/pipelinegen_deploy.sh --target worker57 --sha <sha>
```

Verifica:

```bash
curl -fsS https://<master>/api/v1/health | jq '.build.git_commit'
```

### Passo 5 — Deploy del Producer

```bash
cd refactored
scripts/deploy/pipelinegen_deploy.sh --target producer77 --sha c9a57c133
curl -fsS localhost:8000/ready | jq '{git_sha,git_dirty,running_jobs}'
```

Solo dopo il deploy i ticket 01–04, 07 e 12 sono verificabili live.

## 5. Verifica

```bash
cd refactored && git worktree list | wc -l
cd ../VeloxEditiingg && git status -sb | head -1
```

Atteso: worktree ≤ 3; `main...origin/main` senza ahead/behind; `/health` con
lo SHA distribuito e `git_dirty=false`.

## 6. Criteri di accettazione

- [ ] Worktree ≤ 3, nessuno `prunable`.
- [ ] VeloxEditiingg allineato a `origin/main` (0 ahead/behind) o branch di
      integrazione esplicito.
- [ ] I 6 commit perf sono nel binario 51/57 e verificati.
- [ ] Il Producer live contiene `c9a57c133` o successivo.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Non rimuovere un worktree con processi vivi: può uccidere una build.
- Il rebase di 52 commit può perdere fix locali: usare un branch di
  integrazione e test, non `reset`.
- Il deploy 51/57 richiede SSH; se manca, il ticket resta `BLOCCATO` e va
  documentato (vedi `perf-audit-20261210/34`).
