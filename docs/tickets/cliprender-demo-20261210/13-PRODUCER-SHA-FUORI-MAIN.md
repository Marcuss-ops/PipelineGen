# 13 — Lo SHA del Producer distribuito non appartiene a `main`

**Data:** 2026-12-11
**Priorità:** P1 (tracciabilità del deploy, non il comportamento)
**Area:** Producer 77 — `/health`, branch `deploy/prewarm-20261210-r2`
**Stato:** **APERTO** — codice pushato, rebuild/restart da `main` da eseguire.

## Sintomo

`GET /health` sul Producer riportava:

```
git_commit: 73329a0e0
build_time: 2026-12-10T20:58:05Z
git_dirty: false
```

`73329a0e0` è il tip del branch `deploy/prewarm-20261210-r2`, che **non è
antenato di `main`**. Sul `main` c'erano 19 commit locali non pushati, tra cui
`f92d4ac3a` (epoch del renderer, ticket 11). La feature era presente nel
binario (era stata compilata dal working tree), ma lo SHA distribuito non
permetteva di ricostruire il binario da `main`.

## Causa

Il deploy del 2026-12-10 è stato fatto da un branch di lavoro creato per il
prewarm, non da `main`. I commit sono stati creati dopo, su `main`, dal working
tree già compilato. Il deploy non registra il commit di `main` da cui parte.

## Risoluzione (passi esatti)

1. Pushare `main` (fatto: `origin/main` aggiornato il 2026-12-11).
2. Verificare che non ci siano job attivi:
   ```bash
   curl -sS http://127.0.0.1:8000/api/jobs?status=RUNNING \
     -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
   ```
3. Ricostruire il Producer da `main` con il build isolato:
   ```bash
   cd refactored
   make build            # oppure scripts/build-isolated.sh
   ```
4. Riavviare il servizio e attendere `/ready`:
   ```bash
   sudo systemctl restart pipelinegen
   curl -sS http://127.0.0.1:8000/ready
   ```
5. **Chiusura:** `/health.git_commit` è uguale a `git rev-parse origin/main`,
   `git_dirty=false`, e un job `clip.render` breve completa con
   `renderer_epoch` coerente col binario Chronon.

## Perché non è stato fatto in questa sessione

Il rebuild/restart del Producer è un deploy: richiede l'assenza di job attivi e
cambia il binario in produzione. Il push e la verifica dello SHA sono fatti; il
restart va eseguito quando la coda è vuota.

## Comando di verifica

```bash
cd refactored
git rev-parse origin/main
scripts/with-velox-auth bash -c \
  'curl -sS http://127.0.0.1:8000/health -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq "{git_commit, git_dirty, renderer_epoch}"'
```
