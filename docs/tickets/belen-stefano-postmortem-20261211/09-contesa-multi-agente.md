# 09 — Deploy/build/restart concorrenti uccidono i run

**Data:** 2026-12-11
**Priorità:** P0 (3 job uccisi al 70%, 1 job perso per lock SQLite)
**Area:** deploy systemd, `scripts/build-isolated.sh`, `scripts/submit-and-poll.sh`,
DB SQLite del Producer
**Stato:** `CHIUSO-CODICE` in `ec003941c`; drill live `APERTO`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `scripts/lib/production-lock.sh`: lock `flock` non bloccante su
  `/run/lock/velox-production.lock`, exit **75**, reentrancy via
  `VELOX_LOCK_HELD`.
- Acquisito da `pipelinegen_deploy.sh`, `deploy-release.sh`,
  `build-isolated.sh` e `pipelinegenctl`; copre l'intera operazione, non solo
  la compilazione.
- `pipelinegen-preflight-restart` rifiuta il restart con job attivi; drop-in
  systemd di esempio in `scripts/systemd/`.
- `production_lock_test.sh` PASS: due processi, il secondo esce 75.
- `deploy_selftest.sh` 0 failure dopo il fix del fixture (ticket 05 wave
  consolidation).

Residuo: il drill su Master 51/Worker 57 richiede SSH. Non è stato eseguito
nessun restart della produzione.

## 1. Sintomo

Durante la wave, sulla stessa macchina giravano contemporaneamente:

- un longform del Producer;
- una build C++ di Chronon3d (`cc1plus`);
- `system.cleanup`;
- un deploy di un'altra sessione che riavviava `pipelinegen.service`.

Effetti:

- 3 job uccisi al 70% con
  `render overlay item ... cancelled: unknown reason` (`ENQUEUE_FAILED`);
- 1 job collassato al 21% con `NO_ERROR_CODE` e lock SQLite
  (`stale_job_sweeper`, `run_reconciliation`, `failed to persist run failure`);
- 1 job bloccato su Ollama senza token sull'epilogo;
- un deploy concorrente ha lasciato `/ready=503` e `git_dirty` mentre il
  Producer lavorava;
- 18 job `CANCELLED` dalla lane longform singola.

## 2. Evidenza verificata

- `pipelinegen.service` live: `73329a0e0`, build 2026-12-10 20:58Z,
  `git_dirty=false`.
- `/ready` riporta `running_jobs`; il deploy non lo consulta.
- `submit-and-poll.sh` ha `VELOX_SERIALIZE_LONGFORM` con `flock`, ma è opt-in
  e non protegge build/deploy/restart.
- DB: 18 `CANCELLED` con `script longform lane busy`, 3 con
  `context canceled` su overlay, 1 con `NO_ERROR_CODE`.
- 20 worktree attivi (ticket 13): aumentano la probabilità di build
  concorrenti.

## 3. Causa

1. Nessun lock di deploy: due sessioni possono installare binari diversi
   nello stesso path.
2. Nessun controllo `running_jobs` prima del restart.
3. La build può girare nell'albero live o in un worktree condiviso.
4. La lane longform è singola e le deferral vengono propagate come
   `CANCELLED` terminale, non come attesa.
5. SQLite non regge scrittori concorrenti (build/GC/sweeper) durante un
   longform.

## 4. Procedura completa

### Passo 1 — Lock di deploy unico

Creare `scripts/deploy/pipelinegen_deploy.sh` (o modificare quello esistente)
con:

```bash
LOCK=/var/lock/pipelinegen-deploy.lock
exec 9>"$LOCK"
flock -n 9 || { echo "deploy già in corso (lock $LOCK)"; exit 75; }

ready=$(curl -fsS localhost:8000/ready)
running=$(jq -r '.running_jobs // 0' <<<"$ready")
if (( running > 0 )); then
  echo "deploy rifiutato: $running job attivi; usa --force-drain dopo il drain"
  exit 76
fi
```

Regole:

- un solo deploy per host;
- `--force-drain` solo con conferma esplicita e job messi in pausa;
- il lock copre build, install, restart e smoke test;
- il lock è rilasciato anche su errore (`flock` sul fd).

### Passo 2 — Build fuori dall'albero live

- `scripts/build-isolated.sh` deve acquisire lo stesso lock o un lock
  separato `pipelinegen-build.lock`.
- Costruire in una directory per SHA (`/var/lib/pipelinegen/builds/<sha>`),
  mai in `refactored/bin` durante un job.
- Installare il binario con `rename` atomico solo dopo build e test.
- Vietare `go build` manuale nell'albero live: il preflight di deploy
  controlla `git_dirty` e il path del binario.

### Passo 3 — Guardrail systemd

Aggiungere a `pipelinegen.service`:

```ini
ExecStartPre=/usr/local/bin/pipelinegen-preflight-restart --allow-empty
```

Lo script:

1. legge `/ready`;
2. se `running_jobs > 0` e non c'è `VELOX_ALLOW_RESTART_WITH_JOBS=1`,
   esce 1 con un messaggio che elenca i job;
3. se il disco è sotto la soglia (ticket 10), esce 1.

### Passo 4 — Lane longform: deferral, non cancel

- Con `VELOX_SERIALIZE_LONGFORM=1`, il wrapper attende il lock
  (`flock -w 1800`) prima del submit.
- Se la lane è occupata, il job deve restare `DEFERRED`/`RETRY_WAIT`, non
  diventare `CANCELLED` terminale.
- Il batch deve usare: **1 canary → verifica → gli altri**. Mai 3 longform
  contemporanei su una lane singola.
- Il Producer deve leggere `cancel.source=lane_busy` e riaccodare una volta
  dopo il job che occupa la lane (ticket 06).

### Passo 5 — SQLite sotto controllo

- `busy_timeout` ≥ 5 s, WAL, un solo writer.
- Sweeper e reconciliation non devono girare durante un longform: usare il
  lock longform o una finestra di manutenzione.
- Build/GC fuori dalla finestra di render.
- Test di carico: 1 longform + 3 build + GC per 10 minuti, 0
  `SQLITE_BUSY`/`NO_ERROR_CODE`.

### Passo 6 — Drill

1. Avviare un job lungo finto.
2. Tentare un deploy: deve essere rifiutato dal lock/`running_jobs`.
3. Tentare una build nell'albero live: deve essere rifiutata.
4. Rilasciare il job, deployare: deve passare.
5. Ripetere con due sessioni simulate.

## 5. Verifica

```bash
flock -n /var/lock/pipelinegen-deploy.lock true && echo free || echo busy
curl -fsS localhost:8000/ready | jq '{running_jobs,git_sha}'
```

Live: durante un longform, un secondo deploy deve fallire con exit 75/76;
dopo il drain deve riuscire. 0 job `CANCELLED` per restart nella run di
verifica.

## 6. Criteri di accettazione

- [ ] Un solo deploy/build per host, garantito da lock.
- [ ] Restart rifiutato con job attivi, salvo override esplicito.
- [ ] La lane longform non produce `CANCELLED` terminali per busy.
- [ ] 0 `NO_ERROR_CODE`/SQLite lock durante il drill.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Un lock troppo aggressivo blocca le emergenze: prevedere `--force-drain`
  con audit e notifica.
- Non usare `pkill` o restart forzati come scorciatoia: uccidono gli overlay
  e lasciano job orfani.
- Il lock non sostituisce il drain: prima si mette in pausa la coda, poi si
  riavvia.
